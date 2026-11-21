package proto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
)

// encodeHeader 构造一个可改写的帧头，供坏帧用例使用。
func encodeHeader(version uint16, kind, flags uint8, id uint64, length uint32) []byte {
	header := make([]byte, HeaderSize)
	copy(header[0:4], Magic)
	binary.BigEndian.PutUint16(header[4:6], version)
	header[6] = kind
	header[7] = flags
	binary.BigEndian.PutUint64(header[8:16], id)
	binary.BigEndian.PutUint32(header[16:20], length)
	return header
}

func TestFrameRoundTrip(t *testing.T) {
	t.Parallel()

	want := Frame{Kind: KindRequest, ID: 42, Body: []byte(`{"op":"ping"}`)}
	var buf bytes.Buffer
	if err := WriteFrame(&buf, want); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	got, err := ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}
	if got.Kind != want.Kind || got.ID != want.ID || string(got.Body) != string(want.Body) {
		t.Fatalf("读回 %+v, want %+v", got, want)
	}
}

func TestReadFrame_BadHeaders(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  []byte
		code Code
	}{
		{"bad-magic", append([]byte("XXXX"), encodeHeader(Version, KindRequest, 0, 1, 0)[4:]...), CodeInvalidRequest},
		{"bad-version", encodeHeader(Version+1, KindRequest, 0, 1, 0), CodeProtoMismatch},
		{"bad-kind", encodeHeader(Version, 9, 0, 1, 0), CodeInvalidRequest},
		{"bad-flags", encodeHeader(Version, KindRequest, 1, 1, 0), CodeInvalidRequest},
		{"too-large", encodeHeader(Version, KindRequest, 0, 1, uint32(MaxBodySize+1)), CodeInvalidRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			_, err := ReadFrame(bytes.NewReader(c.raw))
			var perr *ProtocolError
			if !errors.As(err, &perr) {
				t.Fatalf("err = %v, want *ProtocolError", err)
			}
			if perr.Code != c.code {
				t.Fatalf("code = %q, want %q（%v）", perr.Code, c.code, err)
			}
		})
	}
}

func TestReadFrame_Truncated(t *testing.T) {
	t.Parallel()

	full := encodeHeader(Version, KindRequest, 0, 7, 5)

	// 头不完整：应返回 EOF 类错误而不是 panic。
	if _, err := ReadFrame(bytes.NewReader(full[:HeaderSize-1])); !IsClosed(err) {
		t.Fatalf("短头 err = %v, want EOF 类", err)
	}
	// 正文不完整。
	raw := append(append([]byte{}, full...), 'a', 'b')
	if _, err := ReadFrame(bytes.NewReader(raw)); err == nil {
		t.Fatal("短正文应报错")
	}
	if _, err := ReadFrame(bytes.NewReader(nil)); !errors.Is(err, io.EOF) {
		t.Fatalf("空输入 err = %v, want io.EOF", err)
	}
}

func TestWriteFrame_RejectsIllegalFrames(t *testing.T) {
	t.Parallel()

	cases := map[string]Frame{
		"kind":  {Kind: 7},
		"flags": {Kind: KindRequest, Flags: 2},
		"large": {Kind: KindRequest, Body: make([]byte, MaxBodySize+1)},
	}
	for name, frame := range cases {
		if err := WriteFrame(io.Discard, frame); err == nil {
			t.Fatalf("%s: 应拒绝非法帧", name)
		}
	}
}

func TestWriteFrame_MaxBodyAccepted(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	body := make([]byte, MaxBodySize)
	if err := WriteFrame(&buf, Frame{Kind: KindEvent, ID: 1, Body: body}); err != nil {
		t.Fatalf("上限长度应被接受: %v", err)
	}
	if _, err := ReadFrame(&buf); err != nil {
		t.Fatalf("读回上限帧: %v", err)
	}
}

// TestFrame_ConcurrentIO 用 net.Pipe 验证同一连接上多帧交错读写与 id 保序。
func TestFrame_ConcurrentIO(t *testing.T) {
	t.Parallel()

	client, server := net.Pipe()
	defer func() { _ = client.Close() }()
	defer func() { _ = server.Close() }()

	const frames = 32
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < frames; i++ {
			body := []byte(`{"op":"ping"}`)
			if err := WriteFrame(client, Frame{Kind: KindRequest, ID: uint64(i), Body: body}); err != nil {
				t.Errorf("WriteFrame(%d): %v", i, err)
				return
			}
		}
	}()

	for i := 0; i < frames; i++ {
		got, err := ReadFrame(server)
		if err != nil {
			t.Fatalf("ReadFrame(%d): %v", i, err)
		}
		if got.ID != uint64(i) {
			t.Fatalf("第 %d 帧 id = %d", i, got.ID)
		}
	}
	wg.Wait()
}

func TestResponse_EnvelopeRoundTrip(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := WriteResponse(&buf, 9, Success(PingResponse{Version: "0.1.0", Proto: Version})); err != nil {
		t.Fatalf("WriteResponse: %v", err)
	}
	id, resp, err := ReadResponse(&buf)
	if err != nil {
		t.Fatalf("ReadResponse: %v", err)
	}
	if id != 9 || !resp.OK || resp.Code != CodeOK {
		t.Fatalf("信封 = %+v, id = %d", resp, id)
	}
	var ping PingResponse
	if err := resp.Decode(&ping); err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if ping.Version != "0.1.0" || ping.Proto != Version {
		t.Fatalf("数据 = %+v", ping)
	}
}

func TestResponse_FailureCarriesCode(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := WriteResponse(&buf, 3, Failure(CodePermission, "授权被取消")); err != nil {
		t.Fatalf("WriteResponse: %v", err)
	}
	_, resp, err := ReadResponse(&buf)
	if err != nil {
		t.Fatalf("ReadResponse: %v", err)
	}
	decodeErr := resp.Decode(nil)
	var perr *Error
	if !errors.As(decodeErr, &perr) {
		t.Fatalf("err = %v, want *proto.Error", decodeErr)
	}
	if perr.Code != CodePermission || perr.Message != "授权被取消" {
		t.Fatalf("失败信息 = %+v", perr)
	}
}

func TestSuccess_BadDataBecomesInternal(t *testing.T) {
	t.Parallel()

	// map 里放 channel 无法编码，应回落到 internal 失败信封而不是 panic。
	resp := Success(map[string]any{"x": make(chan int)})
	if resp.OK || resp.Code != CodeInternal {
		t.Fatalf("resp = %+v, want internal 失败", resp)
	}
}

func TestFailure_DisallowsOKCode(t *testing.T) {
	t.Parallel()

	if resp := Failure(CodeOK, "不该成功"); resp.OK || resp.Code != CodeInternal {
		t.Fatalf("resp = %+v, want internal", resp)
	}
	if resp := Failure(Code("bogus"), "x"); resp.Code != CodeInternal {
		t.Fatalf("未知 code 应回落 internal：%+v", resp)
	}
}

func TestReadRequest_RejectsMalformed(t *testing.T) {
	t.Parallel()

	makeFrame := func(kind uint8, body string) []byte {
		header := encodeHeader(Version, kind, 0, 1, uint32(len(body)))
		return append(header, []byte(body)...)
	}
	cases := map[string][]byte{
		"空正文":    makeFrame(KindRequest, ""),
		"非 JSON": makeFrame(KindRequest, "not-json"),
		"缺 op":   makeFrame(KindRequest, `{"x":1}`),
		"响应帧":    makeFrame(KindResponse, `{"op":"ping"}`),
	}
	for name, raw := range cases {
		if _, _, _, err := ReadRequest(bytes.NewReader(raw)); err == nil {
			t.Fatalf("%s: 应拒绝", name)
		}
	}
}

func TestKnownOp(t *testing.T) {
	t.Parallel()

	for _, op := range KnownOps {
		if !KnownOp(op) {
			t.Fatalf("KnownOp(%q) = false", op)
		}
	}
	if KnownOp("exec") {
		t.Fatal("未列出的操作必须被拒绝")
	}
	if len(KnownOps) != 8 {
		t.Fatalf("操作数 = %d, want 8", len(KnownOps))
	}
}
