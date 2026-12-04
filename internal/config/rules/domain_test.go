package rules

import "testing"

func TestDomainConditionMatchesAndRoundTrips(t *testing.T) {
	for _, tc := range []struct {
		name      string
		condition DomainCondition
		hit, miss []string
	}{
		{"exact", DomainCondition{Mode: DomainExact, Value: "Example.COM."},
			[]string{"https://example.com/path/api", "EXAMPLE.COM"}, []string{"api.example.com", "other.example"}},
		{"prefix", DomainCondition{Mode: DomainPrefix, Value: "api"},
			[]string{"api.example.net", "api-v2.example.com"}, []string{"myapi.example.com", "www.api.example.com"}},
		{"scoped prefix", DomainCondition{Mode: DomainPrefix, Value: "api", Parent: "example.com"},
			[]string{"api.example.com", "api-v2.eu.example.com"}, []string{"api.example.net", "api.fakeexample.com", "api.example.com.other.net"}},
		{"descendants", DomainCondition{Mode: DomainSubdomains, Value: "example.com"},
			[]string{"www.example.com", "news.www.example.com"}, []string{"example.com", "notexample.com"}},
		{"direct children", DomainCondition{Mode: DomainSubdomains, Value: "example.com", DirectChildren: true},
			[]string{"api.example.com"}, []string{"example.com", "v2.api.example.com", "api.exampleXcom"}},
		{"suffix", DomainCondition{Mode: DomainSuffix, Value: "example.com"},
			[]string{"example.com", "v2.api.example.com"}, []string{"notexample.com", "example.com.other.net"}},
		{"keyword", DomainCondition{Mode: DomainKeyword, Value: "API"},
			[]string{"myapi.example.net", "https://api.example.net:443/path"}, []string{"https://example.com/api?q=api", "example.com"}},
		{"international", DomainCondition{Mode: DomainExact, Value: "例子.测试"},
			[]string{"https://例子.测试/", "xn--fsqu00a.xn--0zwm56d"}, []string{"api.例子.测试"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := tc.condition.Rule("DIRECT")
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := ParseRule(FormatRule(r))
			if err != nil || parsed != r {
				t.Fatalf("保存再读取更改了规则：%+v → %+v，%v", r, parsed, err)
			}
			visual, ok := DomainConditionFromRule(parsed)
			if !ok {
				t.Fatalf("不能回填可视化条件：%+v", parsed)
			}
			regenerated, err := visual.Rule("DIRECT")
			if err != nil || regenerated != r {
				t.Fatalf("回填再生成更改了规则：%+v → %+v，%v", r, regenerated, err)
			}
			match, err := CompileDomainMatcher(parsed)
			if err != nil {
				t.Fatal(err)
			}
			for _, cases := range []struct {
				inputs []string
				want   bool
			}{{tc.hit, true}, {tc.miss, false}} {
				for _, input := range cases.inputs {
					host, err := DomainTestHost(input)
					if err != nil {
						t.Fatalf("解析 %q: %v", input, err)
					}
					hit, err := match(host)
					if err != nil || hit != cases.want {
						t.Errorf("match(%q) = %v, %v; want %v", input, hit, err, cases.want)
					}
				}
			}
		})
	}
}

func TestRawDomainExpressionKeepsSyntaxWhenEditingPolicy(t *testing.T) {
	const expression = `^(?-i:api)[0-9]{1,3}\.example\.com$`
	raw := "DOMAIN-REGEX," + expression + ",DIRECT"
	r, err := ParseRule(raw)
	if err != nil || r.Payload != expression || r.Proxy != "DIRECT" {
		t.Fatalf("原正则未完整解析：%+v，%v", r, err)
	}
	if _, ok := DomainConditionFromRule(r); ok {
		t.Fatal("手写正则不应回填为预设匹配方式")
	}
	r.Proxy = "REJECT"
	if got := FormatRule(r); got != "DOMAIN-REGEX,"+expression+",REJECT" {
		t.Fatalf("修改策略后改变了表达式：%q", got)
	}
	if SameRule(`DOMAIN-REGEX,^\d,DIRECT`, `DOMAIN-REGEX,^\D,DIRECT`) {
		t.Fatal("相反的正则字符类别被判成同一条规则")
	}
}
