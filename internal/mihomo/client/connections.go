package client

import (
	"context"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/myclash/myclash/internal/errs"
)

// ConnectionMetadata 描述一条内核连接的地址、协议与进程元数据。
type ConnectionMetadata struct {
	// Network 为传输层协议，如 tcp 或 udp。
	Network string `json:"network"`
	// Type 为入站代理协议，如 HTTP、SOCKS5、Tun。
	Type string `json:"type"`
	// SourceIP 为源客户端地址。
	SourceIP string `json:"sourceIP"`
	// DestinationIP 为目标解析地址。
	DestinationIP string `json:"destinationIP"`
	// SourcePort 为源端口文本。
	SourcePort string `json:"sourcePort"`
	// DestinationPort 为目标端口文本。
	DestinationPort string `json:"destinationPort"`
	// Host 为目标域名或空串。
	Host string `json:"host"`
	// DNSMode 为域名解析模式，如 fake-ip 或 normal。
	DNSMode string `json:"dnsMode"`
	// Process 为关联进程名称。
	Process string `json:"process"`
	// ProcessPath 为关联进程可执行文件路径。
	ProcessPath string `json:"processPath"`
	// SniffHost 为嗅探得到的域名。
	SniffHost string `json:"sniffHost"`
}

// ConnectionRaw 表示 GET /connections 返回的单条连接原始快照。
type ConnectionRaw struct {
	// ID 是内核生成的连接唯一标识符。
	ID string `json:"id"`
	// Metadata 包含连接五元组与进程元数据。
	Metadata ConnectionMetadata `json:"metadata"`
	// Upload 为连接建立至今的累计上行字节数。
	Upload int64 `json:"upload"`
	// Download 为连接建立至今的累计下行字节数。
	Download int64 `json:"download"`
	// Start 为连接建立时间。
	Start time.Time `json:"start"`
	// Chains 为代理转发链，末端通常是落地节点。
	Chains []string `json:"chains"`
	// Rule 为命中的分流规则类型。
	Rule string `json:"rule"`
	// RulePayload 为命中规则的载荷参数。
	RulePayload string `json:"rulePayload"`
}

// ConnectionSnapshot 表示 GET /connections 返回的全局统计与全量活动连接明细。
type ConnectionSnapshot struct {
	// DownloadTotal 为内核启动至今累计下行字节数。
	DownloadTotal int64 `json:"downloadTotal"`
	// UploadTotal 为内核启动至今累计上行字节数。
	UploadTotal int64 `json:"uploadTotal"`
	// Memory 为内核报告的当前内存占用字节数。
	Memory uint64 `json:"memory"`
	// Connections 为当前活动连接列表。
	Connections []ConnectionRaw `json:"connections"`
}

// Connections 是内核连接汇总。
//
// 连接统计的轮询由 app 层负责；这里只解析内核返回的汇总字段，
// 只保留数量，避免把每条连接的明细带进界面状态。
type Connections struct {
	// DownloadTotal 是内核启动以来的累计下载字节数。
	DownloadTotal int64 `json:"downloadTotal"`
	// UploadTotal 是内核启动以来的累计上传字节数。
	UploadTotal int64 `json:"uploadTotal"`
	// Active 是当前活动连接数。
	Active int
	// Memory 是内核报告的内存占用字节数；未知为 0。
	Memory uint64 `json:"memory"`
}

// connectionCount 用于流式反序列化连接数组时仅统计连接总数而不保留明细。
type connectionCount int

// UnmarshalJSONFrom 逐项跳过连接明细，只保留数组长度。
func (n *connectionCount) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	tok, err := d.ReadToken()
	if err != nil {
		return err
	}
	*n = 0
	switch tok.Kind() {
	case 'n':
		return nil
	case '[':
		for d.PeekKind() != ']' {
			if err := d.SkipValue(); err != nil {
				return err
			}
			*n++
		}
		_, err = d.ReadToken()
		return err
	default:
		return fmt.Errorf("连接列表应为数组或 null")
	}
}

// Connections 读取当前连接与累计流量。
//
// 内核返回的 connections 数组可能很大，这里只计数，不保留明细。
func (c *Client) Connections(ctx context.Context) (Connections, error) {
	var out struct {
		DownloadTotal int64           `json:"downloadTotal"`
		UploadTotal   int64           `json:"uploadTotal"`
		Connections   connectionCount `json:"connections"`
		Memory        uint64          `json:"memory"`
	}
	err := c.doResponse(ctx, http.MethodGet, "/connections", nil, func(reader io.Reader) error {
		if err := jsonv2.UnmarshalRead(reader, &out, jsonv2.MatchCaseInsensitiveNames(true)); err != nil {
			return errs.Wrap(errs.KindCoreNotReady, "解析内核响应", err)
		}
		return nil
	})
	if err != nil {
		return Connections{}, err
	}
	return Connections{
		DownloadTotal: out.DownloadTotal,
		UploadTotal:   out.UploadTotal,
		Active:        int(out.Connections),
		Memory:        out.Memory,
	}, nil
}

// ConnectionsDetail 读取当前全量活动连接明细及全局流量统计。
func (c *Client) ConnectionsDetail(ctx context.Context) (ConnectionSnapshot, error) {
	var out ConnectionSnapshot
	if err := c.do(ctx, http.MethodGet, "/connections", nil, &out); err != nil {
		return ConnectionSnapshot{}, err
	}
	return out, nil
}

// CloseConnection 请求内核关闭指定 ID 的单条连接。
func (c *Client) CloseConnection(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/connections/"+url.PathEscape(id), nil, nil)
}

// CloseAllConnections 请求内核关闭当前全部活动连接。
func (c *Client) CloseAllConnections(ctx context.Context) error {
	return c.do(ctx, http.MethodDelete, "/connections", nil, nil)
}
