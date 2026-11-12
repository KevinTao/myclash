package enhance

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// BenchmarkRun_NoOverride 是 SC-005 的量化检查：无脚本管道单次 ≤150ms。
func BenchmarkRun_NoOverride(b *testing.B) {
	body, err := os.ReadFile(filepath.Join("testdata", "body.yaml"))
	if err != nil {
		b.Fatal(err)
	}
	in := Input{Body: body, MixedPort: 7897}

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := Run(context.Background(), in); err != nil {
			b.Fatal(err)
		}
	}
}
