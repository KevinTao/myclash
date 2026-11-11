# ADR-0002: 配置管道归属与脚本沙箱

- 状态：已接受
- 日期：2026-11-12
- 决策者：项目维护者
- 关联需求：PF-07（Merge/Script）、DM-09（生效顺序）、DM-10（权威字段）、FR-031（脚本约束）

## 背景

001 只实现了「单份配置 → 覆盖端口 → 启动内核」的最小链路，运行配置在内存中生成，没有落盘，也没有 Merge/Script。002 要支持多配置、全局与配置级覆写、运行时配置查看，并要求与 Clash Verge 的 `merge.yaml` / `script.js` / `profiles/<uid>-merge.yaml` / `<uid>.js` 兼容。

需要回答三个问题：

1. 12 阶段管道放在哪个包，按什么顺序执行；
2. JavaScript 用哪个运行时，在哪里执行；
3. 「运行时配置」如何保证与内核实际收到的一致。

## 决策

1. **管道归属**：新建 `internal/enhance`，以 `yaml.Node` 为全链路载体，固定 12 个阶段：
   `parse → defaults → tun(off) → dns(off) → capture-authoritative → global-merge → global-script → profile-merge → profile-script → enforce-authoritative → normalize → cleanup/sort`。
   阶段函数统一为 `func(ctx, *Input) (*yaml.Node, error)`，错误带阶段名与行号。
2. **脚本运行时**：采用 `github.com/dop251/goja`（MIT），脚本约定 `main(config, profileName)`。
3. **脚本执行位置**：goja **运行在短生命周期子进程中**，由同一二进制的隐藏子命令承载（`myclash --script-sandbox`）。父进程通过 stdin/stdout 传 JSON；子进程 3 秒超时、128MiB RSS 看门狗（父进程每 50ms 读取）、只注入纯 JSON 与 `main`，不提供文件/网络/进程 API。
4. **运行时配置**：管道成功后，同一份 `[]byte` 同时写入 `<data>/clash-verge.yaml` 并传给内核；`Snapshot.Runtime` 保存文本与 sha256，查看内容与内核实际 bytes 必须一致。
5. **权威字段**：`mixed-port`、`socks-port`、`external-controller*`、`secret`、`allow-lan`、`mode`、`log-level`、`tun.enable`、`geox-url` 由界面拥有；覆写后可修改，但最终回填，并把被覆盖路径作为「丢弃键」提示。

> 注意：**goja 本身没有被否决**。被否决的是「把 goja 直接跑在应用主进程内」这一执行方式。

## 备选方案

| 方案 | 优点 | 缺点 | 为何不选 |
|---|---|---|---|
| goja 在主进程内执行 | 无进程启动开销；调用简单 | goja 只有 `Interrupt` / `SetMaxCallStackSize`，没有内存配额；`debug.SetMemoryLimit` 是进程级软限，会同时影响 UI 与内核；大对象分配可能在中断前吃满内存 | 无法满足 FR-031 的 128MiB 上限 |
| QuickJS / WASM 运行时 | 沙箱成熟、内存可控 | 需要 cgo 或额外 WASM 依赖 | 违背「纯 Go、无 cgo」约束 |
| 不做 Script，只做 Merge | 实现量最小 | 不满足 PF-07；Clash Verge 用户脚本迁移失败 | 与 M2 目标冲突 |
| 独立 helper 二进制 | 隔离最彻底 | 需要额外打包、签名、跨平台分发 | 单一二进制约束；隐藏子命令已能达到同样隔离 |
| 自研 JS 解释器 | 完全可控 | 成本远高于引入 MIT 依赖 | 不具可行性 |

## 后果

- 新增 goja 及其传递依赖（`regexp2/v2`、`sourcemap`），发布体积预计增加约 2MB；需登记 `THIRD_PARTY_NOTICES.md`。
- 每次保存/生效脚本会多一次进程启动（约 20～50ms）；只在配置变更时发生，可接受。
- Windows 上自身二进制启动可能被杀软拦截；失败时降级为「脚本未执行」并保留上一版，错误可读。
- 管道与脚本可独立测试：阶段 golden、子进程超时/内存用例、运行时与内核 bytes 哈希比对。
- 若未来需要更强隔离，可把隐藏子命令替换为独立 sandbox helper，而不改管道接口。

## 验证方式

- `go test ./internal/enhance/...`：阶段顺序、权威回填、丢弃键、脚本超时、脚本 OOM、YAML/内核校验失败。
- `go test ./internal/app/...`：`clash-verge.yaml` 与传给内核的 bytes 哈希一致；失败时二者均不变。
- `CGO_ENABLED=0 GOOS=linux|windows go build ./...`：三平台构建通过。
- quickstart 场景 6：覆写、脚本、死循环、非法 YAML 的可见行为符合预期。
