// Package enhance 把用户配置经固定阶段加工成内核可接受的运行配置。
//
// 全链路使用 yaml.Node，避免合并/脚本阶段丢失键序、注释与未知字段；
// 阶段顺序固定，失败时返回阶段名与行号，调用方据此回滚到上一版。
package enhance

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/errs"
)

// TunSettings 是配置管道使用的 TUN 白名单字段。
//
// 它与 verge.TunSettings 同构；单独定义是为了让管道不依赖应用设置包。
type TunSettings struct {
	// Stack 取 mips、gvisor、system 或 mixed。
	Stack string
	// Device 是自定义网卡名；空表示由内核分配。
	Device string
	// AutoRoute 控制是否自动接管路由。
	AutoRoute bool
	// RouteExcludeAddress 是不接管的目标网段（CIDR）。
	RouteExcludeAddress []string
	// StrictRoute 控制是否启用严格路由。
	StrictRoute bool
	// AutoDetectInterface 控制是否自动探测出口网卡。
	AutoDetectInterface bool
	// DNSHijack 是劫持的 DNS 地址列表。
	DNSHijack []string
	// DNSMode 是内核的 DNS 模式；空表示内核默认。
	DNSMode string
	// MTU 是 TUN 网卡的最大传输单元；0 表示内核默认。
	MTU int
	// AutoRedirect 仅在 Linux 生效。
	AutoRedirect bool
}

// Input 是一次管道执行的输入。
type Input struct {
	// ProfileName 是当前配置名，脚本可通过第二个参数读取。
	ProfileName string
	// Body 是配置正文（YAML）。
	Body []byte
	// GlobalMerge 是全局 Merge 内容；空表示未启用。
	GlobalMerge []byte
	// GlobalScript 是全局 Script 内容；空表示未启用。
	GlobalScript []byte
	// ProfileMerge 是配置级 Merge 内容；空表示未启用。
	ProfileMerge []byte
	// ProfileScript 是配置级 Script 内容；空表示未启用。
	ProfileScript []byte
	// MixedPort 是界面指定的混合端口。
	MixedPort int
	// HomeDir 是内核工作目录，校验 GEOIP/GEOSITE 规则时用于查找本地地理数据；
	// 为空时沿用 mihomo 的默认目录。
	HomeDir string
	// TUNEnabled 是界面下发的 TUN 开关；它是唯一决定 tun.enable 的来源。
	TUNEnabled bool
	// Tun 是 TUN 白名单字段的偏好值；非法值在写入前归一化。
	Tun TunSettings
	// Core 是界面下发的内核参数偏好；零值时保持既有默认行为。
	Core CoreSettings
	// DNSEnabled 控制是否应用独立 DNS 覆写（ST-19）。
	DNSEnabled bool
	// DNS 是独立 DNS 覆写内容；仅在 DNSEnabled 为真时写入运行时配置。
	DNS DNSSettings
	// Chains 是独立链式代理覆写层内容；无启用条目时不改动 proxies 与 proxy-groups。
	Chains chains.Config
	// ValidateChain 指定本次保存时必须能在 Merge/Script 处理后的配置中使用的链。
	ValidateChain string
	// Rules 是独立自定义规则覆写层内容；为空时不改动 rules 列表。
	Rules rules.Config
	// followSelector 是本次运行配置生成的当前代理选择器名称。
	followSelector string
	// doc 是当前阶段的文档节点，仅包内使用。
	doc *yaml.Node
	// tunKeys 是本次实际写入的 tun 子键，供权威回填使用。
	tunKeys []string
	// authoritative 保存界面拥有字段的执行前快照。
	authoritative map[string]*yaml.Node
	// discarded 是执行过程中被回填覆盖的字段路径。
	discarded []string
}

// Output 是一次管道执行的结果。
type Output struct {
	// YAML 是最终运行配置。
	YAML []byte
	// Discarded 是被界面字段回填覆盖的字段路径。
	Discarded []string
	// FollowSelector 是本次运行的内部选择器，空表示没有跟随当前代理的规则。
	FollowSelector string
}

// Error 是带阶段与行号的管道错误。
type Error struct {
	// Stage 是失败阶段。
	Stage string
	// Line 是失败行号；0 表示未知。
	Line int
	// Err 是底层原因。
	Err error
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s（第 %d 行）: %v", e.Stage, e.Line, e.Err)
	}
	return fmt.Sprintf("%s: %v", e.Stage, e.Err)
}

// Unwrap 让 errors.Is/As 穿透到原因。
func (e *Error) Unwrap() error { return e.Err }

// Stage 是管道的一个阶段。
type Stage struct {
	// Name 是阶段名，会出现在错误与日志里。
	Name string
	// Run 执行该阶段。
	Run func(context.Context, *Input) error
}

// stages 是固定的执行顺序，与 docs/01 DM-09 对齐。
var stages = []Stage{
	{"parse", stageParse},
	{"defaults", stageDefaults},
	{"tun", stageTun},
	{"dns", stageDNS},
	{"capture-authoritative", stageCaptureAuthoritative},
	{"global-merge", stageGlobalMerge},
	{"global-script", stageGlobalScript},
	{"profile-merge", stageProfileMerge},
	{"profile-script", stageProfileScript},
	{"chains", stageChains},
	{"rules", stageRules},
	{"enforce-authoritative", stageEnforceAuthoritative},
	{"normalize", stageNormalize},
	{"cleanup", stageCleanup},
	{"validate", stageValidate},
}

// ChainCandidates 执行与实际链路校验相同的前置阶段，获取合并和脚本处理后的候选。
func ChainCandidates(ctx context.Context, in Input) ([]chains.ProxyCandidate, []chains.ProxyCandidate, error) {
	if err := prepareChainInputs(ctx, &in); err != nil {
		return nil, nil, err
	}
	proxies, groups := chains.CandidatesFromDoc(in.doc)
	return proxies, groups, nil
}

// ChainProbePlan 编译合并与脚本处理后的草稿，供独立进程拨号。
func ChainProbePlan(ctx context.Context, in Input, oldName string, hops []string) (chains.ProbePlan, error) {
	if err := prepareChainInputs(ctx, &in); err != nil {
		return chains.ProbePlan{}, err
	}
	return chains.BuildProbePlan(in.doc, in.Chains, oldName, hops)
}

// prepareChainInputs 执行链路注入前与运行时共用的阶段。
func prepareChainInputs(ctx context.Context, in *Input) error {
	for _, st := range stages {
		if st.Name == "chains" {
			break
		}
		if err := st.Run(ctx, in); err != nil {
			return &Error{Stage: st.Name, Line: errorLine(err), Err: err}
		}
	}
	return nil
}

// Run 执行完整管道。失败时返回的 Output 只含 Discarded（若已生成）。
func Run(ctx context.Context, in Input) (Output, error) {
	out := Output{}
	for _, st := range stages {
		if err := st.Run(ctx, &in); err != nil {
			return out, &Error{Stage: st.Name, Line: errorLine(err), Err: err}
		}
	}
	data, err := yaml.Marshal(in.doc)
	if err != nil {
		return out, &Error{Stage: "marshal", Err: errs.Wrap(errs.KindInvalidConfig, "序列化运行配置", err)}
	}
	out.YAML = data
	out.Discarded = in.discarded
	out.FollowSelector = in.followSelector
	return out, nil
}

// stageParse 把正文解析成映射节点。
func stageParse(_ context.Context, in *Input) error {
	doc, err := parseDocument(in.Body)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "解析配置", err)
	}
	in.doc = doc
	return nil
}

// parseDocument 解析 YAML 并要求顶层是映射。
func parseDocument(body []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		doc = *doc.Content[0]
	}
	if doc.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("顶层必须是映射")
	}
	return &doc, nil
}

// linePattern 从 yaml.v3 的错误文本里取行号。
var linePattern = regexp.MustCompile(`line (\d+)`)

// errorLine 提取错误文本中的首个行号；没有则为 0。
func errorLine(err error) int {
	if err == nil {
		return 0
	}
	m := linePattern.FindStringSubmatch(err.Error())
	if len(m) != 2 {
		return 0
	}
	n, convErr := strconv.Atoi(m[1])
	if convErr != nil {
		return 0
	}
	return n
}

// mergeInto 把 src 合并进 dst：映射递归、序列替换、标量覆盖。
func mergeInto(dst, src *yaml.Node) {
	if dst == nil || src == nil || dst.Kind != yaml.MappingNode || src.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(src.Content); i += 2 {
		key, val := src.Content[i], src.Content[i+1]
		at := mappingIndex(dst, key.Value)
		if at < 0 {
			dst.Content = append(dst.Content, key, val)
			continue
		}
		if dst.Content[at+1].Kind == yaml.MappingNode && val.Kind == yaml.MappingNode {
			mergeInto(dst.Content[at+1], val)
			continue
		}
		dst.Content[at+1] = val
	}
}

// mappingIndex 返回映射中 key 的键下标；不存在为 -1。
func mappingIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// setValue 设置顶层 key 的标量值。
func setValue(m *yaml.Node, key string, v any) {
	node := &yaml.Node{}
	if err := node.Encode(v); err != nil {
		return
	}
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	at := mappingIndex(m, key)
	if at < 0 {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, node)
		return
	}
	m.Content[at+1] = node
}

// deleteKeys 删除顶层若干键。
func deleteKeys(m *yaml.Node, keys []string) {
	drop := make(map[string]bool, len(keys))
	for _, k := range keys {
		drop[k] = true
	}
	kept := m.Content[:0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		if drop[m.Content[i].Value] {
			continue
		}
		kept = append(kept, m.Content[i], m.Content[i+1])
	}
	m.Content = kept
}

// copyNode 深拷贝一个节点。
func copyNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	data, err := yaml.Marshal(n)
	if err != nil {
		return nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		return doc.Content[0]
	}
	return &doc
}

// nodeText 返回节点的稳定文本，用于比较与丢弃键判断。
func nodeText(n *yaml.Node) string {
	if n == nil {
		return ""
	}
	data, err := yaml.Marshal(n)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
