package proto

import (
	"path/filepath"
	"strings"
)

// MaxPathLen 是请求里路径字段的长度上限。
const MaxPathLen = 4096

// 密钥与旁路的限制。
const (
	// MinSecretLen 与 MaxSecretLen 是内核访问令牌的长度区间。
	MinSecretLen = 16
	MaxSecretLen = 128
	// MaxBypassItems 是系统代理旁路列表的条目上限。
	MaxBypassItems = 64
	// MaxBypassLen 是单条旁路规则的长度上限。
	MaxBypassLen = 255
)

// ValidatePath 校验请求中的路径字段：非空、绝对路径、长度受控、无 NUL。
func ValidatePath(field, path string) error {
	if path == "" {
		return newProtocolError(CodeInvalidRequest, "%s 不能为空", field)
	}
	if len(path) > MaxPathLen {
		return newProtocolError(CodeInvalidRequest, "%s 过长", field)
	}
	if strings.ContainsRune(path, 0) {
		return newProtocolError(CodeInvalidRequest, "%s 含非法字符", field)
	}
	if !filepath.IsAbs(path) {
		return newProtocolError(CodeInvalidRequest, "%s 必须是绝对路径", field)
	}
	return nil
}

// ValidateSecret 校验内核访问令牌：长度 16–128，仅 A-Za-z0-9_-。
func ValidateSecret(secret string) error {
	if len(secret) < MinSecretLen || len(secret) > MaxSecretLen {
		return newProtocolError(CodeInvalidRequest, "secret 长度必须在 %d–%d 之间",
			MinSecretLen, MaxSecretLen)
	}
	for _, r := range secret {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '-':
		default:
			return newProtocolError(CodeInvalidRequest, "secret 只能包含字母、数字、下划线与连字符")
		}
	}
	return nil
}

// ValidateMode 校验启动模式：空表示默认的 service。
func ValidateMode(mode string) error {
	if mode == "" || mode == "service" {
		return nil
	}
	return newProtocolError(CodeInvalidRequest, "未知启动模式 %q", mode)
}

// ValidateBypass 校验系统代理旁路列表：条目非空、无空白与控制字符。
func ValidateBypass(bypass []string) error {
	if len(bypass) > MaxBypassItems {
		return newProtocolError(CodeInvalidRequest, "旁路列表超过 %d 条", MaxBypassItems)
	}
	for _, item := range bypass {
		if item == "" || len(item) > MaxBypassLen {
			return newProtocolError(CodeInvalidRequest, "旁路条目为空或过长")
		}
		if strings.IndexFunc(item, func(r rune) bool { return r <= ' ' || r == 0x7f }) >= 0 {
			return newProtocolError(CodeInvalidRequest, "旁路条目含空白或控制字符")
		}
	}
	return nil
}
