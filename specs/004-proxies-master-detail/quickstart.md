# Quickstart: 代理页双栏工作台

**Feature**: `004-proxies-master-detail` | **Date**: 2026-11-16

本文件给出可执行的验证步骤。所有夹具必须脱敏：不得包含真实订阅地址、服务器域名、密码或 UUID。

## 前置条件

```bash
go version                 # 1.27.3
go test ./...              # 基线全绿
go vet ./...
```

## 1. 准备大配置夹具

- app 测试夹具: `internal/app/testdata/proxies_large.yaml`
  - 11 个组（10 选择 + 1 自动）、74 个节点、29 个地区、3 种协议、3 层嵌套。
  - 名称使用虚构的 `region-N` 风格或与现网同形的脱敏名称；不得复制真实节点名中的域名信息。
- UI 视图测试与 `tools/preview` 各自用同形数据构造 helper（不新增仅测试用的包）。

验证夹具规模：

```bash
go test ./internal/app -run TestLargeFixtureShape -v
```

预期：组数 11、唯一节点 74、地区 29、协议种类 3、最大嵌套深度 3。

## 2. 数据层验证

```bash
go test ./internal/app -run 'Proxy|Delay|Select' -v
go test ./internal/config/uistate -v
```

预期覆盖：

- 四种排序：默认、延时、名称（自然序）、地区。
- 四种筛选与搜索作用域叠加；过滤不改变当前选择，不删除当前选择所在组。
- 地区解析：`🇭🇰 香港 01`、`🇲🇾 马来西亚 01`、无旗帜名称、订阅信息类名称（归“未标注”）。
- 协议映射：`Hysteria2 → hy2`、`Trojan → trojan`、`AnyTLS → anytls`、未知类型保留原文。
- 链路解析：3 层嵌套、循环引用、超过 8 层时截断并标记。
- 全部测速：假内核记录的延时请求次数 = 74；同一节点结果在所有组一致。
- 只读组：对自动组调用选择不产生内核请求。
- 偏好往返：写入后重新加载一致；非法枚举与不存在的组回退。

## 3. 视图测试

```bash
go test ./internal/ui -run 'Proxies|Layout' -v
```

预期覆盖：

- 1180 宽：组栏 11 行全部进入文本树，网格 4 列。
- 900 宽：网格 3 列，无横向滚动；页面内容宽（窗口宽减左右内边距 44）< 760 时组栏折叠为工作台头部的组选择下拉。主窗口最小宽度是 900，因此折叠分支用 `-width 760` 的预览/视图测试覆盖，900 宽仍保留组栏并排 3 列。
- 搜索作用域：本组只过滤卡片；全部模式标注命中组并切换。
- 只读组点击无选择、无错误提示；嵌套组卡片主体与进入按钮语义不同。
- 定位：目标组被激活、滚动到可见、高亮状态在 2 秒窗口内。
- 空态：无订阅、启动中、失败、过滤无结果、组为空。
- 键盘：组栏上下键切换、`Cmd/Ctrl+F` 聚焦搜索、`Esc` 清空后再按一次退出
  焦点、网格方向键移动焦点、`Enter` 选择、`Space` 只测速；窄窗头部组下拉
  `Enter`/`Space` 展开、`Esc` 收起。

## 4. 性能验证

```bash
go test ./internal/ui -run 'Frame|Budget|Large' -v
go test ./internal/ui -run 'Virtual' -v
```

预期：

- 74 节点/11 组与 500 节点/50 组：帧耗时 ≤ 16ms。
- 10000 行列表仍只构建可视行（沿用现有虚拟化测试）。
- 组栏与网格均无“每帧全量构建”的回退。

## 5. 预览与截图

```bash
go run ./tools/preview -out docs/design-preview -page proxies
go run ./tools/preview -out docs/design-preview -page proxies -dark
go run ./tools/preview -out docs/design-preview -page proxies -width 900 -name proxies-900
go run ./tools/preview -out docs/design-preview -page proxies -width 760 -name proxies-760
```

预期：`proxies.png`、`proxies-dark.png`、`proxies-900.png`、`proxies-760.png`
四张，展示 11 组/74 节点/29 地区/3 协议/3 层嵌套、详细密度、协议与地区
chip。900 宽仍是双栏 3 列；760 宽内容宽 716 < 760，组栏折叠为头部下拉。
`tools/preview/main_test.go` 守卫数据形状（11/74/29/3/3 层）、1180 的 4 列、
900 的双栏 3 列、760 的折叠与头部下拉，以及双主题亮度差。

## 6. 手工端到端场景

启动应用：`go tool mygo dev`。

| 编号 | 操作 | 预期 |
|---|---|---|
| S1 | 打开代理页 | 左栏 11 组一屏可见；右栏默认详细密度，4 列 |
| S2 | 点击左栏“🤖 AI 服务” | 右栏切换；组行高亮；节点从第一行开始 |
| S3 | 点击“🇭🇰 香港 01” | 卡片选中；左栏该组“当前”更新；链路条显示 `… › 🇭🇰 香港 01 · 42ms` |
| S4 | 排序切“按延时” | 可用节点按延时升序，未测/不可用末尾；选择不丢 |
| S5 | 地区筛选“香港” | 只剩香港节点；计数正确；再点取消恢复 |
| S6 | 搜索“hy2” | 只剩 hysteria2 节点；切“全部”作用域后左栏标注命中组 |
| S7 | 全部测速 | 进度 `n/74`；同一节点在不同组延时一致；卡片不跳动 |
| S8 | 进入“♻️ 自动选择”并点击成员 | 不产生选择、不出现失败提示；可返回父组 |
| S9 | 900×600 窗口 | 网格 3 列、组栏可用；无横向滚动；全流程可完成（窄窗折叠用 760 宽预览复核） |
| S10 | 规则页“定位策略组” | 跳到代理页目标组并高亮约 2 秒 |
| S11 | 重启应用 | 恢复上次组、排序、密度、筛选、作用域 |
| S12 | 删除偏好文件中的 `proxies` 段 | 使用默认值，页面正常 |

## 7. 回归检查

```bash
go test ./...
go test -race ./internal/...
go vet ./...
```

- 首页、订阅、规则、连接、日志页的既有测试全绿。
- `go run ./tools/preview -page home` 等既有预览不受影响。
- `ui_state.json` 中 `connections` 段与未知字段保持不变。

## 8. 宪章 VI 可测量门禁记录（2026-11-17）

环境：macOS arm64；Go 1.27.4；`GOCACHE=/tmp/myclash-go-cache`。

| 门禁 | 命令/用例 | 结果 |
|---|---|---|
| 全量测试 | `go test ./... -count=1` | PASS（20 个包） |
| 竞态 | `go test -race ./internal/... -count=1` | PASS |
| 静态检查 | `go vet ./...`、`go vet -tags mygo_noinspector ./...` | 无输出 |
| 文档注释 | `go run ./tools/checkdoc -root ./internal` | PASS |
| 格式/生成 | `gofmt -l .`、`go tool mygo generate` | 无输出；生成物无差异 |
| 帧预算 11 组/74 节点 | `go test ./internal/ui -run TestProxiesPage_FrameBudget -count=3 -v` | 切组 4.24–5.04 ms，滚动 3.69–3.89 ms |
| 帧预算 50 组/500 节点 | 同上 | 切组 4.49–4.68 ms，滚动 3.99–4.05 ms |
| 虚拟化 | `TestProxiesPage_GridBuildsOnlyVisibleRows`（500 节点） | PASS，一帧只建可视行 |
| 测速请求数 | `TestTestAll_DedupesUniqueNodesAndDrivesProgress` | 75 次 = 74 个节点 + 1 个订阅信息节点，同名只请求一次 |
| 只读组不发起选择 | `TestProxiesPage_ReadonlyGroupDoesNotSelect` 等 US4 用例 | PASS |
| 持久化往返 | `go test ./internal/config/uistate -count=1` | PASS |
| 双主题预览 | 第 5 节的四条命令 | 四张 PNG 已生成，深色/浅色平均亮度差 ≥ 40 |
| 脱敏 | `TestSampleProxiesIsSanitized`、`internal/app/testdata/proxies_large.yaml` | 无真实订阅地址/域名/口令 |

帧预算口径：测试渲染器没有 GPU，整块玻璃面板的背景模糊比纯色卡片多约
4–5 ms；应用实际走 Metal/HLSL/GLSL 着色器，因此 16 ms 上限抓的是「忘记
虚拟化」这类数十毫秒回退，而不是像素级性能。

## 9. 完成判定

满足 `spec.md` 的 SC-001 至 SC-009，并且以上命令全部通过、双主题预览已更新、未引入真实订阅数据。
