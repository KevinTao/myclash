// Package proto 实现应用与提权服务之间的帧协议与操作消息。
//
// 帧格式见 specs/005-service-tun-takeover/contracts/helper-protocol.md：
// 20 字节头（magic/version/kind/flags/id/length）+ UTF-8 JSON body。本包只
// 负责编码与字段校验，不做鉴权、不碰系统。
package proto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// 协议常量。Magic 与 Version 是协议身份，只在破坏性变更时改 Version。
const (
	// Magic 是帧头的四个标识字节。
	Magic = "MCS1"
	// Version 是当前协议版本。
	Version uint16 = 1
	// HeaderSize 是帧头字节数。
	HeaderSize = 20
	// MaxBodySize 是单帧 body 上限（1 MiB）。
	MaxBodySize = 1 << 20
)

// 帧类型。
const (
	// KindRequest 是应用发往服务的请求。
	KindRequest uint8 = 1
	// KindResponse 是服务返回的响应。
	KindResponse uint8 = 2
	// KindEvent 是服务主动推送的事件（本切片预留）。
	KindEvent uint8 = 3
)

// Frame 是一帧的解析结果。Version 恒为 Version，不单独保存。
type Frame struct {
	// Kind 取 KindRequest、KindResponse 或 KindEvent。
	Kind uint8
	// Flags 是保留位，必须为 0。
	Flags uint8
	// ID 是请求标识；响应必须回填同值。
	ID uint64
	// Body 是 JSON 正文，长度不超过 MaxBodySize。
	Body []byte
}

// ProtocolError 是帧层错误，带结果码供回复与分类。
type ProtocolError struct {
	// Code 是建议返回的结果码：invalidRequest 或 protoMismatch。
	Code Code
	// Reason 是可读原因，不含请求正文。
	Reason string
}

// Error 实现 error 接口。
func (e *ProtocolError) Error() string { return "协议帧非法: " + e.Reason }

// newProtocolError 构造一个帧层错误。
func newProtocolError(code Code, format string, args ...any) *ProtocolError {
	return &ProtocolError{Code: code, Reason: fmt.Sprintf(format, args...)}
}

// ReadFrame 读取一帧。连接关闭时返回 io.EOF（或包装后的 EOF）。
func ReadFrame(r io.Reader) (Frame, error) {
	header := make([]byte, HeaderSize)
	if _, err := io.ReadFull(r, header); err != nil {
		return Frame{}, err
	}
	if string(header[0:4]) != Magic {
		return Frame{}, newProtocolError(CodeInvalidRequest, "magic 不是 %s", Magic)
	}
	if got := binary.BigEndian.Uint16(header[4:6]); got != Version {
		return Frame{}, newProtocolError(CodeProtoMismatch, "协议版本 %d，期望 %d", got, Version)
	}
	kind := header[6]
	if kind != KindRequest && kind != KindResponse && kind != KindEvent {
		return Frame{}, newProtocolError(CodeInvalidRequest, "未知帧类型 %d", kind)
	}
	flags := header[7]
	if flags != 0 {
		return Frame{}, newProtocolError(CodeInvalidRequest, "保留位必须为 0，得到 %d", flags)
	}
	id := binary.BigEndian.Uint64(header[8:16])
	length := binary.BigEndian.Uint32(header[16:20])
	if length > MaxBodySize {
		return Frame{}, newProtocolError(CodeInvalidRequest, "正文 %d 字节超过上限 %d", length, MaxBodySize)
	}
	body := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(r, body); err != nil {
			return Frame{}, fmt.Errorf("读取正文: %w", err)
		}
	}
	return Frame{Kind: kind, Flags: flags, ID: id, Body: body}, nil
}

// WriteFrame 写出一帧。
func WriteFrame(w io.Writer, f Frame) error {
	if f.Kind != KindRequest && f.Kind != KindResponse && f.Kind != KindEvent {
		return newProtocolError(CodeInvalidRequest, "未知帧类型 %d", f.Kind)
	}
	if f.Flags != 0 {
		return newProtocolError(CodeInvalidRequest, "保留位必须为 0，得到 %d", f.Flags)
	}
	if len(f.Body) > MaxBodySize {
		return newProtocolError(CodeInvalidRequest, "正文 %d 字节超过上限 %d", len(f.Body), MaxBodySize)
	}
	header := make([]byte, HeaderSize)
	copy(header[0:4], Magic)
	binary.BigEndian.PutUint16(header[4:6], Version)
	header[6] = f.Kind
	header[7] = f.Flags
	binary.BigEndian.PutUint64(header[8:16], f.ID)
	// 长度已在上方用 MaxBodySize 校验，转换不会溢出。
	binary.BigEndian.PutUint32(header[16:20], uint32(len(f.Body))) //nolint:gosec // 见上
	if _, err := w.Write(header); err != nil {
		return err
	}
	if len(f.Body) == 0 {
		return nil
	}
	_, err := w.Write(f.Body)
	return err
}

// IsClosed 报告错误是否是连接已被关闭。
func IsClosed(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, io.ErrClosedPipe)
}
