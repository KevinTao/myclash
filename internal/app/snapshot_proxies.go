package app

import (
	"sort"
	"strings"
	"unicode"

	"github.com/myclash/myclash/internal/config/uistate"
)

// regionUnknownLabel 是地区无法识别时的统一占位文案。
const regionUnknownLabel = "未标注"

// attentionDelayMS 是「需关注」筛选的延时阈值，与延时配色分档一致。
const attentionDelayMS = 300

// maxChainGroups 是链路解析允许经过的策略组层数上限。
const maxChainGroups = 8

// protocolShortLabels 把内核返回的类型映射为卡片上的协议短标签。
// 未知类型保留原文，避免把新协议误报成别的协议。
var protocolShortLabels = map[string]string{
	"hysteria2":   "hy2",
	"trojan":      "trojan",
	"anytls":      "anytls",
	"shadowsocks": "ss",
	"vmess":       "vmess",
	"vless":       "vless",
	"tuic":        "tuic",
}

// protocolShort 返回协议短标签；空类型返回空串。
func protocolShort(kernelType string) string {
	if kernelType == "" {
		return ""
	}
	if label, ok := protocolShortLabels[strings.ToLower(kernelType)]; ok {
		return label
	}
	return kernelType
}

// regionNames 是 ISO 3166-1 alpha-2 到中文地区名的映射。只覆盖常见订阅地区，
// 未收录的旗帜仍保留代码，便于界面显示而不是直接丢弃。
var regionNames = map[string]string{
	"HK": "香港",
	"SG": "新加坡",
	"TW": "台湾",
	"JP": "日本",
	"US": "美国",
	"KR": "韩国",
	"MY": "马来西亚",
	"TH": "泰国",
	"VN": "越南",
	"PH": "菲律宾",
	"KH": "柬埔寨",
	"ID": "印度尼西亚",
	"IN": "印度",
	"AU": "澳大利亚",
	"DE": "德国",
	"IT": "意大利",
	"FR": "法国",
	"CH": "瑞士",
	"UA": "乌克兰",
	"TR": "土耳其",
	"GB": "英国",
	"IS": "冰岛",
	"CA": "加拿大",
	"NO": "挪威",
	"BR": "巴西",
	"MX": "墨西哥",
	"NG": "尼日利亚",
	"AR": "阿根廷",
	"NL": "荷兰",
	"MO": "澳门",
	"RU": "俄罗斯",
	"ES": "西班牙",
	"SE": "瑞典",
	"FI": "芬兰",
	"PL": "波兰",
	"AT": "奥地利",
	"BE": "比利时",
	"DK": "丹麦",
	"IE": "爱尔兰",
	"NZ": "新西兰",
	"ZA": "南非",
	"AE": "阿联酋",
	"IL": "以色列",
	"SA": "沙特阿拉伯",
}

// regionKeyword 是一条地区关键词。匹配时按关键词长度从长到短进行，
// 保证「印度尼西亚」不会先命中「印度」。
type regionKeyword struct {
	keyword string
	code    string
}

// regionKeywords 是名称中没有国旗时的地区关键词表。关键词统一小写，
// 地区类名称里常见的「家宽 / IEPL / BGP / 流媒体」等线路标签不在此列。
var regionKeywords = []regionKeyword{
	{"香港", "HK"}, {"hong kong", "HK"},
	{"新加坡", "SG"}, {"狮城", "SG"}, {"singapore", "SG"},
	{"台湾", "TW"}, {"台灣", "TW"}, {"taiwan", "TW"},
	{"日本", "JP"}, {"japan", "JP"},
	{"美国", "US"}, {"美國", "US"}, {"united states", "US"}, {"usa", "US"},
	{"韩国", "KR"}, {"韓國", "KR"}, {"korea", "KR"},
	{"马来西亚", "MY"}, {"馬來西亞", "MY"}, {"malaysia", "MY"},
	{"泰国", "TH"}, {"泰國", "TH"}, {"thailand", "TH"},
	{"越南", "VN"}, {"vietnam", "VN"},
	{"菲律宾", "PH"}, {"菲律賓", "PH"}, {"philippines", "PH"},
	{"柬埔寨", "KH"}, {"cambodia", "KH"},
	{"印度尼西亚", "ID"}, {"印尼", "ID"}, {"indonesia", "ID"},
	{"印度", "IN"}, {"india", "IN"},
	{"澳大利亚", "AU"}, {"澳洲", "AU"}, {"australia", "AU"},
	{"德国", "DE"}, {"德國", "DE"}, {"germany", "DE"},
	{"意大利", "IT"}, {"義大利", "IT"}, {"italy", "IT"},
	{"法国", "FR"}, {"法國", "FR"}, {"france", "FR"},
	{"瑞士", "CH"}, {"switzerland", "CH"},
	{"乌克兰", "UA"}, {"烏克蘭", "UA"}, {"ukraine", "UA"},
	{"土耳其", "TR"}, {"turkey", "TR"},
	{"英国", "GB"}, {"英國", "GB"}, {"united kingdom", "GB"}, {"britain", "GB"},
	{"冰岛", "IS"}, {"冰島", "IS"}, {"iceland", "IS"},
	{"加拿大", "CA"}, {"canada", "CA"},
	{"挪威", "NO"}, {"norway", "NO"},
	{"巴西", "BR"}, {"brazil", "BR"},
	{"墨西哥", "MX"}, {"mexico", "MX"},
	{"尼日利亚", "NG"}, {"奈及利亞", "NG"}, {"nigeria", "NG"},
	{"阿根廷", "AR"}, {"argentina", "AR"},
	{"荷兰", "NL"}, {"荷蘭", "NL"}, {"netherlands", "NL"},
	{"澳门", "MO"}, {"澳門", "MO"}, {"macau", "MO"},
	{"俄罗斯", "RU"}, {"俄羅斯", "RU"}, {"russia", "RU"},
	{"西班牙", "ES"}, {"spain", "ES"},
	{"瑞典", "SE"}, {"sweden", "SE"},
	{"芬兰", "FI"}, {"芬蘭", "FI"}, {"finland", "FI"},
	{"波兰", "PL"}, {"波蘭", "PL"}, {"poland", "PL"},
	{"奥地利", "AT"}, {"奧地利", "AT"}, {"austria", "AT"},
	{"比利时", "BE"}, {"比利時", "BE"}, {"belgium", "BE"},
	{"丹麦", "DK"}, {"丹麥", "DK"}, {"denmark", "DK"},
	{"爱尔兰", "IE"}, {"愛爾蘭", "IE"}, {"ireland", "IE"},
	{"新西兰", "NZ"}, {"新西蘭", "NZ"}, {"new zealand", "NZ"},
	{"南非", "ZA"}, {"south africa", "ZA"},
	{"阿联酋", "AE"}, {"阿聯酋", "AE"}, {"emirates", "AE"},
	{"以色列", "IL"}, {"israel", "IL"},
	{"沙特阿拉伯", "SA"}, {"saudi", "SA"},
}

// sortRegionKeywords 让长关键词优先匹配；同一名称里「印度尼西亚」必须先于
// 「印度」被检查。
func init() {
	sort.SliceStable(regionKeywords, func(i, j int) bool {
		return len(regionKeywords[i].keyword) > len(regionKeywords[j].keyword)
	})
}

// parseRegion 从节点名解析地区：优先读开头的两个 Regional Indicator，
// 其次匹配关键词表，都失败时归入「未标注」。
func parseRegion(name string) RegionRef {
	if code, flag, ok := flagRegion(name); ok {
		label := regionNames[code]
		if label == "" {
			label = code
		}
		return RegionRef{Code: code, Label: label, Flag: flag}
	}
	lower := strings.ToLower(name)
	for _, kw := range regionKeywords {
		if strings.Contains(lower, kw.keyword) {
			return RegionRef{
				Code:  kw.code,
				Label: regionNames[kw.code],
				Flag:  flagForCode(kw.code),
			}
		}
	}
	return RegionRef{Label: regionUnknownLabel}
}

// flagRegion 读取名称开头的两个 Regional Indicator，转换成 ISO 代码与旗帜。
func flagRegion(name string) (code, flag string, ok bool) {
	runes := []rune(name)
	if len(runes) < 2 || !isRegionalIndicator(runes[0]) || !isRegionalIndicator(runes[1]) {
		return "", "", false
	}
	first := 'A' + (runes[0] - 0x1F1E6)
	second := 'A' + (runes[1] - 0x1F1E6)
	return string([]rune{first, second}), string(runes[:2]), true
}

// isRegionalIndicator 报告 r 是否是区域指示符（国旗 emoji 的组成字符）。
func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

// flagForCode 由两位国家代码生成旗帜 emoji；代码长度不为 2 时返回空串。
func flagForCode(code string) string {
	runes := []rune(strings.ToUpper(code))
	if len(runes) != 2 {
		return ""
	}
	for _, r := range runes {
		if r < 'A' || r > 'Z' {
			return ""
		}
	}
	return string([]rune{
		0x1F1E6 + (runes[0] - 'A'),
		0x1F1E6 + (runes[1] - 'A'),
	})
}

// regionFacets 统计一组节点的地区分布，按 Count 降序、Label 自然序排列。
func regionFacets(nodes []NodeView) []RegionFacet {
	index := make(map[string]int, len(nodes))
	facets := make([]RegionFacet, 0, 8)
	for _, n := range nodes {
		key := n.Region.Code
		if key == "" {
			key = "\x00" + n.Region.Label
		}
		if at, ok := index[key]; ok {
			facets[at].Count++
			continue
		}
		index[key] = len(facets)
		facets = append(facets, RegionFacet{
			Code: n.Region.Code, Label: n.Region.Label, Flag: n.Region.Flag, Count: 1,
		})
	}
	sort.SliceStable(facets, func(i, j int) bool {
		if facets[i].Count != facets[j].Count {
			return facets[i].Count > facets[j].Count
		}
		return naturalLess(facets[i].Label, facets[j].Label)
	})
	return facets
}

// sortNodes 返回按 mode 排序后的成员副本，不修改入参。
func sortNodes(nodes []NodeView, mode string) []NodeView {
	out := append([]NodeView(nil), nodes...)
	switch mode {
	case uistate.ProxySortDelay:
		sort.SliceStable(out, func(i, j int) bool {
			ri, rj := delayRank(out[i]), delayRank(out[j])
			if ri != rj {
				return ri < rj
			}
			if ri == 0 && out[i].Delay != out[j].Delay {
				return out[i].Delay < out[j].Delay
			}
			return naturalLess(out[i].Name, out[j].Name)
		})
	case uistate.ProxySortName:
		sort.SliceStable(out, func(i, j int) bool {
			return naturalLess(out[i].Name, out[j].Name)
		})
	case uistate.ProxySortRegion:
		counts := regionCounts(out)
		sort.SliceStable(out, func(i, j int) bool {
			ci, cj := counts[out[i].Region.Label], counts[out[j].Region.Label]
			if ci != cj {
				return ci > cj
			}
			return naturalLess(out[i].Name, out[j].Name)
		})
	}
	return out
}

// delayRank 把节点分入延时排序的三档：已测可用、未测、不可用。
func delayRank(n NodeView) int {
	switch {
	case !n.Available:
		return 2
	case n.Delay == 0:
		return 1
	default:
		return 0
	}
}

// regionCounts 统计每个地区标签的节点数，供按地区排序使用。
func regionCounts(nodes []NodeView) map[string]int {
	counts := make(map[string]int, 8)
	for _, n := range nodes {
		counts[n.Region.Label]++
	}
	return counts
}

// naturalLess 按自然序比较两个名称：数字段按数值比较，其余按小写字符比较。
func naturalLess(a, b string) bool {
	ar, br := []rune(a), []rune(b)
	i, j := 0, 0
	for i < len(ar) && j < len(br) {
		if unicode.IsDigit(ar[i]) && unicode.IsDigit(br[j]) {
			ai, aj := i, j
			for i < len(ar) && unicode.IsDigit(ar[i]) {
				i++
			}
			for j < len(br) && unicode.IsDigit(br[j]) {
				j++
			}
			an := strings.TrimLeft(string(ar[ai:i]), "0")
			bn := strings.TrimLeft(string(br[aj:j]), "0")
			if len(an) != len(bn) {
				return len(an) < len(bn)
			}
			if an != bn {
				return an < bn
			}
			continue
		}
		al, bl := unicode.ToLower(ar[i]), unicode.ToLower(br[j])
		if al != bl {
			return al < bl
		}
		i++
		j++
	}
	return len(ar)-i < len(br)-j
}

// matchStatus 报告节点是否满足状态筛选条件。
func matchStatus(n NodeView, filter string) bool {
	switch filter {
	case uistate.ProxyFilterAvailable:
		return n.Available && n.Delay > 0
	case uistate.ProxyFilterUntested:
		return n.Available && n.Delay == 0
	case uistate.ProxyFilterAttention:
		return !n.Available || n.Delay > attentionDelayMS
	case uistate.ProxyFilterFavorite:
		return n.Favorite
	default:
		return true
	}
}

// matchRegion 报告节点是否属于指定地区；空筛选或「未标注」也可匹配。
func matchRegion(n NodeView, region string) bool {
	if region == "" {
		return true
	}
	return n.Region.Label == region || (n.Region.Code != "" && n.Region.Code == region)
}

// matchNodeQuery 报告节点是否命中搜索词：名称、协议、地区名与地区代码。
func matchNodeQuery(n NodeView, needle string) bool {
	return strings.Contains(strings.ToLower(n.Name), needle) ||
		strings.Contains(strings.ToLower(n.Protocol), needle) ||
		strings.Contains(strings.ToLower(n.Region.Label), needle) ||
		strings.Contains(strings.ToLower(n.Region.Code), needle)
}

// filterNodes 按状态、地区与搜索词过滤成员。applyRegion 为 false 时忽略
// 地区筛选（用于「全部」作用域下非活动组，地区条只作用于当前组）。
func filterNodes(nodes []NodeView, prefs ProxiesPrefs, groupMatched, applyRegion bool) []NodeView {
	needle := strings.ToLower(strings.TrimSpace(prefs.Query))
	out := make([]NodeView, 0, len(nodes))
	for _, n := range nodes {
		if !matchStatus(n, prefs.Filter) {
			continue
		}
		if applyRegion && !matchRegion(n, prefs.Region) {
			continue
		}
		if needle != "" && !groupMatched && !matchNodeQuery(n, needle) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// buildChain 从活动组沿 Now 下钻，解析到具体节点。循环时终止并标记；
// 超过 maxChainGroups 层时截断并标记，绝不递归溢出。
func buildChain(groups []GroupView, start string) ChainView {
	byName := make(map[string]*GroupView, len(groups))
	for i := range groups {
		byName[groups[i].Name] = &groups[i]
	}
	current, ok := byName[start]
	if !ok {
		return ChainView{}
	}

	var chain ChainView
	visited := make(map[string]bool, maxChainGroups)
	for current != nil {
		if visited[current.Name] {
			chain.Loop = true
			break
		}
		if chain.Depth >= maxChainGroups {
			chain.Truncated = true
			break
		}
		visited[current.Name] = true
		chain.Depth++
		chain.Steps = append(chain.Steps, ChainStep{
			Name: current.Name, Kind: ChainStepGroup, Available: true,
		})

		member, found := chainMember(current, current.Now)
		if !found {
			break
		}
		if member.GroupType == "" {
			chain.Steps = append(chain.Steps, ChainStep{
				Name: member.Name, Kind: ChainStepNode,
				Delay: member.Delay, Available: member.Available,
			})
			chain.Terminal = member
			break
		}
		next, ok := byName[member.Name]
		if !ok {
			break
		}
		current = next
	}
	return chain
}

// chainMember 在组内按名称查找成员。
func chainMember(g *GroupView, name string) (NodeView, bool) {
	if name == "" {
		return NodeView{}, false
	}
	for _, n := range g.Nodes {
		if n.Name == name {
			return n, true
		}
	}
	return NodeView{}, false
}
