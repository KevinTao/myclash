package theme

import "testing"

func TestParseHex_ValidAndInvalid(t *testing.T) {
	t.Parallel()

	if _, ok := ParseHex("#0EA5E9"); !ok {
		t.Fatal("合法十六进制颜色解析失败")
	}
	for _, bad := range []string{"", "0EA5E9", "#fff", "#GGGGGG", "blue"} {
		if _, ok := ParseHex(bad); ok {
			t.Fatalf("非法颜色 %q 不应通过", bad)
		}
	}
}

func TestApplyCustom_OverridesAndReset(t *testing.T) {
	t.Parallel()

	base := DarkPalette()
	if same := ApplyCustom(base, CustomTokens{}); same != base {
		t.Fatal("清除自定义颜色后应使用基础色板")
	}

	custom := ApplyCustom(DarkPalette(), CustomTokens{
		PrimaryColor: "#2563EB",
		ErrorColor:   "#E11D48",
		SuccessColor: "#16A34A",
	})
	wantCustom, _ := ParseHex("#2563EB")
	wantErr, _ := ParseHex("#E11D48")
	wantOK, _ := ParseHex("#16A34A")
	if custom.Accent != wantCustom || custom.Red != wantErr || custom.Green != wantOK {
		t.Fatal("自定义主色或语义色未生效")
	}
}
