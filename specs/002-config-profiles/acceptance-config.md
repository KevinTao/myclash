# 验收记录：配置与订阅管理（002）

- **日期**：2026-11-12
- **平台**：macOS 15（arm64），Go 1.27.4，`CGO_ENABLED=0`
- **范围**：`quickstart.md` 场景 1～8 与性能检查
- **方式**：无窗口自动化。界面用 `ui.Tester` 驱动真实 `Shell`/页面/对话框；网络用
  `httptest` 假订阅；应用用例用临时数据目录；性能用 `testing.B` 与帧预算用例。
  没有真人点击真实窗口，也没有真的改系统代理或拉起系统浏览器。

## 场景结果

| 场景 | 结果 | 覆盖用例与观察 |
|---|---|---|
| 1 导入与空态 | ✅ 通过 | `TestProfilesPage_Empty_ShowsBothActions`、`TestImportURL_Success_ActivatesItem`、`TestImportURL_SameURL_UpdatesExisting`、`TestImportURLWith_AddOnly_KeepsCurrent`、`TestImportURLNew_ForcesSecondEntry`；空态显示导入/新建，重复 URL 更新原项或强制新建，无重复条目 |
| 2 切换与重启保持 | ✅ 通过 | `TestActivate_UnknownUID_KeepsCurrent`、`TestImportSwitchRestart_KeepsCurrent`、`TestImportURL_Failure_KeepsPreviousCurrent`；重启后当前项与顺序保持，切换失败保留原当前项 |
| 3 订阅字段与更新 | ✅ 通过 | `TestSaveProfileOption_PersistsAndValidates`、`TestSaveProfileOption_FetchFieldChange_TriggersUpdate`、`TestUpdateProfile_FailureKeepsOldBodyAndRuntime`、`TestUpdateAllProfiles_Summarizes`；interval/超时/URL 校验生效，失败保留旧正文，全部更新逐条汇总 |
| 4 自动更新与暂停 | ✅ 通过 | `TestScheduler_UpdatesDueProfile`、`TestScheduler_RetriesFailedUpdateOnce`、`TestScheduler_SkipsPausedAndAutoDisabled`、`TestScheduler_StartupCatchUp`、`TestScheduler_ManualSuccess_ResetsNextSchedule`、`TestSetProfileEditable_PausesSchedulerAndSaveRestores`；注入时钟与 tick，暂停项不发请求，解锁后恢复计划 |
| 5 YAML 编辑与未保存拦截 | ✅ 通过 | `TestSaveProfileBody_AppliesAndWritesRuntime`、`TestSaveProfileBody_SyntaxError_LeavesDiskAndKernelUntouched`、`TestFormatProfileBody_PreservesCommentsAndOrder`、`TestProfileEditor_*`、`TestShell_Navigate_Dirty_InterceptsLeavingProfiles`、`TestShell_CanCloseWindow_Dirty_AsksBeforeHiding`、`TestShell_CanQuit_Dirty_AsksFirst`、`TestShell_ActivateProfile_Dirty_AsksFirst`；四类离开路径均进入保存/放弃/取消 |
| 6 覆写与运行时查看 | ✅ 通过 | `TestLoadOverrides_ReadsContentAndEnabledState`、`TestSaveOverrides_WritesFilesFlagsAndApplies`、`TestSaveOverrides_ProfileLayerAppliesAfterGlobal`、`TestSaveOverrides_InvalidMergeKeepsDiskAndRuntime`、`TestSaveOverrides_ScriptErrorKeepsPreviousRuntime`、`TestSaveOverrides_DiscardNoticeOncePerPathPerDay`、`TestProfilesPage_ConflictBanner_ListsOverriddenFields`；错误显示阶段，冲突提示 `mixed-port` |
| 7 排序、删除与回退 | ✅ 通过 | `TestReorderProfiles_PersistsOrderAndKeepsNodeData`、`TestReorderProfilesMany_MovesRowsTogether`、`TestDeleteProfiles_CurrentFallsBackToNextThenPrevious`、`TestDeleteProfiles_BatchRemovesFilesWithoutOrphans`、`TestDeleteProfiles_RollsBackWhenFileRemovalFails`、`TestProfilesPage_BatchDelete_*`；删除后无孤立文件，含当前项的确认文案不同 |
| 8 图标、用量与主页 | ✅ 通过 | `internal/profile` 的 `TestCacheIcon_LocalFileCopiesIntoCache`、`TestCacheIcon_RemoteURLDownloads`、`TestCacheIcon_ReplacementRemovesOldExtension`、`TestCacheIcon_RejectsUnsafeNames`、`TestRemoveIcon_DeletesAllExtensions`，`TestSaveProfileOption_CachesIconAndClearsOnRemoval`、`TestUsageOf_UsesUploadPlusDownloadAndPlaceholders`、`TestRefreshProfiles_ExpiringSoonNotifiesOnce`、`TestOpenProfileHome_OpensHTTPOnly`；本地/远程图标、替换清理、`../` 拒绝、缺失用量显示 `—` |

> 场景 8 的「系统浏览器打开」用注入的 `openExternal` 验证 URL 与错误路径，未真正拉起浏览器；
> 其余涉及真实窗口的步骤由 `ui.Tester` 覆盖渲染与交互，未做真人点击。

## 自动化门禁

```bash
GOCACHE=/tmp/myclash-go-cache go test ./... -p 1                  # 通过
GOCACHE=/tmp/myclash-go-cache go test -race ./internal/...        # 通过（17 个包）
GOCACHE=/tmp/myclash-go-cache go vet ./...                        # 通过
GOCACHE=/tmp/myclash-go-cache go vet -tags mygo_noinspector ./... # 通过
gofmt -l .                                                        # 无输出
GOCACHE=/tmp/myclash-go-cache go run ./tools/checkdoc -root .     # 0 处
GOCACHE=/tmp/myclash-go-cache golangci-lint run ./...             # 0 issues
CGO_ENABLED=0 GOOS=linux go build ./...                           # 通过
CGO_ENABLED=0 GOOS=windows go build ./...                         # 通过
go tool mygo generate && git diff --exit-code locales/            # 无 diff
```

`-race` 下跳过两类用例并记录原因：

- 真实内嵌内核集成用例：mihomo v1.19.33 的监听器存在上游竞态（`SetSkipAuthPrefixes` 与
  `skipAuth` 并发读写），与 002 代码无关；真实内核用例在非 race 模式单独运行。
- 帧预算用例：竞态检测把每帧放大到约 30ms，性能预算只在非 race 模式测量。

## 性能

| 项 | 目标 | 实测 | 结论 |
|---|---|---|---|
| 无脚本管道 | ≤150ms | 0.36ms/次（`BenchmarkRun_NoOverride`，20 次） | ✅ |
| 3000 行编辑器打开 | ≤1s | 5.9ms（`BenchmarkProfileEditor_3000Lines/open`） | ✅ |
| 3000 行输入 | ≥55fps | 2.4ms/帧（`/input`） | ✅ |
| 3000 行格式化 | ≤2s | 0.31ms（`/format`） | ✅ |
| 50 份配置列表 | ≥55fps（18ms） | 2.9ms/帧（`TestProfilesPage_50Rows_FrameBudget`） | ✅ |
| 发布体积 | ≤60MiB | macOS arm64 63.1MiB；Linux amd64 68.5MiB | ❌ 超预算 |

**体积偏差说明**：以 002 实施前的 `ca27bc8` 为基线，用同一发布参数
（`-trimpath -tags mygo_noinspector -ldflags "-s -w -X github.com/egoist/mygo.production=1"`）
构建 macOS arm64 产物仍为 63.0MiB，说明超限不是本次改动引入，而是 mihomo/工具链体积
随基线已超出 NFR-03。该偏差单独记录，后续通过裁剪内核特性或拆分 sidecar 处理；不计入
002 的功能验收失败。

## 结论

功能场景 1～8 与除「发布体积」外的性能项全部通过；发布体积超预算为既有问题，
已记录在案。真实窗口、系统浏览器与系统代理的人工步骤仍需在发布前做一次真机复核。
