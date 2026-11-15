package client

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/myclash/myclash/internal/errs"
)

// maxLogLineBytes 限制流式日志单行最大缓冲字节，避免超长报错被默认 64KB 截断。
const maxLogLineBytes = 1 << 20

// LogLine 表示从内核 GET /logs 流解码并归一化后的一条日志。
type LogLine struct {
	// Time 是内核输出的时间文本；若旧格式缺失则为空。
	Time string
	// Level 已归一为 debug、info、warning 或 error。
	Level string
	// Message 是包含结构化扩展字段的正文文本。
	Message string
}

// logStructuredField 映射 mihomo format=structured 输出中的附加字段项。
type logStructuredField struct {
	// Key 是扩展字段名称。
	Key string `json:"key"`
	// Value 是扩展字段值文本。
	Value string `json:"value"`
}

// logStreamPayload 同时覆盖 format=structured 与传统 {type,payload} 行格式。
type logStreamPayload struct {
	// Time 是 structured 格式的日志时间。
	Time string `json:"time"`
	// Level 是 structured 格式的原始日志级别。
	Level string `json:"level"`
	// Message 是 structured 格式的主消息正文。
	Message string `json:"message"`
	// Fields 是 structured 格式的键值属性列表。
	Fields []logStructuredField `json:"fields"`
	// Type 是传统文本流格式中的日志级别。
	Type string `json:"type"`
	// Payload 是传统文本流格式中的日志正文。
	Payload string `json:"payload"`
}

// StreamLogs 使用无总请求超时的独立流式客户端持续读取内核日志流，直至 ctx 结束或流中断。
func (c *Client) StreamLogs(ctx context.Context, level string, onLine func(LogLine)) error {
	if level == "" {
		level = "debug"
	}
	path := fmt.Sprintf("/logs?level=%s&format=structured", url.QueryEscape(level))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return errs.Wrap(errs.KindUnknown, "构造内核日志流请求", err)
	}
	if c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	}

	// 刻意使用 Timeout=0 的独立 http.Client，避免常规 API 超时切断长连接日志流。
	streamHTTP := &http.Client{Transport: c.http.Transport}
	resp, err := streamHTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return errs.Wrap(errs.KindCoreNotReady, "订阅内核日志流", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return errs.Wrap(errs.KindCoreNotReady, "内核日志流返回错误",
			fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}

	return readLogStream(ctx, resp.Body, onLine)
}

// readLogStream 逐行解码 JSON 日志流并在 ctx 取消时无错返回。
func readLogStream(ctx context.Context, body io.Reader, onLine func(LogLine)) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), maxLogLineBytes)
	for scanner.Scan() {
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" {
			continue
		}
		if line, ok := decodeLogLine([]byte(raw)); ok && onLine != nil {
			onLine(line)
		}
	}
	if ctx.Err() != nil {
		return nil //nolint:nilerr // 主动取消日志流上下文按正常结束处理
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return errs.Wrap(errs.KindCoreNotReady, "读取内核日志流", err)
	}
	return errs.Wrap(errs.KindCoreNotReady, "读取内核日志流", io.EOF)
}

// decodeLogLine 解码 structured 或回退 {type,payload} 日志对象，并把 warn 归一为 warning。
func decodeLogLine(raw []byte) (LogLine, bool) {
	var p logStreamPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return LogLine{}, false
	}
	if p.Level != "" || p.Message != "" {
		msg := p.Message
		for _, f := range p.Fields {
			if f.Key == "" {
				continue
			}
			msg += " " + f.Key + "=" + f.Value
		}
		return LogLine{
			Time:    p.Time,
			Level:   normalizeKernelLogLevel(p.Level),
			Message: msg,
		}, true
	}
	if p.Type != "" || p.Payload != "" {
		return LogLine{
			Time:    p.Time,
			Level:   normalizeKernelLogLevel(p.Type),
			Message: p.Payload,
		}, true
	}
	return LogLine{}, false
}

// normalizeKernelLogLevel 将内核日志级别（含 structured 下的 warn）归一为标准字符串。
func normalizeKernelLogLevel(lvl string) string {
	switch strings.ToLower(strings.TrimSpace(lvl)) {
	case "debug":
		return "debug"
	case "warn", "warning":
		return "warning"
	case "error":
		return "error"
	default:
		return "info"
	}
}
