// QueryNest：本地运行的开源数据库管理工具（MySQL / MariaDB / Redis）。
// 启动后在 127.0.0.1 的随机端口提供本地 API 与嵌入的前端界面，并自动打开默认浏览器。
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
	"syscall"
	"time"

	"querynest/internal/api"
	"querynest/internal/config"
	"querynest/internal/secret"
	"querynest/internal/web"
)

// version 可通过 -ldflags "-X main.version=x.y.z" 注入。
var version = "0.1.0"

func main() {
	port := flag.Int("port", 0, "监听端口；默认使用随机可用端口")
	noBrowser := flag.Bool("no-browser", false, "启动后不自动打开浏览器")
	dataDir := flag.String("data-dir", "", "配置与密钥存放目录（默认使用系统用户配置目录）")
	flag.Parse()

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

	addr := "127.0.0.1:0"
	if *port > 0 {
		addr = fmt.Sprintf("127.0.0.1:%d", *port)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if *port > 0 {
			log.Printf("端口 %d 不可用（%v），改用随机端口", *port, err)
			ln, err = net.Listen("tcp", "127.0.0.1:0")
		}
		if err != nil {
			log.Fatalf("监听本地端口失败: %v", err)
		}
	}
	listenAddr := ln.Addr().String()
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

	fmt.Printf("QueryNest v%s 已启动\n", version)
	fmt.Printf("本地地址: %s\n", url)
	fmt.Printf("配置目录: %s（本地 SQLite：querynest.db）\n", dir)
	if secrets.KeyringAvailable() {
		fmt.Println("密码存储: 系统凭据库")
	} else {
		fmt.Println("密码存储: 本地加密文件（AES-256-GCM）")
	}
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
