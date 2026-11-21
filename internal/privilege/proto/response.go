package proto

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Response 是每次请求的结果信封，body 为它的 JSON 编码。
type Response struct {
	// OK 表示操作成功。
	OK bool `json:"ok"`
	// Code 是结果码；成功时为 ok。
	Code Code `json:"code"`
	// Message 是已脱敏的可读原因。
	Message string `json:"message,omitempty"`
	// Data 是成功时的业务数据。
	Data json.RawMessage `json:"data,omitempty"`
}

// Success 构造成功响应，并把 data 编码进信封。
func Success(data any) Response {
	resp := Response{OK: true, Code: CodeOK}
	if data == nil {
		return resp
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return Failure(CodeInternal, "编码响应失败")
	}
	resp.Data = encoded
	return resp
}

// Failure 构造失败响应。message 必须已脱敏，不含路径以外的敏感内容。
func Failure(code Code, message string) Response {
	if !code.Valid() || code == CodeOK {
		code = CodeInternal
	}
	return Response{OK: false, Code: code, Message: message}
}

// Decode 把成功响应的 Data 解进 v；失败响应转换为带分类的错误。
func (r Response) Decode(v any) error {
	if !r.OK {
		code := r.Code
		if !code.Valid() {
			code = CodeInternal
		}
		return AsError("", code, r.Message)
	}
	if v == nil || len(r.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(r.Data, v); err != nil {
		return fmt.Errorf("解析响应数据: %w", err)
	}
	return nil
}

// ReadResponse 读取一个响应帧并解析信封。
func ReadResponse(r io.Reader) (uint64, Response, error) {
	frame, err := ReadFrame(r)
	if err != nil {
		return 0, Response{}, err
	}
	if frame.Kind != KindResponse {
		return frame.ID, Response{}, newProtocolError(
			CodeInvalidRequest, "期望响应帧，得到类型 %d", frame.Kind)
	}
	var resp Response
	if len(frame.Body) > 0 {
		if err := json.Unmarshal(frame.Body, &resp); err != nil {
			return frame.ID, Response{}, newProtocolError(CodeInvalidRequest, "响应不是合法 JSON")
		}
	}
	return frame.ID, resp, nil
}

// WriteResponse 把响应信封编码成帧写出。
func WriteResponse(w io.Writer, id uint64, resp Response) error {
	body, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	return WriteFrame(w, Frame{Kind: KindResponse, ID: id, Body: body})
}

// ReadRequest 读取一个请求帧并返回操作名与正文。
//
// 正文必须是 JSON 对象；操作名取自 body 的 op 字段。未知 op 留给调用方
// 判定（便于返回 invalidRequest 而不是断连）。
func ReadRequest(r io.Reader) (uint64, string, json.RawMessage, error) {
	frame, err := ReadFrame(r)
	if err != nil {
		return 0, "", nil, err
	}
	if frame.Kind != KindRequest {
		return frame.ID, "", nil, newProtocolError(
			CodeInvalidRequest, "期望请求帧，得到类型 %d", frame.Kind)
	}
	var envelope struct {
		Op string `json:"op"`
	}
	if len(frame.Body) == 0 {
		return frame.ID, "", nil, newProtocolError(CodeInvalidRequest, "请求正文为空")
	}
	if err := json.Unmarshal(frame.Body, &envelope); err != nil {
		return frame.ID, "", nil, newProtocolError(CodeInvalidRequest, "请求不是合法 JSON")
	}
	if envelope.Op == "" {
		return frame.ID, "", nil, newProtocolError(CodeInvalidRequest, "缺少 op")
	}
	return frame.ID, envelope.Op, frame.Body, nil
}

// WriteRequest 把操作名与请求结构编码成请求帧写出。
func WriteRequest(w io.Writer, id uint64, op string, req any) error {
	body := map[string]json.RawMessage{}
	if req != nil {
		encoded, err := json.Marshal(req)
		if err != nil {
			return fmt.Errorf("编码请求 %s: %w", op, err)
		}
		if len(encoded) > 0 && encoded[0] == '{' {
			if err := json.Unmarshal(encoded, &body); err != nil {
				return fmt.Errorf("编码请求 %s: %w", op, err)
			}
		}
	}
	opBytes, err := json.Marshal(op)
	if err != nil {
		return err
	}
	body["op"] = opBytes
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("编码请求 %s: %w", op, err)
	}
	return WriteFrame(w, Frame{Kind: KindRequest, ID: id, Body: payload})
}

// DecodeRequest 把请求正文解进 v；v 为 nil 时只校验 JSON 合法。
func DecodeRequest(body json.RawMessage, v any) error {
	if v == nil {
		return nil
	}
	if err := json.Unmarshal(body, v); err != nil {
		return newProtocolError(CodeInvalidRequest, "请求字段非法")
	}
	return nil
}

// ErrUnknownOp 表示请求的操作不在白名单内。
var ErrUnknownOp = errors.New("未知操作")
