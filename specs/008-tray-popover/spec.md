# Feature Specification: 托盘快捷代理面板（Tray Popover）

**Feature Branch**: `008-tray-popover`  
**Created**: 2026-11-29  
**Status**: Draft  
**Input**: User description: "我需要左键托盘中图标时，从托盘图标下显示一个当前代理状态以及能快速开关代理，和切换节点的窗口。整体风格要与当前项目主窗口相同。但是不需要背景里的转动星球了。保持深色主题就行。不需要支持浅色主题"

## Clarifications

### Session 2026-11-29

- Q: 托盘左键弹出快捷面板应当如何与「设置」中现有的「托盘点击行为」选项协同? → A: 无历史老用户包袱；将「设置 → 托盘点击行为」纳入本需求范围，新增「快捷面板」选项并设为默认行为，用户可在设置中切换（快捷面板 / 打开主窗口 / 托盘菜单 / 无动作）并即时生效。
- Q: 用户在托盘面板中点击切换一个节点后，面板应该保持打开还是自动收起? → A: 保持面板打开，立即高亮新选中节点（仅在用户点击外部、再次点击托盘图标、按 Esc 或点击「打开主窗口」时收起）。
- Q: 当分流模式切换为「全局（Global）」或「直连（Direct）」时，托盘面板中的策略组与节点列表应如何展示? → A: 规则模式正常展示策略组；全局模式下若存在 `GLOBAL` 策略组则自动定位至该组，不存在则保持当前已选策略组不变；直连模式保留区域并明确提示当前所有流量直连、不经过代理节点。

## User Scenarios & Testing *(mandatory)*

### User Story 1 - 左键托盘图标弹出与收起代理状态面板 (Priority: P1)

用户在日常使用电脑时无需打开完整主窗口，只需左键点击系统托盘中的应用图标，即可在托盘图标下方立即弹出一个紧凑的深空主题悬浮面板。面板以与主窗口一致的深空视觉风格（圆角卡片、层级对比、清晰的状态徽章与排版）呈现当前代理的整体运行状态——包括代理内核是否正常运行、当前代理模式、当前生效的出口节点与延迟概览、实时上传/下载速率、活跃连接数与近期迷你流量折线图，以及快速进入主窗口的入口。用户再次点击托盘图标、点击面板外部任意区域或按下 Esc 键时，面板立即收起，不打断当前工作流。

**Why this priority**: 这是整个功能的入口与骨架。没有可靠、即时、贴合托盘图标定位且符合深空视觉风格的弹出与收起交互，后续的开关代理与切换节点均无法触达；同时将运行状态与实时速率/迷你折线图放在首屏概览区，让用户一眼即可确认网络是否正在走代理以及当前吞吐情况。

**Independent Test**: 可在不触发任何代理开关或节点切换的情况下独立验证：左键点击托盘图标，确认面板出现在托盘图标正下方且完全处于屏幕可视范围内、呈纯深空主题且无旋转星球背景动画、准确反映当前代理状态与实时速率/迷你流量折线图（数据未就绪时显示友好占位态）；随后分别通过再次点击托盘图标、点击外部区域与按 Esc 键验证面板均能正常隐藏。

**Acceptance Scenarios**:

1. **Given** 应用正在后台运行且托盘面板处于隐藏状态，**When** 用户左键点击系统托盘图标，**Then** 面板立即在托盘图标下方弹出并获得焦点，完整显示当前代理运行状态（运行中/启动中/未运行/异常）、当前分流模式、当前出口节点摘要，以及实时上传/下载速率、活跃连接数和近期迷你流量折线图。
2. **Given** 托盘面板处于打开状态且代理正在产生网络流量，**When** 流量持续变化，**Then** 实时上传/下载速率、活跃连接数与迷你流量折线图持续平滑刷新，数值变化不引起布局抖动或元素错位。
3. **Given** 托盘面板当前处于显示状态，**When** 用户再次左键点击托盘图标、点击面板外的任意桌面区域或按下键盘 Esc 键，**Then** 面板立即收起隐藏，应用继续在后台正常运行。
4. **Given** 主窗口当前设置为浅色主题或跟随系统浅色外观，**When** 用户左键打开托盘面板，**Then** 托盘面板始终以深空主题渲染，保持与主窗口深空风格一致的色彩层级与圆角卡片设计，且背景不包含旋转星球动态效果。
5. **Given** 托盘图标靠近屏幕右边缘、左边缘或位于屏幕底部任务栏，**When** 用户左键点击托盘图标，**Then** 面板自动调整对齐方向与边界夹紧（如底部任务栏时向上弹出），确保面板内容不被屏幕边缘裁切。

---

### User Story 2 - 快速开关代理与切换分流模式 (Priority: P1)

用户打开托盘面板后，可以在面板顶部或核心控制区直接查看并一键切换代理开关（系统代理开关与 TUN 虚拟网卡模式开关）以及分流模式（规则、全局、直连）。操作后界面即时反馈切换状态，并与主窗口及系统托盘状态保持实时同步；若某项开关因权限不足、内核未就绪或配置异常而失败，面板在当前位置给出清晰的错误提示并回退到真实生效状态，不破坏现有网络连接。

**Why this priority**: 「查看状态 + 快速开关代理」是用户从托盘操作最高频的诉求，与 US1 共同构成最小可用产品（MVP），让绝大多数日常启停场景完全不必打开主窗口。

**Independent Test**: 独立验证托盘面板内的系统代理开关、TUN 开关与分流模式切换：在面板中切换各项开关后，验证实际代理生效状态与主窗口展示一致；模拟内核未运行或 TUN 不可用场景，验证面板展示可读失败原因且开关状态不产生虚假激活。

**Acceptance Scenarios**:

1. **Given** 托盘面板已打开且代理内核正常运行、系统代理处于关闭状态，**When** 用户点击「系统代理」开关，**Then** 系统代理被开启，开关与状态指示立即更新为已开启状态，且主窗口同步反映该变化。
2. **Given** 托盘面板已打开且分流模式为「规则」，**When** 用户选择「全局」或「直连」模式，**Then** 代理分流模式立即切换为所选模式，高亮状态更新，且主窗口与右键托盘菜单同步更新。
3. **Given** 用户在托盘面板中点击开启 TUN 模式，但当前环境尚未具备所需系统权限或服务未就绪，**When** 开关尝试生效失败，**Then** 面板在本地展示简洁可读的原因说明，开关恢复为未开启状态，不影响已开启的系统代理或现有连接。
4. **Given** 代理内核当前处于未运行或异常状态，**When** 用户打开托盘面板，**Then** 面板清晰标示异常状态与简要原因，禁用不可用的代理切换操作，并提供打开主窗口进行排查或重试的入口。

---

### User Story 3 - 在托盘面板内快速切换策略组与节点 (Priority: P2)

用户打开托盘面板后，可以直接浏览当前配置中的策略组及其节点列表。用户能够切换查看不同的策略组，看到每个节点的名称、地区标识、当前选中标记及最近一次延迟数据；点击可手动选择的策略组内的任意节点后，出口立即切换到该节点并高亮显示当前选中态，无需进入主窗口的代理页。

**Why this priority**: 快速切换节点是用户明确提出的核心场景之一，紧随状态查看与代理开关之后。在 US1 与 US2 交付后独立补充节点切换，可使托盘面板覆盖绝大多数日常高频操作。

**Independent Test**: 在包含多个策略组与多节点的配置下，独立验证在托盘面板中切换策略组、滚动浏览节点列表并点击切换节点：确认选中态实时更新、代理出口实际切换且主窗口代理页同步显示新选中的节点；在仅有只读/自动选择策略组或无节点的空配置下验证展示清晰且不报错。

**Acceptance Scenarios**:

1. **Given** 托盘面板已打开且当前配置包含多个策略组与节点，**When** 用户选择某个可手动切换的策略组并点击列表中的目标节点，**Then** 面板显示切换进度，内核确认后更新选中标记和主窗口状态。请求失败时保留原选中节点并显示重试提示，面板保持打开。
2. **Given** 当前配置包含大量节点（如超过 30 个），**When** 用户在托盘面板中浏览节点列表，**Then** 节点区域支持流畅的内部纵向滚动，面板整体高度保持紧凑不超出屏幕，头部状态与代理开关区保持固定可见。
3. **Given** 用户查看一个自动测速或故障转移类型的策略组，**When** 在托盘面板中选中该策略组，**Then** 面板清晰展示该组当前自动选定的出口节点，并标明该组不支持手动指定节点（或阻止无效点击），避免用户误解。
4. **Given** 当前尚未导入任何订阅配置或配置中无可用节点，**When** 用户打开托盘面板，**Then** 节点区域展示友好的空状态提示，并引导用户通过「打开主窗口」导入或启用配置。
5. **Given** 托盘面板已打开且用户将分流模式切换为「全局」或「直连」，**When** 切换生效，**Then** 全局模式下若存在 `GLOBAL` 策略组则自动定位到该组（不存在时保持原选中组不变）；直连模式下节点区域明确提示当前为直连模式、所有流量不经过代理节点。
6. **Given** 主窗口已筛选节点或面板选中了空策略组，**When** 用户在快捷面板里浏览其他策略组或搜索节点，**Then** 策略组选择器始终可用，节点候选仅应用快捷面板内的搜索条件，搜索无结果时显示提示。
7. **Given** 内核已就绪且快捷面板显示策略组，**When** 用户点击「测速本组」或某个节点右侧的延时按钮，**Then** 面板显示测速进度和结果，保持当前出口与面板打开状态。整组测速覆盖当前组的完整成员。

---

### User Story 4 - 面板与主窗口、右键菜单及托盘偏好的协同 (Priority: P3)

用户在使用托盘快捷面板的同时，仍可无缝使用既有的托盘交互能力：面板内提供「打开主窗口」快捷按钮，点击后收起面板并前置显示主窗口；右键点击托盘图标继续保留原有快捷菜单（含退出应用等操作）；面板内展示的所有代理状态、开关与节点数据在面板打开期间也能随外部变化（例如在主窗口或右键菜单中修改了模式或节点）自动刷新，保持一致。

**Why this priority**: 确保新功能自然融入现有桌面体验，不割裂主窗口与托盘右键菜单，同时保持多入口状态一致性。

**Independent Test**: 同时打开主窗口与托盘面板（或交替操作托盘面板与右键菜单），验证从面板点击「打开主窗口」可正确唤起并收起面板，且一端修改代理模式/开关/节点时另一端即时反映。

**Acceptance Scenarios**:

1. **Given** 托盘面板处于打开状态且主窗口处于隐藏或最小化状态，**When** 用户点击面板中的「打开主窗口」按钮，**Then** 托盘面板自动收起，主窗口立即恢复并置顶获取焦点。
2. **Given** 托盘面板已配置为左键点击托盘图标的默认行为，**When** 用户右键点击托盘图标，**Then** 仍弹出原有的系统右键菜单，支持重启内核、打开主窗口与退出应用等操作。
3. **Given** 托盘面板处于打开状态，**When** 代理状态或节点信息因后台测速、订阅切换或外部操作发生变化，**Then** 托盘面板无需重新开关即可自动刷新展示最新状态。
4. **Given** 用户位于主窗口「设置 → 托盘点击行为」，**When** 用户查看默认选项或将其切换为「快捷面板」「打开主窗口」「托盘菜单」或「无动作」，**Then** 默认选中「快捷面板」，修改后无需重启应用即可即时生效，左键点击托盘图标立即按新配置执行对应动作。

---

### Edge Cases

- **多显示器与缩放比例差异**：托盘图标位于副屏或高分屏（如 150%/200% 缩放）时，面板必须出现在托盘图标所在的同一显示器上，尺寸与文字清晰且不被裁切。
- **屏幕边缘与不同任务栏位置**：托盘位于屏幕顶部（如 macOS 菜单栏）时向下弹出；位于屏幕底部、左侧或右侧任务栏时自动调整至屏幕内侧弹出，避免被任务栏遮挡或溢出屏幕边界。
- **重复快速点击托盘图标**：用户连续快速左键点击托盘图标时，面板应稳定在显示与隐藏之间切换，不出现重影窗口、闪烁卡死或无法关闭的情况。
- **长节点名称与长策略组名称**：节点名或策略组名过长时应单行截断省略显示，不撑破面板宽度、不遮挡延迟数值或选中标记。
- **无活动配置或配置失效**：尚未导入配置或配置解析失败时，面板仍可正常打开并展示当前运行状态与错误提示，提供打开主窗口入口，不崩溃或白屏。
- **内核启动中或切换中**：内核正在启动或代理开关正在应用过程中，界面展示明确的过渡/处理状态，防止重复触发造成状态错乱。
- **流量数据尚未就绪或全零静默**：内核刚启动、尚未采集到流量样本或持续无流量时，速率区显示占位符号（如 `—` 或 `0 B/s`），迷你折线图区域保持固定高度并显示等待/空闲提示，不出现空白塌陷或坐标轴异常。
- **不占用任务栏与程序切换列表**：托盘面板作为附属悬浮窗口弹出，不应在系统任务栏、Dock 或窗口切换列表（如 Alt+Tab / Cmd+Tab）中产生额外的独立应用窗口项。

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST display a compact floating popover window anchored near the system tray icon when the user left-clicks the tray icon (when left-click popover behavior is active).
- **FR-002**: System MUST position the popover window directly below the tray icon when the tray is at the top of the screen, and automatically adjust placement (such as opening above the tray and clamping horizontally) so the entire popover stays visible within the active display's work area regardless of tray position or screen edge proximity.
- **FR-003**: System MUST dismiss (hide) the popover window without quitting the application when the user left-clicks the tray icon again while the popover is visible, clicks anywhere outside the popover, or presses the Escape key.
- **FR-004**: System MUST present the popover window without standard OS titlebar chrome and without appearing as a standalone entry in the taskbar, Dock, or OS window switcher.
- **FR-005**: System MUST render the popover exclusively in the deep-space theme (深空主题) that visually matches the main application window's deep-space design language (color palette, surface hierarchy, rounded cards, borders, typography, and status accents), regardless of whether the main window or operating system is set to a light theme.
- **FR-006**: System MUST NOT display the animated rotating globe/planet background effect from the main window inside the tray popover.
- **FR-007**: System MUST display the current proxy status in the popover, including proxy engine health/phase (running, starting, stopped, or error), active routing mode, and current active proxy node summary.
- **FR-008**: System MUST display live upload and download traffic speeds, active connection count, and a compact mini traffic history line chart (covering a recent short time window such as the last 60 seconds) inside the popover, with a clear placeholder state when traffic data is unavailable or initializing.
- **FR-009**: Users MUST be able to toggle System Proxy and TUN mode directly from the popover, with immediate visual feedback reflecting the true effective state.
- **FR-010**: Users MUST be able to switch the proxy routing mode (Rule, Global, Direct) directly from the popover.
- **FR-011**: System MUST display a clear, actionable inline error message and revert the control to its actual state if toggling System Proxy, TUN mode, or switching routing mode fails, without disrupting currently working connections.
- **FR-012**: Users MUST be able to switch proxy groups with the dropdown beside the group latency test and view their nodes in compact single-line rows. Each row shows the node name, selection state, and latency, with the full name and region available in its tooltip. When switching to Global mode, the popover MUST automatically focus the `GLOBAL` group if present and keep the currently selected group unchanged if absent. In Direct mode, the popover MUST clearly indicate that all traffic bypasses proxy nodes.
- **FR-013**: Users MUST be able to switch the active node within any manually selectable proxy group. The popover MUST show progress, update the selected indicator upon confirmation, and show inline feedback if the request fails. The popover remains open throughout.
- **FR-014**: System MUST support internal vertical scrolling for the node list while keeping the status summary, live traffic overview, and quick proxy controls fixed and visible when the number of nodes exceeds the popover's compact height.
- **FR-015**: System MUST clearly indicate read-only or automatically managed proxy groups (such as auto-test or fallback groups) by showing their currently resolved node while preventing misleading manual override interactions.
- **FR-016**: System MUST provide a quick action within the popover to open and focus the main application window (automatically dismissing the popover upon activation).
- **FR-017**: System MUST keep all displayed status, live traffic metrics, toggles, routing modes, and node selections in the popover continuously synchronized with the main window and system tray state.
- **FR-018**: System MUST preserve existing right-click tray menu functionality alongside the new left-click popover behavior.
- **FR-019**: System MUST gracefully handle empty or unavailable states (no profile loaded, no nodes available, or proxy engine stopped/failed) with clear messaging and a path to open the main window.
- **FR-020**: System MUST provide a "Quick Panel (快捷面板)" option in Settings under tray click behavior, set it as the default left-click behavior, and apply user changes among available tray click behaviors (Quick Panel, Show Main Window, Tray Menu, None) immediately without requiring an application restart.

### Key Entities *(include if feature involves data)*

- **Tray Popover State**: Represents the live view shown in the popover — visibility state, anchor screen coordinates, proxy engine status, live traffic snapshot, active routing mode, system proxy toggle state, TUN toggle state, active inline error feedback, and currently focused proxy group tab/selection.
- **Proxy Status & Traffic Summary**: Represents the high-level operational snapshot — running phase (running, starting, stopped, error), error summary (if any), active profile name, current primary outbound node, live upload/download speeds, active connection count, recent speed history series for the mini chart, and traffic readiness flag.
- **Proxy Group & Node Item**: Represents selectable routing targets — group name, group selection capability (manual vs. automatic), currently active node name, and member node entries containing name, optional region label, measured latency, availability, and active selection flag.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Users can left-click the tray icon and see the populated popover appear in under 150 milliseconds under normal operating conditions.
- **SC-002**: Users can check proxy status and toggle System Proxy or switch the active node in 2 clicks or fewer from the desktop without opening the main window, completing the task in under 3 seconds.
- **SC-003**: 100% of popover visual renders maintain deep-space theme (深空主题) styling with zero rotating-globe background elements, even when the main window or OS appearance is switched to light mode.
- **SC-004**: State changes performed in the popover (proxy toggles, routing mode changes, node switches) reflect in the main window and tray state within 500 milliseconds, and vice versa; while the popover is open, live speed numbers and the mini traffic chart update continuously at the telemetry cadence without layout shift.
- **SC-005**: The popover remains completely visible within screen boundaries across single-display, multi-display, high-DPI, and edge-anchored tray positions with zero clipped primary controls.
- **SC-006**: Dismissing the popover via clicking outside, re-clicking the tray icon, or pressing Escape succeeds reliably on the first attempt without affecting active proxy connections or quitting the application.

## Assumptions

- **Default left-click behavior**: There are no legacy user migrations to preserve; left-clicking the tray icon defaults to toggling the new tray popover window, and the Settings tray-click preference is updated to include "Quick Panel (快捷面板)" as the default alongside existing options (Show Main Window, Tray Menu, None).
- **Deep-space-only scope**: Per explicit user direction, light theme support for the tray popover is intentionally out of scope; the popover always uses the project's deep-space theme (深空主题) palette regardless of global theme preferences.
- **No globe background**: Per explicit user direction, the animated rotating earth/globe background present in the main window is excluded from the popover to keep it lightweight, clean, and fast to render.
- **Live traffic chart scope**: The popover includes a compact real-time speed readout, active connection count, and recent short-window mini line chart for quick glanceability; detailed connection inspection, filtering, and historical analytics remain in the main window.
- **Quick controls scope**: Quick proxy controls cover System Proxy toggle, TUN mode toggle, and routing mode switching (Rule / Global / Direct), plus full proxy group switching and scrollable node selection. Advanced configuration editing, subscription management, logs, and unlock testing remain in the main window.
- **Right-click menu preserved**: Right-clicking the tray icon continues to open the existing native context menu (including Quit and Restart Core) so users always have a fallback entry point.
- **Desktop platforms**: Primary target is desktop environments that support left-click tray popovers (macOS menu bar and Windows taskbar tray); on desktop environments where left-click tray popovers are not supported by the system tray protocol (such as certain Linux tray environments), the application gracefully preserves the existing tray menu interaction.
