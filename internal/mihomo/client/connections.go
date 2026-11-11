package client

import (
	"context"
	"encoding/json"
	"net/http"
)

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

// Connections 读取当前连接与累计流量。
//
// 内核返回的 connections 数组可能很大，这里只计数，不保留明细。
func (c *Client) Connections(ctx context.Context) (Connections, error) {
	var out struct {
		DownloadTotal int64             `json:"downloadTotal"`
		UploadTotal   int64             `json:"uploadTotal"`
		Connections   []json.RawMessage `json:"connections"`
		Memory        uint64            `json:"memory"`
	}
	if err := c.do(ctx, http.MethodGet, "/connections", nil, &out); err != nil {
		return Connections{}, err
	}
	return Connections{
		DownloadTotal: out.DownloadTotal,
		UploadTotal:   out.UploadTotal,
		Active:        len(out.Connections),
		Memory:        out.Memory,
	}, nil
}
