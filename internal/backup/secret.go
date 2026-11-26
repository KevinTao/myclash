// Package backup 提供本地 ZIP 备份恢复、WebDAV 同步与本地凭据加密能力（ST-32～ST-35）。
package backup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	encPrefix   = "enc:v1:"
	keyFileName = ".webdav.key"
	keyByteLen  = 32
)

// EncryptSecret 使用数据目录绑定的 AES-256-GCM 密钥加密敏感凭据（ST-33）。
//
// 空字符串原样返回空；已带 enc:v1: 前缀的密文不会重复加密。
func EncryptSecret(dataDir, plaintext string) (string, error) {
	if plaintext == "" || strings.HasPrefix(plaintext, encPrefix) {
		return plaintext, nil
	}
	key, err := loadOrCreateKey(dataDir)
	if err != nil {
		return "", err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("生成加密随机数: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return encPrefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// DecryptSecret 解密由 EncryptSecret 生成的本地凭据密文。
//
// 为兼容用户手工写入的旧配置，不带 enc:v1: 前缀的值会按原样返回。
func DecryptSecret(dataDir, stored string) (string, error) {
	if stored == "" || !strings.HasPrefix(stored, encPrefix) {
		return stored, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(stored, encPrefix))
	if err != nil {
		return "", fmt.Errorf("解析密文编码: %w", err)
	}
	key, err := loadOrCreateKey(dataDir)
	if err != nil {
		return "", err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	ns := gcm.NonceSize()
	if len(raw) < ns {
		return "", errors.New("密文长度非法")
	}
	plain, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", fmt.Errorf("解密凭据失败: %w", err)
	}
	return string(plain), nil
}

// loadOrCreateKey 读取或首次生成 32 字节本地对称密钥（权限 0600）。
func loadOrCreateKey(dataDir string) ([]byte, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("数据目录为空，无法加载加密密钥")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("创建数据目录: %w", err)
	}
	path := filepath.Join(dataDir, keyFileName)
	// #nosec G304 -- path 固定为应用数据目录下的 .webdav.key 文件。
	if data, err := os.ReadFile(path); err == nil && len(data) == keyByteLen {
		return data, nil
	}
	key := make([]byte, keyByteLen)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("生成本地密钥: %w", err)
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, fmt.Errorf("写入本地密钥: %w", err)
	}
	return key, nil
}

// newGCM 基于 32 字节密钥构造 AES-256-GCM 分组加密器。
func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("初始化 AES: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("初始化 GCM: %w", err)
	}
	return gcm, nil
}
