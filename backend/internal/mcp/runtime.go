package mcp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// RuntimeFileName 记录运行中 QueryNest 实例的本地地址与会话令牌，供 stdio 桥接发现。
const RuntimeFileName = "runtime.json"

// RuntimeInfo 是写入数据目录的运行时信息。
type RuntimeInfo struct {
	URL     string `json:"url"`
	Token   string `json:"token"`
	PID     int    `json:"pid"`
	Version string `json:"version"`
}

// DefaultDataDir 返回默认数据目录（与主程序 -data-dir 默认值一致）。
func DefaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "querynest"), nil
}

// WriteRuntime 原子写入运行时信息（权限 0600，仅当前用户可读）。
func WriteRuntime(dataDir string, info RuntimeInfo) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(info)
	if err != nil {
		return err
	}
	dst := filepath.Join(dataDir, RuntimeFileName)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// ReadRuntime 读取运行时信息。
func ReadRuntime(dataDir string) (RuntimeInfo, error) {
	var info RuntimeInfo
	raw, err := os.ReadFile(filepath.Join(dataDir, RuntimeFileName))
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return info, errors.New("运行时信息文件已损坏")
	}
	if info.URL == "" || info.Token == "" {
		return info, errors.New("运行时信息不完整")
	}
	return info, nil
}

// RemoveRuntime 仅在文件仍属于当前进程时删除，避免多实例互相清理。
func RemoveRuntime(dataDir string, pid int) {
	info, err := ReadRuntime(dataDir)
	if err == nil && info.PID != 0 && info.PID != pid {
		return
	}
	_ = os.Remove(filepath.Join(dataDir, RuntimeFileName))
}
