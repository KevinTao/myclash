# 实施进度与交接（002 配置与订阅管理）

**更新**：2026-11-12
**分支**：`main`
**最近代码提交**：`5fc14ea test(ui/profiles): 补 50 份列表帧预算并隔离 race 性能用例`
**任务状态**：`tasks.md` 89/89 已勾选（T087 的体积项记录了超预算偏差）

## 已完成

### Foundational + US1 + US2 + US3 + US4 + US5 + US6 + Polish

- `internal/config/verge`
  - `Config` 增加 `enable_global_merge`/`enable_global_script`（指针三态，缺省「文件存在即启用」）与 `Path`
- `internal/config/profiles`
  - `Option` 字段、默认值与校验（interval 1440～43200 分钟、timeout 5～120 秒、UA ≤256）
  - `Item`/`Index` 扩展：desc/home/icon/editable/last_failed_at/option/extra
  - `FindByURL`、`Move`、`RemoveMany`、`Normalize`、`Item.Validate`
  - `yaml.Node` 级索引写回：保留未知字段与注释；已知字段被清空时从节点删除
  - 文件路径 API：正文/merge/script/全局覆写/图标；正文目录为 `BodyDir`
- `internal/enhance`
  - 13 阶段管道：parse → defaults → tun → dns → capture → global merge/script →
    profile merge/script → enforce → normalize → cleanup → validate
  - 权威字段回填与丢弃键去重
  - goja 子进程沙箱：3s 超时、128MiB RSS 看门狗、`main(config, profileName)`
  - **T017**：RSS 读取按平台拆分——Linux `/proc/<pid>/status`、macOS `ps`、
    Windows `GetProcessMemoryInfo`、其他平台 `errRSSUnsupported` 退化为仅超时；
    父进程 50ms 轮询，超限先置标记再 Kill，错误归为 `KindScript`
  - **T021**：`testdata/` 增加 7 组 golden（无覆写、全局/配置级 merge、全局/配置级
    script、执行顺序、权威回填）与脚本超内存用例；保留注释与键序在 golden 中可见
  - `executor.ParseWithBytes` 预校验；校验前把 mihomo 工作目录指向应用数据目录
- `internal/profile`
  - `FetchWith`：UA/超时/代理/忽略证书/304 条件请求/ETag；`buildRequest`、
    `httpClient`、`parseFetchResponse` 拆分以便单测
  - `subscription-userinfo` 与主页解析
  - `icon.go` 图标缓存：本地复制/远程下载（10s、1MiB、png/jpeg/webp）、
    `icons/<uid>.<ext>`、路径穿越拒绝、替换后清理旧扩展名
  - `Update`：拉取 → 调用方校验 → 原子写正文 → 更新 `updated`/ETag/Extra；
    失败只写 `last_error`/`last_failed_at`，旧正文不动
  - 304 保留旧缓存头与用量元数据；200 缺字段时清理
- `internal/app`
  - Profiles/Editor/Overrides/Runtime/Notice 快照结构
  - 运行时配置 `clash-verge.yaml` 落盘与快照发布
  - 创建/切换/删除/重排/刷新、导入（URL/文件/重复 URL/addOnly）
  - `SaveProfileOption`、`UpdateProfile`/`UpdateAllProfiles`、same-UID single-flight
  - 调度器 30s tick + `wake`、启动 5s 补更新、失败 10 分钟重试、退出取消并等待
  - `SaveProfileBody`：管道校验 → 内核应用 → 写正文 → 写索引；失败不落盘
  - `ValidateProfileBody`/`FormatProfileBody`：诊断带行列；格式化保留注释与键序
  - `SetProfileEditable`：解锁即暂停自动更新，保存/重新锁定恢复
  - `ReorderProfiles`/`ReorderProfilesMany`/`DeleteProfiles` 事务化与回滚
  - 覆写读取/保存/启用停用；丢弃键通知按 `uid|字段` 24 小时去重
  - 图标缓存、用量与到期、`OpenProfileHome`（仅 http/https）
  - **T030**：`testutil_test.go` 集中假内核（记录 bytes）、fake client、可注入
    时钟、临时数据目录、调度通道与快照等待
  - **T031**：`writeMu` 串行化写入；补 20 并发创建配置的回归用例
- `internal/ui`
  - 配置页列表、空态、切换、删除确认、新建本地配置、导入对话框
  - 订阅字段表单、右键菜单、全部更新/刷新、暂停/更新徽标
  - YAML 编辑器、诊断定位、格式化、只读/解锁、四类未保存拦截
  - 多选、拖拽排序、批量删除与确认文案
  - 覆写对话框、运行时配置只读查看、丢弃键横幅
  - 订阅图标、用量/到期、打开主页
  - **T087**：新增 50 份配置的帧预算用例；编辑器与管道基准保留
- `docs/` 与验收
  - **T083**：`docs/02` §4/§5.4/§6/§7 与 README 同步 13 阶段管道、脚本子进程沙箱、
    `clash-verge.yaml` 落盘与图标/覆写文件布局
  - **T084**：`THIRD_PARTY_NOTICES.md` 与 ADR-0002 对齐实际依赖/阶段函数；goja
    转为直接依赖
  - **T085**：`acceptance-config.md` 记录 quickstart 场景 1～8 的自动化覆盖与结果
  - **T086**：全量门禁通过（见下）
  - **T088**：旧 `PrepareRuntimeConfig` 无残留；lint 的 funlen/gocyclo/lll/
    errorlint/revive/unparam 等问题已修复或通过拆分消除
  - **T089**：按 scope 拆分提交（`feat(enhance)`、`test(config)`、
    `refactor(profile)`、`refactor(ui/profiles)`、`test(ui/profiles)`、`docs(specs)`）

### 测试与门禁

```bash
GOCACHE=/tmp/myclash-go-cache go test ./... -p 1
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/...
GOCACHE=/tmp/myclash-go-cache go vet ./...
GOCACHE=/tmp/myclash-go-cache go vet -tags mygo_noinspector ./...
GOCACHE=/tmp/myclash-go-cache golangci-lint run ./...
GOCACHE=/tmp/myclash-go-cache go run ./tools/checkdoc -root .
gofmt -l .
GOCACHE=/tmp/myclash-go-cache CGO_ENABLED=0 GOOS=linux go build ./...
GOCACHE=/tmp/myclash-go-cache CGO_ENABLED=0 GOOS=windows go build ./...
GOCACHE=/tmp/myclash-go-cache go tool mygo generate && git diff --exit-code locales/
```

以上均通过（`golangci-lint` 0 issues，`checkdoc` 0 处，`gofmt` 无输出）。

**性能实测（macOS arm64）**：无脚本管道 0.36ms/次；3000 行编辑器打开 5.9ms、
输入 2.4ms/帧、格式化 0.31ms；50 份配置列表 2.9ms/帧。

**已知偏差：发布体积**
- 发布参数：`-trimpath -tags mygo_noinspector -ldflags "-s -w -X github.com/egoist/mygo.production=1"`。
- macOS arm64 63.1MiB、Linux amd64 68.5MiB，超过 NFR-03 的 60MiB。
- 002 实施前基线 `ca27bc8` 用同参数构建 macOS 产物为 63.0MiB，说明超限不是本切片
  引入，而是内核依赖/工具链体积已超出预算；后续通过裁剪内核特性或拆分 sidecar 处理。

**环境说明**：
- 本机 `GOCACHE` 默认目录在沙箱外，统一加 `GOCACHE=/tmp/myclash-go-cache`；
  跨平台构建在模块缓存不可写时使用 `GOMODCACHE=/tmp/myclash-gomodcache` 加本地
  `file://` 代理。
- `internal/ui` 帧预算与真实内嵌内核用例在 `-race` 下跳过：前者被竞态检测放大到
  ~30ms，后者会触发 mihomo v1.19.33 监听器的上游竞态；两者在非 race 模式单独运行。

## 未完成 / 后续

- **NFR-03 发布体积**：需单独切片处理（裁剪 mihomo 特性或 sidecar 化），不阻塞 002
  功能验收。
- **真机复核**：托盘、系统代理、真实系统浏览器与真实窗口的人工步骤尚未执行；自动化
  已覆盖对应逻辑，发布前需按 `acceptance-config.md` 做一次人工确认。

## 关键决策

- 覆写每层固定一份 Merge + 一份 Script，层级顺序固定（澄清 Q1）
- 远程解锁编辑期间暂停自动更新（Q2）
- 影响获取的字段保存后立即拉取（Q3）
- 手动更新成功后重置下次时间（Q4）
- 未保存修改关闭窗口时拦截（Q5）
- 保存正文先校验与内核 apply，成功后才写正文/索引；失败时正文、`clash-verge.yaml`、
  内核均不变
- 脚本在隐藏子命令中跑 goja，不在主进程（ADR-0002）；RSS 读取按平台实现，
  不支持平台退化为仅超时
- 自动更新失败重试计划写入索引 `extra`（`update_retry`/`next_attempt`），成功即清除
- 两项代理都开启时更新优先走内核代理；代理不可用直接返回可读失败
- 校验必须与内核使用同一 `HomeDir`，否则 GEOIP 规则会去默认目录找 MMDB
- 删除事务：文件内容先读入内存备份 → 删除 → 最后写索引；任一步失败整体回滚
- 删除当前项优先原下标处的下一项，否则上一项；批量删除按「当前项之前的被删数量」折算
- 多选状态只存在 Shell（`Selection[string]`，键为 uid），不进快照
- 丢弃键提醒按「uid|字段」去重 24 小时；`Snapshot.Runtime.Discarded` 始终保留最近一次
- 图标缓存文件名固定 `<uid>.<ext>`，uid 拒绝绝对路径/分隔符/点目录；先写缓存再写索引
- 列表图标按 `uid+sha256` 在 Shell 内缓存解码结果；内容变化自动重解码
- golden 用例的脚本走进程内 goja（`execSandbox` 注入），子进程超时/内存单独测
- 帧预算与真实内核用例只在非 race 模式运行，避免用放宽阈值掩盖真实竞态

## 恢复方式

1. 读 `specs/002-config-profiles/tasks.md`、`data-model.md` 与
   `acceptance-config.md`；
2. 002 功能任务已全部完成；后续从「发布体积」或真机复核开始；
3. 新增改动仍先写失败用例，再实现；
4. 每完成一个故事/切片提交一次，提交信息带 `Refs`。

## 工作区注意

- `tray.go` 与 `resources/mygo-proxy-tray.svg`、`resources/tray-template.png` 已在
  003 收尾时单独提交（`016ce7d feat(tray)`），不再作为遗留改动。
- `goja` 现在已是 `go.mod` 的直接依赖。
