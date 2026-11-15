package app

import (
	"context"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/core/logger"
)

// buildLogsVM 根据当前来源、最低级别门槛、关键词与排序方向投影只读 LogsVM。
func buildLogsVM(rt *logsRuntime, appSrc logEntrySource) LogsVM {
	srcData := selectLogSource(rt, appSrc)
	minRank := logLevelRank(rt.level)
	queryLower := strings.ToLower(strings.TrimSpace(rt.query))

	filtered := filterLogEntries(srcData.entries, rt.source, minRank, queryLower)
	if rt.descending && len(filtered) > 1 {
		reverseLogEntries(filtered)
	}
	return LogsVM{
		Source:          rt.source,
		Level:           rt.level,
		Query:           rt.query,
		Paused:          rt.paused,
		Descending:      rt.descending,
		StreamConnected: rt.streamConnected,
		Reconnecting:    rt.reconnecting,
		StreamError:     rt.streamErr,
		DroppedNonErr:   srcData.droppedNonErr,
		DroppedErr:      srcData.droppedErr,
		Entries:         filtered,
	}
}

// selectLogSource 从内核环形缓冲或应用日志快照中选择活跃数据源。
func selectLogSource(rt *logsRuntime, appSrc logEntrySource) logEntrySource {
	if rt.source == LogSourceApp {
		return appSrc
	}
	if rt.coreRing == nil {
		return logEntrySource{}
	}
	entries, droppedNonErr, droppedErr := rt.coreRing.Snapshot()
	return logEntrySource{
		entries:       entries,
		droppedNonErr: droppedNonErr,
		droppedErr:    droppedErr,
	}
}

// filterLogEntries 按级别下限和大小写不敏感子串筛选日志条目。
func filterLogEntries(
	raw []logger.Entry, srcName string, minRank int, queryLower string,
) []LogEntryVM {
	out := make([]LogEntryVM, 0, len(raw))
	for _, e := range raw {
		lvl := normalizeLogLevel(e.Level)
		if logLevelRank(lvl) < minRank {
			continue
		}
		if queryLower != "" && !matchesLogQuery(e.Message, queryLower) {
			continue
		}
		entrySrc := e.Source
		if entrySrc == "" {
			entrySrc = srcName
		}
		out = append(out, LogEntryVM{
			Seq:     e.Seq,
			Time:    e.Time,
			Level:   lvl,
			Source:  entrySrc,
			Message: e.Message,
		})
	}
	return out
}

// matchesLogQuery 检查日志消息或已脱敏文本是否包含检索关键词。
func matchesLogQuery(msg, queryLower string) bool {
	return strings.Contains(strings.ToLower(msg), queryLower)
}

// reverseLogEntries 原地倒置日志切片，用于在倒序模式下把最新记录置于顶部。
func reverseLogEntries(items []LogEntryVM) {
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
}

// normalizeFilterLevel 规范化工具栏级别筛选取值，允许包含 all 全部级别。
func normalizeFilterLevel(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), LogLevelAll) {
		return LogLevelAll
	}
	return normalizeLogLevel(raw)
}

// normalizeLogLevel 将内核或 slog 的多样化级别写法统一归并为四档标准级别常量。
func normalizeLogLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return LogLevelDebug
	case "warn", "warning":
		return LogLevelWarning
	case "err", "error":
		return LogLevelError
	default:
		return LogLevelInfo
	}
}

// logLevelRank 返回日志级别用于阈值比较的整数序。
func logLevelRank(level string) int {
	switch level {
	case LogLevelAll:
		return 0
	case LogLevelDebug:
		return 1
	case LogLevelInfo:
		return 2
	case LogLevelWarning:
		return 3
	case LogLevelError:
		return 4
	default:
		return 2
	}
}

// nextLogsBackoff 按两倍指数递增并封顶于最大退避上限。
func nextLogsBackoff(curr, max time.Duration) time.Duration {
	if curr <= 0 {
		curr = defaultLogsBackoffInit
	}
	next := curr * 2
	if max > 0 && next > max {
		return max
	}
	return next
}

// sleepContext 等待指定间隔或随 context 提前退出。
func sleepContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
