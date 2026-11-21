package proto

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/myclash/myclash/internal/errs"
)

func TestOps_JSONRoundTrip(t *testing.T) {
	t.Parallel()

	cases := []struct {
		op  string
		req any
	}{
		{OpPing, PingRequest{}},
		{OpVersion, VersionRequest{}},
		{OpStatus, StatusRequest{}},
		{OpStartCore, StartCoreRequest{
			AppPath:    "/Applications/MyClash.app/Contents/MacOS/MyClash",
			ConfigPath: "/Users/u/Library/Application Support/myclash/clash-verge.yaml",
			SocketPath: "/Users/u/Library/Application Support/myclash/core.sock",
			LogPath:    "/Users/u/Library/Application Support/myclash/logs/core.log",
			Secret:     "0123456789abcdef0123456789abcdef",
			Mode:       "service",
		}},
		{OpStopCore, StopCoreRequest{}},
		{OpReplaceCore, ReplaceCoreRequest{ConfigPath: "/tmp/clash-verge.yaml"}},
		{OpSetProxy, SetProxyRequest{Host: "127.0.0.1", Port: 7897, Bypass: []string{"127.0.0.1", "192.168.0.0/16"}}},
		{OpClearProxy, ClearProxyRequest{}},
	}
	for _, c := range cases {
		t.Run(c.op, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			if err := WriteRequest(&buf, 11, c.op, c.req); err != nil {
				t.Fatalf("WriteRequest: %v", err)
			}
			id, op, body, err := ReadRequest(&buf)
			if err != nil {
				t.Fatalf("ReadRequest: %v", err)
			}
			if id != 11 || op != c.op {
				t.Fatalf("id = %d, op = %q", id, op)
			}
			got := reflect.New(reflect.TypeOf(c.req)).Interface()
			if err := DecodeRequest(body, got); err != nil {
				t.Fatalf("DecodeRequest: %v", err)
			}
			if !reflect.DeepEqual(reflect.ValueOf(got).Elem().Interface(), c.req) {
				t.Fatalf("读回 %+v, want %+v", got, c.req)
			}
		})
	}
}

func TestStartCoreRequest_Validate(t *testing.T) {
	t.Parallel()

	valid := StartCoreRequest{
		AppPath:    "/opt/myclash",
		ConfigPath: "/tmp/clash-verge.yaml",
		SocketPath: "/tmp/core.sock",
		LogPath:    "/tmp/core.log",
		Secret:     "0123456789abcdef",
		Mode:       "service",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法请求被拒: %v", err)
	}

	bad := map[string]func(*StartCoreRequest){
		"空 appPath":   func(r *StartCoreRequest) { r.AppPath = "" },
		"相对路径":        func(r *StartCoreRequest) { r.ConfigPath = "clash-verge.yaml" },
		"含 NUL":       func(r *StartCoreRequest) { r.LogPath = "/tmp/a\x00b" },
		"secret 太短":   func(r *StartCoreRequest) { r.Secret = "short" },
		"secret 越界字符": func(r *StartCoreRequest) { r.Secret = "0123456789abcde?" },
		"未知 mode":     func(r *StartCoreRequest) { r.Mode = "daemon" },
	}
	for name, mutate := range bad {
		req := valid
		mutate(&req)
		err := req.Validate()
		if err == nil {
			t.Fatalf("%s: 应拒绝", name)
		}
		if code := errCode(t, err); code != CodeInvalidRequest {
			t.Fatalf("%s: code = %q", name, code)
		}
	}
}

func TestSetProxyRequest_Validate(t *testing.T) {
	t.Parallel()

	valid := SetProxyRequest{Host: "127.0.0.1", Port: 7897, Bypass: []string{"127.0.0.1", "localhost", "10.0.0.0/8"}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("合法请求被拒: %v", err)
	}

	bad := map[string]SetProxyRequest{
		"空 host":   {Host: "", Port: 7897},
		"端口为零":     {Host: "127.0.0.1", Port: 0},
		"端口越界":     {Host: "127.0.0.1", Port: 70000},
		"空旁路条目":    {Host: "127.0.0.1", Port: 7897, Bypass: []string{""}},
		"旁路含空白":    {Host: "127.0.0.1", Port: 7897, Bypass: []string{"a b"}},
		"pac 与空旁路": {PAC: "http://127.0.0.1:7890/pac", Bypass: []string{" "}},
	}
	for name, req := range bad {
		if err := req.Validate(); err == nil {
			t.Fatalf("%s: 应拒绝", name)
		}
	}

	if err := (SetProxyRequest{PAC: "http://127.0.0.1/pac"}).Validate(); err != nil {
		t.Fatalf("只给 pac 时应通过: %v", err)
	}
}

func TestValidateBypass_CountLimit(t *testing.T) {
	t.Parallel()

	list := make([]string, MaxBypassItems+1)
	for i := range list {
		list[i] = "127.0.0.1"
	}
	if err := ValidateBypass(list); err == nil {
		t.Fatal("超出条目上限应被拒绝")
	}
}

func TestReplaceCoreRequest_Validate(t *testing.T) {
	t.Parallel()

	if err := (ReplaceCoreRequest{ConfigPath: "/tmp/clash-verge.yaml"}).Validate(); err != nil {
		t.Fatalf("合法路径被拒: %v", err)
	}
	if err := (ReplaceCoreRequest{}).Validate(); err == nil {
		t.Fatal("空路径应被拒绝")
	}
}

func TestCode_KindMapping(t *testing.T) {
	t.Parallel()

	cases := map[Code]errs.Kind{
		CodePermission:      errs.KindNoPrivilege,
		CodeNotInstalled:    errs.KindServiceAbsent,
		CodeVersionMismatch: errs.KindConflict,
		CodeProtoMismatch:   errs.KindConflict,
		CodeBusy:            errs.KindConflict,
		CodeInvalidRequest:  errs.KindInvalidConfig,
		CodeCoreStartFailed: errs.KindCoreNotReady,
		CodeCoreNotRunning:  errs.KindCoreNotReady,
		CodeTimeout:         errs.KindTimeout,
		CodeUnsupported:     errs.KindUnsupported,
		CodeInternal:        errs.KindUnknown,
		CodeOK:              errs.KindUnknown,
	}
	for code, want := range cases {
		if got := code.Kind(); got != want {
			t.Fatalf("%q.Kind() = %q, want %q", code, got, want)
		}
		if !code.Valid() {
			t.Fatalf("%q 应为合法结果码", code)
		}
	}
	if Code("bogus").Valid() {
		t.Fatal("未知结果码不应合法")
	}
}

func TestAsError_PreservesKindAndCode(t *testing.T) {
	t.Parallel()

	err := AsError("startCore", CodePermission, "授权被取消")
	if got := errs.KindOf(err); got != errs.KindNoPrivilege {
		t.Fatalf("KindOf = %q, want %q", got, errs.KindNoPrivilege)
	}
	var perr *Error
	if !errors.As(err, &perr) || perr.Code != CodePermission {
		t.Fatalf("无法取回结果码: %v", err)
	}
}

// errCode 取出帧层错误的 Code。
func errCode(t *testing.T, err error) Code {
	t.Helper()
	var perr *ProtocolError
	if !errors.As(err, &perr) {
		t.Fatalf("err = %v, want *ProtocolError", err)
	}
	return perr.Code
}

func TestReadRequest_IgnoresUnknownFields(t *testing.T) {
	t.Parallel()

	body := `{"op":"ping","future":true,"data":{"x":1}}`
	var buf bytes.Buffer
	if err := WriteFrame(&buf, Frame{Kind: KindRequest, ID: 1, Body: []byte(body)}); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	_, op, raw, err := ReadRequest(&buf)
	if err != nil {
		t.Fatalf("ReadRequest: %v", err)
	}
	if op != OpPing {
		t.Fatalf("op = %q", op)
	}
	var decoded map[string]json.RawMessage
	if err := DecodeRequest(raw, &decoded); err != nil {
		t.Fatalf("未知字段不应导致失败: %v", err)
	}
}
