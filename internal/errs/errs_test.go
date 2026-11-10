package errs_test

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/myclash/myclash/internal/errs"
)

func TestWrap_NilError_ReturnsNil(t *testing.T) {
	t.Parallel()

	if err := errs.Wrap(errs.KindNetwork, "拉取订阅", nil); err != nil {
		t.Fatalf("Wrap(nil) = %v, want nil", err)
	}
}

func TestKindOf_ThroughNestedWrapping(t *testing.T) {
	t.Parallel()

	base := errs.Wrap(errs.KindNoPrivilege, "写入系统代理", errors.New("operation not permitted"))
	err := fmt.Errorf("应用设置: %w", base)

	if got := errs.KindOf(err); got != errs.KindNoPrivilege {
		t.Fatalf("KindOf = %q, want %q", got, errs.KindNoPrivilege)
	}
}

func TestKindOf_Unclassified_IsUnknown(t *testing.T) {
	t.Parallel()

	if got := errs.KindOf(io.EOF); got != errs.KindUnknown {
		t.Fatalf("KindOf(io.EOF) = %q, want %q", got, errs.KindUnknown)
	}
}

func TestError_Message_IncludesOp(t *testing.T) {
	t.Parallel()

	err := errs.Wrap(errs.KindTimeout, "等待内核就绪", errors.New("deadline exceeded"))
	want := "等待内核就绪: deadline exceeded"
	if got := err.Error(); got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}

func TestError_Is_StillMatchesCause(t *testing.T) {
	t.Parallel()

	err := errs.Wrap(errs.KindNetwork, "拉取订阅", io.ErrUnexpectedEOF)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("errors.Is 无法穿透到原因，Unwrap 实现有误")
	}
}
