package logger

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 日志级别与来源标识常量，供应用日志器与观测视图共享。
const (
	LevelDebug   = "debug"
	LevelInfo    = "info"
	LevelWarning = "warning"
	LevelError   = "error"
	SourceApp    = "app"

	logFileName     = "myclash.log"
	defaultMaxBytes = int64(5 << 20)
	defaultMaxLines = 5000
	dirPerm         = os.FileMode(0o700)
	filePerm        = os.FileMode(0o600)
)

// Options 配置应用日志器的磁盘目录、单文件上限与内存环缓冲容量。
type Options struct {
	// Dir 指定日志目录路径；目录不存在时按 0700 权限创建。
	Dir string
	// MaxBytes 指定 myclash.log 触发轮转为 myclash.log.1 的字节阈值，默认 5 MiB。
	MaxBytes int64
	// MaxLines 指定内存中最多保留的日志条目数，默认 5000。
	MaxLines int
}

// Entry 表示内存缓冲或启动预载入的一条结构化日志。
type Entry struct {
	// Seq 为全局单调递增序号，供 UI 列表生成稳定行键。
	Seq uint64
	// Time 为格式化后的时间戳文本。
	Time string
	// Level 为 debug、info、warning 或 error。
	Level string
	// Source 固定为 SourceApp，与内核日志区分。
	Source string
	// Message 为脱敏后的日志正文（含结构化属性）。
	Message string
}

// Logger 管理应用侧脱敏结构化日志的磁盘轮转与错误保全内存环形缓冲。
type Logger struct {
	mu       sync.Mutex
	dir      string
	path     string
	maxBytes int64
	file     *os.File
	curSize  int64
	ring     *Ring
	closed   bool
	subs     map[uint64]chan struct{}
	subSeq   uint64
}

// New 创建并初始化应用日志器，预载已有日志文件末尾最多 MaxLines 行记录。
func New(opts Options) (*Logger, error) {
	if strings.TrimSpace(opts.Dir) == "" {
		return nil, errors.New("日志目录不能为空")
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	maxLines := opts.MaxLines
	if maxLines <= 0 {
		maxLines = defaultMaxLines
	}

	if err := os.MkdirAll(opts.Dir, dirPerm); err != nil {
		return nil, fmt.Errorf("创建日志目录: %w", err)
	}
	if err := os.Chmod(opts.Dir, dirPerm); err != nil {
		return nil, fmt.Errorf("设置日志目录权限: %w", err)
	}

	path := filepath.Join(opts.Dir, logFileName)
	preloaded, seq, err := preloadTail(path, maxLines)
	if err != nil {
		return nil, err
	}

	f, size, err := openLogFile(path)
	if err != nil {
		return nil, err
	}

	return &Logger{
		dir:      opts.Dir,
		path:     path,
		maxBytes: maxBytes,
		file:     f,
		curSize:  size,
		ring:     NewRing(maxLines, preloaded, seq),
		subs:     make(map[uint64]chan struct{}),
	}, nil
}

// Handler 返回接入 slog 的处理器，所有输出都会先脱敏再写入缓冲与磁盘。
func (l *Logger) Handler() slog.Handler {
	return &slogHandler{logger: l}
}

// SnapshotEntries 返回内存环形缓冲条目的浅拷贝以及累计淘汰统计。
func (l *Logger) SnapshotEntries() (entries []Entry, droppedNonErr, droppedErr int) {
	return l.ring.Snapshot()
}

// Clear 清空内存环形缓冲与淘汰计数；磁盘上的历史日志文件保持不变。
func (l *Logger) Clear() {
	l.mu.Lock()
	l.ring.Clear()
	l.notifyLocked()
	l.mu.Unlock()
}

// Subscribe 注册变更通知通道，并在不再需要时通过返回的取消函数释放。
func (l *Logger) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	l.mu.Lock()
	l.subSeq++
	id := l.subSeq
	l.subs[id] = ch
	l.mu.Unlock()

	var once sync.Once
	return ch, func() {
		once.Do(func() {
			l.mu.Lock()
			delete(l.subs, id)
			l.mu.Unlock()
		})
	}
}

// Flush 把当前已写入缓冲区的数据刷盘。
func (l *Logger) Flush() error {
	l.mu.Lock()
	f := l.file
	l.mu.Unlock()
	if f == nil {
		return nil
	}
	return f.Sync()
}

// Close 刷盘并关闭底层日志文件；关闭后不再写入磁盘。
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.closed = true
	if l.file == nil {
		return nil
	}
	err := l.file.Sync()
	if closeErr := l.file.Close(); closeErr != nil && err == nil {
		err = closeErr
	}
	l.file = nil
	return err
}

// appendEntry 写入一条已脱敏日志到错误保全环形缓冲和磁盘文件，并触发轮转与订阅通知。
func (l *Logger) appendEntry(ts, level, msg string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	entry := l.ring.Push(Entry{
		Time:    ts,
		Level:   level,
		Source:  SourceApp,
		Message: Sanitize(strings.NewReplacer("\r", " ", "\n", " ").Replace(msg)),
	})

	var writeErr error
	if !l.closed && l.file != nil {
		line := formatDiskLine(entry)
		if l.curSize > 0 && l.curSize+int64(len(line)) > l.maxBytes {
			writeErr = l.rotateLocked()
		}
		if writeErr == nil && l.file != nil {
			n, err := l.file.WriteString(line)
			l.curSize += int64(n)
			writeErr = err
		}
	}

	l.notifyLocked()
	return writeErr
}

// rotateLocked 将 myclash.log 轮转为 myclash.log.1 并以 0600 重建当前日志文件。
func (l *Logger) rotateLocked() error {
	if l.file != nil {
		_ = l.file.Sync()
		_ = l.file.Close()
		l.file = nil
	}
	if err := os.Rename(l.path, l.path+".1"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("轮转日志文件: %w", err)
	}
	f, size, err := openLogFile(l.path)
	if err != nil {
		return err
	}
	l.file = f
	l.curSize = size
	return nil
}

// notifyLocked 非阻塞向所有订阅方发送日志更新信号。
func (l *Logger) notifyLocked() {
	for _, ch := range l.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// openLogFile 以 0600 权限追加打开日志文件并返回当前字节数。
func openLogFile(path string) (*os.File, int64, error) {
	//nolint:gosec // 路径受限于受控日志目录
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, filePerm)
	if err != nil {
		return nil, 0, fmt.Errorf("打开日志文件: %w", err)
	}
	if err := os.Chmod(path, filePerm); err != nil {
		_ = f.Close()
		return nil, 0, fmt.Errorf("设置日志文件权限: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, fmt.Errorf("读取日志文件信息: %w", err)
	}
	return f, info.Size(), nil
}

// preloadTail 在启动时从已有日志文件尾部读取不超过 maxLines 条历史记录。
func preloadTail(path string, maxLines int) ([]Entry, uint64, error) {
	f, err := os.Open(path) //nolint:gosec // 路径受限于日志目录
	if errors.Is(err, os.ErrNotExist) {
		return make([]Entry, 0, min(maxLines, 64)), 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("读取历史日志: %w", err)
	}
	defer func() { _ = f.Close() }()

	ring := make([]Entry, 0, min(maxLines, 256))
	var seq uint64
	reader := bufio.NewReaderSize(f, 16*1024)
	for {
		line, readErr := reader.ReadString('\n')
		if trimmed := strings.TrimRight(line, "\r\n"); trimmed != "" {
			seq++
			entry := parseDiskLine(seq, trimmed)
			if len(ring) >= maxLines {
				copy(ring, ring[1:])
				ring[len(ring)-1] = entry
			} else {
				ring = append(ring, entry)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, 0, fmt.Errorf("扫描历史日志: %w", readErr)
		}
	}
	return ring, seq, nil
}

// formatDiskLine 把 Entry 编码为单行可读日志文本。
func formatDiskLine(e Entry) string {
	return e.Time + " [" + strings.ToUpper(e.Level) + "] " + e.Message + "\n"
}

// parseDiskLine 解析磁盘日志单行并强制再次脱敏，兜底历史脏数据。
func parseDiskLine(seq uint64, line string) Entry {
	if ts, rest, ok := strings.Cut(line, " ["); ok {
		if lvl, msg, hasMsg := strings.Cut(rest, "] "); hasMsg {
			return Entry{
				Seq:     seq,
				Time:    ts,
				Level:   normalizeLevelString(lvl),
				Source:  SourceApp,
				Message: Sanitize(msg),
			}
		}
	}
	return Entry{
		Seq:     seq,
		Level:   LevelInfo,
		Source:  SourceApp,
		Message: Sanitize(line),
	}
}

// normalizeLevelString 将日志行里的级别文本归一为四个标准常量之一。
func normalizeLevelString(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return LevelDebug
	case "warn", "warning":
		return LevelWarning
	case "error":
		return LevelError
	default:
		return LevelInfo
	}
}

// slogHandler 将标准库 slog.Record 转写入 Logger。
type slogHandler struct {
	logger *Logger
	groups []string
	attrs  []slog.Attr
}

// Enabled 接收全级别应用日志，由观察页面按需筛选展示。
func (h *slogHandler) Enabled(_ context.Context, _ slog.Level) bool {
	return true
}

// Handle 格式化 slog 记录与上下文属性后交给 Logger 脱敏入库。
func (h *slogHandler) Handle(_ context.Context, r slog.Record) error {
	ts := r.Time
	if ts.IsZero() {
		ts = time.Now()
	}
	var b strings.Builder
	b.WriteString(r.Message)
	for _, a := range h.attrs {
		appendAttrText(&b, h.groups, a)
	}
	r.Attrs(func(a slog.Attr) bool {
		appendAttrText(&b, h.groups, a)
		return true
	})
	stamp := ts.Format("2006-01-02 15:04:05.000")
	return h.logger.appendEntry(stamp, mapSlogLevel(r.Level), b.String())
}

// WithAttrs 返回附加静态属性后的子处理器。
func (h *slogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	merged := make([]slog.Attr, 0, len(h.attrs)+len(attrs))
	merged = append(merged, h.attrs...)
	for _, a := range attrs {
		merged = append(merged, prefixAttr(h.groups, a))
	}
	return &slogHandler{
		logger: h.logger,
		groups: append([]string(nil), h.groups...),
		attrs:  merged,
	}
}

// WithGroup 返回进入子分组后的处理器。
func (h *slogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	groups := make([]string, len(h.groups)+1)
	copy(groups, h.groups)
	groups[len(h.groups)] = name
	return &slogHandler{
		logger: h.logger,
		groups: groups,
		attrs:  append([]slog.Attr(nil), h.attrs...),
	}
}

// prefixAttr 为预先绑定的 slog 属性补齐当时的分组前缀。
func prefixAttr(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 || a.Key == "" {
		return a
	}
	return slog.Attr{Key: strings.Join(groups, ".") + "." + a.Key, Value: a.Value}
}

// appendAttrText 将 slog.Attr 展开成 key=value 追加到日志文本末尾。
func appendAttrText(b *strings.Builder, groups []string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}
	if a.Value.Kind() == slog.KindGroup {
		sub := a.Value.Group()
		nextGroups := groups
		if a.Key != "" {
			nextGroups = append(append([]string(nil), groups...), a.Key)
		}
		for _, child := range sub {
			appendAttrText(b, nextGroups, child)
		}
		return
	}
	key := a.Key
	if len(groups) > 0 {
		key = strings.Join(groups, ".") + "." + key
	}
	b.WriteByte(' ')
	b.WriteString(key)
	b.WriteByte('=')
	writeAttrValue(b, a.Value)
}

// writeAttrValue 将 slog.Value 转换为紧凑字符串表示。
func writeAttrValue(b *strings.Builder, v slog.Value) {
	switch v.Kind() {
	case slog.KindString:
		s := v.String()
		if strings.ContainsAny(s, " \t\"") {
			b.WriteString(strconv.Quote(s))
		} else {
			b.WriteString(s)
		}
	case slog.KindInt64:
		b.WriteString(strconv.FormatInt(v.Int64(), 10))
	case slog.KindUint64:
		b.WriteString(strconv.FormatUint(v.Uint64(), 10))
	case slog.KindBool:
		b.WriteString(strconv.FormatBool(v.Bool()))
	default:
		b.WriteString(v.String())
	}
}

// mapSlogLevel 将 slog.Level 映射为 debug/info/warning/error 四个标准级别。
func mapSlogLevel(lvl slog.Level) string {
	switch {
	case lvl < slog.LevelInfo:
		return LevelDebug
	case lvl < slog.LevelWarn:
		return LevelInfo
	case lvl < slog.LevelError:
		return LevelWarning
	default:
		return LevelError
	}
}
