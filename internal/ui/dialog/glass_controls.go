package dialog

import (
	mygoui "github.com/egoist/mygo/ui"
	ggcheckbox "github.com/kevintao/goglass/components/checkbox"
	ggdropdown "github.com/kevintao/goglass/components/dropdown"
	gginput "github.com/kevintao/goglass/components/input"
	ggtabs "github.com/kevintao/goglass/components/tabs"
	ggtextarea "github.com/kevintao/goglass/components/textarea"
	ggtoggle "github.com/kevintao/goglass/components/toggle"
)

// glassInput 构造弹窗内使用的铺满宽度单行输入框。
func glassInput(c *mygoui.Context, value *string, label, placeholder string) gginput.Input {
	opts := []gginput.Option{gginput.SM}
	if label != "" {
		opts = append(opts, gginput.Name(label))
	}
	if placeholder != "" {
		opts = append(opts, gginput.Placeholder(placeholder))
	}
	in := gginput.New(c, value, opts...)
	in.FillWidth()
	return in
}

// glassTextArea 构造弹窗内使用的多行文本输入框。
func glassTextArea(c *mygoui.Context, value *string, label string, height float32) ggtextarea.TextArea {
	opts := []ggtextarea.Option{}
	if label != "" {
		opts = append(opts, ggtextarea.Name(label))
	}
	ta := ggtextarea.New(c, value, opts...)
	ta.FillWidth()
	if height > 0 {
		ta.Height(height)
	}
	return ta
}

// glassCheckbox 构造弹窗内使用的复选框。
func glassCheckbox(c *mygoui.Context, checked *bool, label string) ggcheckbox.Checkbox {
	return ggcheckbox.New(c, checked, ggcheckbox.Label(label))
}

// glassToggle 构造弹窗内使用的布尔开关。
func glassToggle(c *mygoui.Context, on *bool, label string) ggtoggle.Switch {
	return ggtoggle.New(c, on, ggtoggle.SM, ggtoggle.Label(label))
}

// glassSelect 构造弹窗内使用的下拉选择框并同步选中值。
func glassSelect(c *mygoui.Context, selected *string, options []string, label string) ggdropdown.Dropdown {
	idx := 0
	if selected != nil {
		for i, opt := range options {
			if opt == *selected {
				idx = i
				break
			}
		}
	}
	opts := []ggdropdown.Option{ggdropdown.SM}
	if label != "" {
		opts = append(opts, ggdropdown.Name(label))
	}
	dd := ggdropdown.New(c, &idx, ggdropdown.Labels(options...), opts...)
	dd.FillWidth()
	if selected != nil && idx >= 0 && idx < len(options) {
		*selected = options[idx]
	}
	return dd
}

// glassTabs 构造弹窗内使用的小尺寸标签栏。
func glassTabs(c *mygoui.Context, selected *int, labels ...string) ggtabs.Tabs {
	return ggtabs.New(c, selected, ggtabs.Labels(labels...), ggtabs.SM)
}
