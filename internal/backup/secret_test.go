package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncryptAndDecryptSecret_RoundTripAndCompatibility(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	enc, err := EncryptSecret(dir, "s3cr3t-pass!")
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	if !strings.HasPrefix(enc, encPrefix) || strings.Contains(enc, "s3cr3t-pass!") {
		t.Fatalf("密文格式异常：%q", enc)
	}

	// 幂等：已加密值不重复加密。
	enc2, err := EncryptSecret(dir, enc)
	if err != nil || enc2 != enc {
		t.Fatalf("重复加密不一致：err=%v enc2=%q", err, enc2)
	}

	dec, err := DecryptSecret(dir, enc)
	if err != nil || dec != "s3cr3t-pass!" {
		t.Fatalf("DecryptSecret: err=%v dec=%q", err, dec)
	}

	// 空值与旧明文兼容。
	if got, err := EncryptSecret(dir, ""); err != nil || got != "" {
		t.Fatalf("empty encrypt: err=%v got=%q", err, got)
	}
	if got, err := DecryptSecret(dir, "legacy-plain"); err != nil || got != "legacy-plain" {
		t.Fatalf("legacy decrypt: err=%v got=%q", err, got)
	}

	// 密钥文件权限应为 0600。
	info, err := os.Stat(filepath.Join(dir, keyFileName))
	if err != nil {
		t.Fatalf("stat key: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("key perm = %o, want 0600", perm)
	}
}
