package logger

import "sync"

// Ring 提供固定容量的线程安全错误保全日志环形缓冲。
//
// 当缓冲区满时，优先淘汰最旧的非 error 日志；仅当缓冲内全部为 error 日志时，
// 才淘汰最旧的 error 条目并递增 droppedErr 计数。
type Ring struct {
	mu            sync.Mutex
	maxLines      int
	nextSeq       uint64
	entries       []Entry
	droppedNonErr int
	droppedErr    int
}

// NewRing 创建容量为 maxLines 的错误保全环形缓冲，并可选预载初始条目与起始序号。
func NewRing(maxLines int, initial []Entry, startSeq uint64) *Ring {
	if maxLines <= 0 {
		maxLines = defaultMaxLines
	}
	cp := make([]Entry, len(initial))
	copy(cp, initial)
	if len(cp) > maxLines {
		cp = cp[len(cp)-maxLines:]
	}
	return &Ring{
		maxLines: maxLines,
		nextSeq:  startSeq,
		entries:  cp,
	}
}

// Push 写入一条日志条目并自动分配递增全局序号，返回包含最终 Seq 的条目副本。
func (r *Ring) Push(entry Entry) Entry {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.nextSeq++
	entry.Seq = r.nextSeq
	if len(r.entries) >= r.maxLines {
		r.evictOneLocked()
	}
	r.entries = append(r.entries, entry)
	return entry
}

// Snapshot 返回当前缓冲条目浅拷贝及累计非错误/错误淘汰数量。
func (r *Ring) Snapshot() (entries []Entry, droppedNonErr, droppedErr int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cp := make([]Entry, len(r.entries))
	copy(cp, r.entries)
	return cp, r.droppedNonErr, r.droppedErr
}

// Clear 清空内存环形缓冲及淘汰计数，并保留单调递增序号避免 UI 列表 Key 冲突。
func (r *Ring) Clear() {
	r.mu.Lock()
	r.entries = r.entries[:0]
	r.droppedNonErr = 0
	r.droppedErr = 0
	r.mu.Unlock()
}

// evictOneLocked 淘汰一条最旧非 error 条目；全为 error 时退回淘汰最旧 error。
func (r *Ring) evictOneLocked() {
	dropIdx := 0
	foundNonErr := false
	for i, existing := range r.entries {
		if existing.Level != LevelError {
			dropIdx = i
			foundNonErr = true
			break
		}
	}
	if foundNonErr {
		r.droppedNonErr++
	} else {
		r.droppedErr++
	}
	copy(r.entries[dropIdx:], r.entries[dropIdx+1:])
	r.entries = r.entries[:len(r.entries)-1]
}
