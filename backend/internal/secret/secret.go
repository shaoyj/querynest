// Package secret 负责数据库密码的安全存储。
// 优先使用系统凭据库（macOS Keychain / Windows Credential Manager / Linux Secret Service）；
// 系统能力不可用时回退到本地 AES-256-GCM 加密文件（密钥文件 0600，仅当前用户可读）。
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/zalando/go-keyring"
)

const service = "querynest"

// Manager 统一封装密码的存取。ref 是密码引用（如 "conn_xxx"），不包含明文。
type Manager struct {
	mu        sync.Mutex
	useKR     bool
	key       []byte
	file      string
	encrypted map[string]string
}

// New 探测系统凭据库是否可用，不可用时初始化本地加密回退存储。
func New(dir string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	m := &Manager{
		file:      filepath.Join(dir, "secrets.json"),
		encrypted: map[string]string{},
	}
	// 探测：写入并删除一个探针条目，避免首次真正保存密码时才发现不可用。
	if err := keyring.Set(service, "__probe__", "1"); err == nil {
		_ = keyring.Delete(service, "__probe__")
		m.useKR = true
		return m, nil
	}
	keyPath := filepath.Join(dir, "secrets.key")
	key, err := os.ReadFile(keyPath)
	if err != nil {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.WriteFile(keyPath, key, 0o600); err != nil {
			return nil, err
		}
	} else if len(key) != 32 {
		return nil, errors.New("本地密钥文件损坏")
	}
	m.key = key
	if raw, err := os.ReadFile(m.file); err == nil {
		_ = json.Unmarshal(raw, &m.encrypted)
	}
	return m, nil
}

// KeyringAvailable 报告是否使用系统凭据库。
func (m *Manager) KeyringAvailable() bool { return m.useKR }

func (m *Manager) Set(ref, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if value == "" {
		return m.deleteLocked(ref)
	}
	if m.useKR {
		return keyring.Set(service, ref, value)
	}
	block, err := aes.NewCipher(m.key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(value), nil)
	m.encrypted[ref] = base64.StdEncoding.EncodeToString(sealed)
	return m.persistLocked()
}

func (m *Manager) Get(ref string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.useKR {
		v, err := keyring.Get(service, ref)
		if errors.Is(err, keyring.ErrNotFound) {
			return "", nil
		}
		return v, err
	}
	enc, ok := m.encrypted[ref]
	if !ok {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", errors.New("密码数据损坏")
	}
	block, err := aes.NewCipher(m.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("密码数据损坏")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", fmt.Errorf("密码解密失败: %w", err)
	}
	return string(plain), nil
}

func (m *Manager) Delete(ref string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.deleteLocked(ref)
}

func (m *Manager) deleteLocked(ref string) error {
	if m.useKR {
		err := keyring.Delete(service, ref)
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	}
	if _, ok := m.encrypted[ref]; !ok {
		return nil
	}
	delete(m.encrypted, ref)
	return m.persistLocked()
}

func (m *Manager) persistLocked() error {
	raw, err := json.Marshal(m.encrypted)
	if err != nil {
		return err
	}
	tmp := m.file + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.file)
}
