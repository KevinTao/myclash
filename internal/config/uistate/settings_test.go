package uistate_test

import (
	"os"
	"testing"

	"github.com/myclash/myclash/internal/config/uistate"
)

func TestSettingsState_RoundTripAndPreservesUnknown(t *testing.T) {
	t.Parallel()

	path := uistate.Path(t.TempDir())
	raw := `{"settings":{"lastPage":"/rules","group":"clash","futureField":42}}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("预置文件: %v", err)
	}
	st, err := uistate.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Settings.LastPage != "/rules" || st.Settings.Group != "clash" {
		t.Fatalf("读取异常：%+v", st.Settings)
	}
	st.Settings.LastPage = "/logs"
	if err := uistate.Save(path, st); err != nil {
		t.Fatalf("Save: %v", err)
	}
	back, err := uistate.Load(path)
	if err != nil {
		t.Fatalf("再次 Load: %v", err)
	}
	if back.Settings.LastPage != "/logs" || back.Settings.Group != "clash" {
		t.Fatalf("保存后读取异常：%+v", back.Settings)
	}
	if string(back.Settings.Unknown["futureField"]) != "42" {
		t.Fatalf("settings 段未知字段丢失：%v", back.Settings.Unknown)
	}
}
