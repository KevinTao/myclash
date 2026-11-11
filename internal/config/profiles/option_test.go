package profiles_test

import (
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/profiles"
)

func TestOption_Defaults(t *testing.T) {
	t.Parallel()

	var o profiles.Option
	o.Normalize()
	if o.UpdateInterval != profiles.DefaultInterval {
		t.Fatalf("UpdateInterval = %d, want %d", o.UpdateInterval, profiles.DefaultInterval)
	}
	if o.Timeout != profiles.DefaultTimeout {
		t.Fatalf("Timeout = %d, want %d", o.Timeout, profiles.DefaultTimeout)
	}
	if !o.AutoUpdateEnabled() || !o.MergeEnabled() || !o.ScriptEnabled() {
		t.Fatal("未设置的布尔项应按默认开启解释")
	}
}

func TestOption_Normalize_Clamps(t *testing.T) {
	t.Parallel()

	o := profiles.Option{UpdateInterval: 10, Timeout: 1}
	o.Normalize()
	if o.UpdateInterval != profiles.MinUpdateInterval {
		t.Fatalf("UpdateInterval = %d, want %d", o.UpdateInterval, profiles.MinUpdateInterval)
	}
	if o.Timeout != profiles.MinTimeout {
		t.Fatalf("Timeout = %d, want %d", o.Timeout, profiles.MinTimeout)
	}

	o = profiles.Option{UpdateInterval: 999999, Timeout: 999}
	o.Normalize()
	if o.UpdateInterval != profiles.MaxUpdateInterval {
		t.Fatalf("UpdateInterval = %d, want %d", o.UpdateInterval, profiles.MaxUpdateInterval)
	}
	if o.Timeout != profiles.MaxTimeout {
		t.Fatalf("Timeout = %d, want %d", o.Timeout, profiles.MaxTimeout)
	}
}

func TestOption_Validate_RejectsOutOfRange(t *testing.T) {
	t.Parallel()

	cases := []profiles.Option{
		{UpdateInterval: profiles.MinUpdateInterval - 1, Timeout: 30},
		{UpdateInterval: profiles.MaxUpdateInterval + 1, Timeout: 30},
		{UpdateInterval: 1440, Timeout: profiles.MinTimeout - 1},
		{UpdateInterval: 1440, Timeout: profiles.MaxTimeout + 1},
		{UpdateInterval: 1440, Timeout: 30, UserAgent: strings.Repeat("a", profiles.MaxUserAgent+1)},
	}
	for _, o := range cases {
		if err := o.Validate(); err == nil {
			t.Fatalf("Option %+v 应被拒绝", o)
		}
	}
}

func TestOption_ExplicitFalse_Disables(t *testing.T) {
	t.Parallel()

	o := profiles.Option{
		AllowAutoUpdate: profiles.Bool(false),
		EnableMerge:     profiles.Bool(false),
		EnableScript:    profiles.Bool(false),
	}
	if o.AutoUpdateEnabled() || o.MergeEnabled() || o.ScriptEnabled() {
		t.Fatal("显式 false 应关闭对应能力")
	}
}

func TestValidateURL(t *testing.T) {
	t.Parallel()

	valid := []string{"https://example.com/sub", "http://127.0.0.1:8080/a.yaml"}
	for _, s := range valid {
		if err := profiles.ValidateURL(s); err != nil {
			t.Fatalf("%q 应合法: %v", s, err)
		}
	}
	invalid := []string{"", "ftp://example.com/a", "https://", "example.com/a"}
	for _, s := range invalid {
		if err := profiles.ValidateURL(s); err == nil {
			t.Fatalf("%q 应被拒绝", s)
		}
	}
}
