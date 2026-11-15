// Package logger 提供全链路隐私脱敏、错误保全内存缓冲与轮转应用日志。
package logger

import (
	"regexp"
	"strings"
)

var (
	// reQuerySecret 屏蔽 URL 查询串中的敏感认证与订阅参数。
	reQuerySecret = regexp.MustCompile(
		`(?i)([?&](?:token|key|secret|password|auth|sig)=)([^&\s"'\x60,#]+)`,
	)
	// reUserInfo 屏蔽 URL 协议后的 user:pass@ 用户凭据段。
	reUserInfo = regexp.MustCompile(
		`(?i)((?:https?|socks5h?|socks4|http|ss|vmess|vless|trojan)://)([^\s/@"'<>]+@)`,
	)
	// reSubPath 屏蔽订阅与授权接口 URL 路径中的令牌分段。
	reSubPath = regexp.MustCompile(
		`(?i)(https?://[^\s/]+/(?:[^\s/?#"']*/)*(?:sub|subscribe|link|auth|token)/)` +
			`([^/?#\s"'\x60]+)`,
	)
	// reAuthHeader 屏蔽 HTTP Authorization 请求头明文凭据。
	reAuthHeader = regexp.MustCompile(
		`(?im)(\bauthorization\s*:\s*(?:bearer|basic|token)\s+)([^\s"';,\r\n]+)`,
	)
	// reBearerToken 屏蔽独立出现的 Bearer 访问令牌明文。
	reBearerToken = regexp.MustCompile(`(?im)(\bbearer\s+)([^\s"';,\r\n]+)`)
	// reAuthBare 屏蔽未带 scheme 前缀的 Authorization 头值。
	reAuthBare = regexp.MustCompile(`(?im)(\bauthorization\s*:\s*)([^\s*][^\r\n,;"]*)`)
	// reJSONSecret 屏蔽 JSON 字符串中的敏感字段明文。
	reJSONSecret = regexp.MustCompile(
		`(?i)("(?:password|secret|token|uuid|private[-_]?key)"\s*:\s*")([^"]*)(")`,
	)
	// reYAMLSecret 屏蔽 YAML/键值对行内的敏感配置明文。
	reYAMLSecret = regexp.MustCompile(
		`(?im)((?:^|[\s,{])(?:password|secret|token|uuid|private[-_]?key)\s*[:=]\s*)` +
			`(?:"[^"\n]*"|'[^'\n]*'|[^\s,}\r\n]+)`,
	)
	// reURLFinder 抽出 URL 做高熵路径分段检测。
	reURLFinder = regexp.MustCompile(`https?://[^\s"'\x60<>]+`)
)

// Sanitize 对日志与剪贴板文本执行 4 类敏感凭据脱敏：
//  1. URL query 参数（token/key/secret/password/auth/sig）
//  2. URL userinfo（user:pass@）
//  3. 订阅与接口 URL 路径中的高熵令牌段
//  4. Authorization 头与 YAML/JSON 键（password/secret/token/uuid/private-key）
func Sanitize(s string) string {
	if s == "" {
		return ""
	}
	out := reQuerySecret.ReplaceAllString(s, `${1}***`)
	out = reUserInfo.ReplaceAllString(out, `${1}***@`)
	out = reSubPath.ReplaceAllString(out, `${1}***`)
	out = sanitizeHighEntropyURLSegments(out)
	out = reAuthHeader.ReplaceAllString(out, `${1}***`)
	out = reBearerToken.ReplaceAllString(out, `${1}***`)
	out = reAuthBare.ReplaceAllString(out, `${1}***`)
	out = reJSONSecret.ReplaceAllString(out, `${1}***${3}`)
	out = reYAMLSecret.ReplaceAllString(out, `${1}***`)
	return out
}

// sanitizeHighEntropyURLSegments 对未命中常见前缀的 URL 高熵长令牌路径段进行脱敏。
func sanitizeHighEntropyURLSegments(s string) string {
	return reURLFinder.ReplaceAllStringFunc(s, func(rawURL string) string {
		qIdx := strings.IndexAny(rawURL, "?#")
		base, tail := rawURL, ""
		if qIdx >= 0 {
			base, tail = rawURL[:qIdx], rawURL[qIdx:]
		}
		schemeEnd := strings.Index(base, "://")
		if schemeEnd < 0 {
			return rawURL
		}
		hostPath := base[schemeEnd+3:]
		slash := strings.IndexByte(hostPath, '/')
		if slash < 0 {
			return rawURL
		}
		segs := strings.Split(hostPath[slash+1:], "/")
		changed := false
		for i, seg := range segs {
			if seg != "***" && isHighEntropyToken(seg) {
				segs[i] = "***"
				changed = true
			}
		}
		if !changed {
			return rawURL
		}
		return base[:schemeEnd+3] + hostPath[:slash+1] + strings.Join(segs, "/") + tail
	})
}

// isHighEntropyToken 判断单个 URL 路径段是否像高熵认证令牌或密钥（避免误伤常规英文路径）。
func isHighEntropyToken(seg string) bool {
	if len(seg) < 20 {
		return false
	}
	var digits, letters int
	for i := 0; i < len(seg); i++ {
		d, l, ok := classifyTokenByte(seg[i])
		if !ok {
			return false
		}
		digits += d
		letters += l
	}
	// 同时包含数字与字母（如 32 位十六进制 / JWT），视为敏感路径凭据。
	return digits >= 4 && letters >= 4
}

// classifyTokenByte 判断单字节是否属于令牌安全字符并返回其数字/字母增量。
func classifyTokenByte(c byte) (digit, letter int, ok bool) {
	switch {
	case c >= '0' && c <= '9':
		return 1, 0, true
	case (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z'):
		return 0, 1, true
	case c == '.' || c == '_' || c == '-' || c == '~':
		return 0, 0, true
	default:
		return 0, 0, false
	}
}
