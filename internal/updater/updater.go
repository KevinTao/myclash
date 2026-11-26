// Package updater 封装 mygo.Updater 自动更新能力与 Markdown 版本说明分级解析（ST-37）。
package updater

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo"
)

// ErrDisabled 表示当前构建未启用自动更新（如开发运行或包管理器只读安装）。
var ErrDisabled = errors.New("当前构建未启用自动更新")

// 更新器生命周期阶段与版本说明分级常量。
const (
	PhaseIdle          Phase = "idle"
	PhaseChecking      Phase = "checking"
	PhaseUpToDate      Phase = "up_to_date"
	PhaseAvailable     Phase = "available"
	PhaseDownloading   Phase = "downloading"
	PhaseReadyRelaunch Phase = "ready_relaunch"
	PhaseDisabled      Phase = "disabled"
	PhaseError         Phase = "error"

	SeverityWarning = "warning"
	SeverityInfo    = "info"
	SeverityNormal  = "normal"
)

// Phase 表示应用自动更新器的当前阶段。
type Phase string

// NoteLine 表示经过分级解析的单行版本说明（ST-37）。
type NoteLine struct {
	// Severity 取 SeverityWarning、SeverityInfo 或 SeverityNormal。
	Severity string
	// Text 是去除 Markdown 前缀后的可读正文。
	Text string
}

// Release 描述检查到的单个可安装新版本。
type Release struct {
	// Version 是新版本号（如 0.7.0）。
	Version string
	// Notes 是原始 Markdown 版本说明。
	Notes string
	// Date 是版本构建日期字符串（YYYY-MM-DD）。
	Date string
	// Install 下载、验签并替换磁盘上的应用包；支持 ctx 取消与进度回调。
	Install func(ctx context.Context, progress func(downloaded, total int64)) error
}

// Backend 是应用更新器的底层调用面（生产适配 mygo.Updater，测试注入替身）。
type Backend interface {
	// Enabled 报告当前构建与安装目录是否支持应用内自更新。
	Enabled() bool
	// SetPrereleases 切换是否接收预发布版本。
	SetPrereleases(on bool)
	// Check 查询是否有高于当前运行版本的新版本；无更新时返回 nil, nil。
	Check(ctx context.Context) (*Release, error)
}

// State 是推送给界面层的只读更新器视图状态。
type State struct {
	// Phase 是当前生命周期阶段。
	Phase Phase
	// Enabled 报告当前构建是否具备应用内自更新能力。
	Enabled bool
	// Prerelease 报告当前是否接收预发布通道。
	Prerelease bool
	// Version 是发现的新版本号。
	Version string
	// Date 是新版本发布日期。
	Date string
	// Notes 是分级解析后的版本说明条目。
	Notes []NoteLine
	// Downloaded 是当前已下载字节数。
	Downloaded int64
	// Total 是更新包总字节数（未知时为 0）。
	Total int64
	// Error 保存检查或下载失败时的可读错误信息。
	Error string
}

// MygoBackend 将 github.com/egoist/mygo.Updater 适配为 Backend 接口。
type MygoBackend struct{}

// NewMygoBackend 返回复用 mygo.Updater 单例的生产更新后端。
func NewMygoBackend() *MygoBackend { return &MygoBackend{} }

// Enabled 转发 mygo.Updater.Enabled。
func (MygoBackend) Enabled() bool { return mygo.Updater.Enabled() }

// SetPrereleases 转发 mygo.Updater.SetPrereleases。
func (MygoBackend) SetPrereleases(on bool) { mygo.Updater.SetPrereleases(on) }

// Check 调用 mygo.Updater.Check 并将结果转换为 Release。
func (MygoBackend) Check(ctx context.Context) (*Release, error) {
	if !mygo.Updater.Enabled() {
		return nil, ErrDisabled
	}
	up, err := mygo.Updater.Check(ctx)
	if err != nil {
		if errors.Is(err, mygo.ErrUpdatesDisabled) {
			return nil, ErrDisabled
		}
		return nil, err
	}
	if up == nil {
		return nil, nil
	}
	dateStr := ""
	if !up.Date.IsZero() {
		dateStr = up.Date.Format("2006-01-02")
	}
	return &Release{
		Version: up.Version,
		Notes:   up.Notes,
		Date:    dateStr,
		Install: up.Install,
	}, nil
}

// ParseNotes 将 Markdown 版本说明解析为带警告/提示/常规分级的展示行（ST-37）。
func ParseNotes(raw string) []NoteLine {
	var out []NoteLine
	nextSev := SeverityNormal
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			nextSev = SeverityNormal
			continue
		}
		if sev, ok := parseCalloutTag(trimmed); ok {
			nextSev = sev
			continue
		}
		sev := classifyNoteLine(trimmed, nextSev)
		clean := cleanMarkdownPrefix(trimmed)
		if clean != "" {
			out = append(out, NoteLine{Severity: sev, Text: clean})
		}
	}
	return out
}

// parseCalloutTag 识别 GitHub Flavored Markdown 告警块标签。
func parseCalloutTag(line string) (string, bool) {
	upper := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(line, ">")))
	switch {
	case strings.HasPrefix(upper, "[!WARNING]"), strings.HasPrefix(upper, "[!CAUTION]"):
		return SeverityWarning, true
	case strings.HasPrefix(upper, "[!NOTE]"), strings.HasPrefix(upper, "[!TIP]"),
		strings.HasPrefix(upper, "[!IMPORTANT]"):
		return SeverityInfo, true
	}
	return "", false
}

// classifyNoteLine 根据关键词与当前告警块上下文判定单行严重级别。
func classifyNoteLine(line, inherited string) string {
	if inherited != SeverityNormal && strings.HasPrefix(line, ">") {
		return inherited
	}
	upper := strings.ToUpper(line)
	if strings.Contains(upper, "BREAKING") || strings.Contains(upper, "WARNING:") ||
		strings.Contains(line, "警告") || strings.Contains(line, "破坏性") {
		return SeverityWarning
	}
	if strings.Contains(upper, "NOTE:") || strings.Contains(upper, "TIP:") ||
		strings.Contains(line, "提示") {
		return SeverityInfo
	}
	return SeverityNormal
}

// cleanMarkdownPrefix 去除引用、标题与列表符号，保留干净文本。
func cleanMarkdownPrefix(line string) string {
	s := strings.TrimSpace(strings.TrimLeft(line, ">#*- "))
	return s
}
