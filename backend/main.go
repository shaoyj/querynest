// QueryNest：本地运行的开源数据库管理工具（MySQL / MariaDB / Redis）。
// 启动后在 127.0.0.1 的默认端口 54321 提供本地 API 与嵌入的前端界面，端口被占用时顺延尝试后续端口，
// 可用 -port 或界面保存的「下次启动端口」指定首选端口，启动后自动打开默认浏览器。
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"querynest/internal/api"
	"querynest/internal/config"
	"querynest/internal/mcp"
	"querynest/internal/secret"
	"querynest/internal/web"
)

// version 可通过 -ldflags "-X main.version=x.y.z" 注入。
var version = "0.1.0"

const (
	defaultPort    = 54321
	portScanWindow = 20   // 首选端口被占用时最多顺延尝试的端口数
	minUserPort    = 1024 // 界面可配置的端口下限
	// 界面「下次启动端口」通过偏好接口保存（settings 表统一加 pref: 前缀）。
	savedPortPref = "pref:querynest.listenPort"
)

func main() {
	port := flag.Int("port", 0, "监听端口；不传时优先使用界面保存的启动端口，否则从默认端口 54321 开始")
	noBrowser := flag.Bool("no-browser", false, "启动后不自动打开浏览器")
	dataDir := flag.String("data-dir", "", "配置与密钥存放目录（默认使用系统用户配置目录）")
	flag.Parse()

	// 子命令：querynest mcp —— 以 stdio 方式提供本地 MCP 服务，转发到运行中的 QueryNest。
	if flag.Arg(0) == "mcp" {
		runMCPBridge(*dataDir)
		return
	}

	dir := *dataDir
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			log.Fatalf("无法确定用户配置目录: %v", err)
		}
		dir = filepath.Join(base, "querynest")
	}
	store, err := config.Open(dir)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	defer store.Close()
	secrets, err := secret.New(dir)
	if err != nil {
		log.Fatalf("初始化密码存储失败: %v", err)
	}

	if *port < 0 || *port > 65535 {
		log.Fatalf("无效的监听端口: %d（有效范围 1-65535）", *port)
	}
	preferred, source := preferredPort(*port, store)
	ln, listenAddr := listenOnPreferredPort(preferred)
	if source != "默认端口" {
		log.Printf("首选端口 %d（%s），实际监听 %s", preferred, source, listenAddr)
	}
	url := "http://" + listenAddr + "/"

	// 默认每次启动生成随机令牌；仅开发联调时可通过 QUERYNEST_TOKEN 固定（见 scripts/dev.sh）。
	token := os.Getenv("QUERYNEST_TOKEN")
	if token == "" {
		token = randomToken()
	}
	srv := api.NewServer(api.Options{
		Store:   store,
		Secrets: secrets,
		Web:     web.FS(),
		Token:   token,
		Addr:    listenAddr,
		Version: version,
	})
	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := mcp.WriteRuntime(dir, mcp.RuntimeInfo{
		URL:     "http://" + listenAddr,
		Token:   token,
		PID:     os.Getpid(),
		Version: version,
	}); err != nil {
		log.Printf("写入 MCP 运行时信息失败: %v", err)
	} else {
		defer mcp.RemoveRuntime(dir, os.Getpid())
	}

	fmt.Printf("QueryNest v%s 已启动\n", version)
	fmt.Printf("本地地址: %s\n", url)
	fmt.Printf("配置目录: %s（本地 SQLite：querynest.db）\n", dir)
	if secrets.KeyringAvailable() {
		fmt.Println("密码存储: 系统凭据库")
	} else {
		fmt.Println("密码存储: 本地加密文件（AES-256-GCM）")
	}
	fmt.Println("AI 集成: 在 MCP 客户端中配置命令 `querynest mcp`（stdio），详见 docs/mcp.md")
	fmt.Println("按 Ctrl+C 退出")
	if !*noBrowser {
		go openBrowser(url)
	}

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sig:
	case err := <-errCh:
		log.Printf("服务异常退出: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	srv.Close()
	fmt.Println("已释放连接并退出")
}

// preferredPort 解析首选监听端口：命令行 -port 优先，其次界面保存的「下次启动端口」，最后使用默认端口。
func preferredPort(flagPort int, store *config.Store) (int, string) {
	if flagPort > 0 {
		return flagPort, "命令行 -port"
	}
	raw := strings.TrimSpace(store.Setting(savedPortPref))
	if raw == "" {
		return defaultPort, "默认端口"
	}
	p, err := strconv.Atoi(raw)
	if err != nil || p < minUserPort || p > 65535 {
		log.Printf("已保存的启动端口 %q 无效，改用默认端口 %d", raw, defaultPort)
		return defaultPort, "默认端口"
	}
	return p, "界面保存的启动端口"
}

// listenOnPreferredPort 优先监听首选端口；被占用时顺延尝试后续端口，均不可用时回退系统随机端口。
func listenOnPreferredPort(preferred int) (net.Listener, string) {
	last := preferred + portScanWindow - 1
	if last > 65535 {
		last = 65535
	}
	var firstErr error
	for p := preferred; p <= last; p++ {
		addr := fmt.Sprintf("127.0.0.1:%d", p)
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			if p != preferred {
				log.Printf("端口 %d 不可用（%v），已改用端口 %d", preferred, firstErr, p)
			}
			return ln, addr
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("监听本地端口失败（首选端口 %d 不可用：%v）：%v", preferred, firstErr, err)
	}
	addr := ln.Addr().String()
	log.Printf("端口 %d-%d 均不可用（%v），已回退随机端口 %s", preferred, last, firstErr, addr)
	return ln, addr
}

// runMCPBridge 作为 stdio MCP 服务运行：从运行时文件（或环境变量）读取本地服务地址与令牌。
func runMCPBridge(dir string) {
	if dir == "" {
		d, err := mcp.DefaultDataDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "无法确定配置目录:", err)
			os.Exit(1)
		}
		dir = d
	}
	baseURL := os.Getenv("QUERYNEST_URL")
	token := os.Getenv("QUERYNEST_TOKEN")
	if baseURL == "" || token == "" {
		info, err := mcp.ReadRuntime(dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "未发现运行中的 QueryNest（%v）。请先启动 QueryNest（同一数据目录），或设置 QUERYNEST_URL 与 QUERYNEST_TOKEN。\n", err)
			os.Exit(1)
		}
		baseURL, token = info.URL, info.Token
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := mcp.Bridge(ctx, baseURL, token, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "MCP 桥接异常退出:", err)
		os.Exit(1)
	}
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("生成会话令牌失败: %v", err)
	}
	return hex.EncodeToString(b)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("未能自动打开浏览器，请手动访问 %s", url)
	}
}
