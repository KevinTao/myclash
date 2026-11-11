package app

import (
	"testing"
	"time"
)

func TestTestNode_UpdatesOnlyThatRow(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	cli := &delayKernelClient{
		fakeKernelClient: fakeKernelClient{proxies: sampleProxies()},
		delays:           map[string]int{"HK 01": 55},
	}
	a.SetKernel(&fakeEngine{}, cli, 7897)

	published := make(chan struct{}, 32)
	a.onPublish = func() { published <- struct{}{} }

	a.StartKernel([]byte("proxies: []\n"))
	<-published
	<-published
	a.flush()

	a.TestNode("GLOBAL", "HK 01")

	deadline := time.Now().Add(5 * time.Second)
	for {
		a.flush()
		got := map[string]int{}
		for _, row := range a.Snapshot().Proxies.Rows {
			if row.Kind == RowNode && row.Delay > 0 {
				got[row.Name] = row.Delay
			}
		}
		if got["HK 01"] == 55 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("单节点测速未生效：%v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
