package app

import (
	"context"
	"errors"
	"testing"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
)

// fakeImporter 是同步返回结果的导入器，done 在调用后关闭，供测试等待。
type fakeImporter struct {
	done chan struct{}
	item profiles.Item
	err  error
}

func (f *fakeImporter) ImportURL(context.Context, string) (profiles.Item, error) {
	defer close(f.done)
	return f.item, f.err
}

func (f *fakeImporter) ImportURLWith(context.Context, string, bool) (profiles.Item, error) {
	defer close(f.done)
	return f.item, f.err
}

func (f *fakeImporter) ImportURLNew(context.Context, string) (profiles.Item, error) {
	defer close(f.done)
	return f.item, f.err
}

func (f *fakeImporter) ImportURLNewWith(context.Context, string, bool) (profiles.Item, error) {
	defer close(f.done)
	return f.item, f.err
}

func (f *fakeImporter) ImportFile(context.Context, string) (profiles.Item, error) {
	defer close(f.done)
	return f.item, f.err
}

func newImportTestApp(f *fakeImporter) (*App, <-chan struct{}) {
	a := New()
	a.schedule = func(*App) {} // 由测试显式 flush
	a.importer = f

	published := make(chan struct{}, 4)
	a.onPublish = func() { published <- struct{}{} }
	return a, published
}

func TestImportURL_Success_UpdatesProfileCard(t *testing.T) {
	t.Parallel()

	f := &fakeImporter{
		done: make(chan struct{}),
		item: profiles.Item{UID: "abc", Name: "机场 A", Status: profiles.StatusActive, Updated: 1_700_000_000},
	}
	a, published := newImportTestApp(f)

	a.ImportURL("https://example.com/sub")
	<-published // 进行中状态已入队
	a.flush()

	if !a.Snapshot().Home.Import.Busy {
		t.Fatal("导入开始后应为进行中状态")
	}

	<-f.done
	<-published // 结果已入队
	a.flush()

	snap := a.Snapshot()
	if snap.Home.Import.Busy {
		t.Fatal("导入结束后不应仍为进行中")
	}
	if !snap.Home.Profile.HasProfile || snap.Home.Profile.Name != "机场 A" {
		t.Fatalf("配置卡未更新：%+v", snap.Home.Profile)
	}
}

func TestImportURL_Failure_ReportsKind(t *testing.T) {
	t.Parallel()

	f := &fakeImporter{
		done: make(chan struct{}),
		err:  errs.Wrap(errs.KindTimeout, "拉取订阅", errors.New("deadline exceeded")),
	}
	a, published := newImportTestApp(f)

	a.ImportURL("https://example.com/sub")
	<-published
	a.flush()
	<-f.done
	<-published
	a.flush()

	snap := a.Snapshot()
	if snap.Home.Import.Kind != string(errs.KindTimeout) {
		t.Fatalf("Kind = %q, want %q", snap.Home.Import.Kind, errs.KindTimeout)
	}
	if snap.Home.Profile.HasProfile {
		t.Fatal("失败时不应生成配置卡")
	}
}

func TestImportURL_WithoutDataDir_ReportsError(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	a.ImportURL("https://example.com/sub")
	a.flush()

	if got := a.Snapshot().Home.Import.Kind; got == "" {
		t.Fatal("数据目录未设置时应记录错误")
	}
}
