# US1 人工验收清单（导入订阅并开始使用）

**状态**：待人工执行——自动化部分已覆盖，但「真的改动系统代理」与「浏览器验证」必须由人在真机上完成。

自动化已覆盖（`go test ./...` 中可查）：

| 场景 | 用例 |
|---|---|
| 无配置时显示导入引导 | `TestShell_HomeWithoutProfile_ShowsImportGuidance` |
| 点击导入入口打开对话框 | `TestShell_ClickImport_OpensDialog` |
| 地址为空时不发起导入并提示 | `TestImportDialog_EmptyURL_BlocksSubmit` |
| 导入成功后更新配置卡 | `TestImportURL_Success_UpdatesProfileCard` |
| 导入失败保留原配置 | `TestImportURL_Failure_KeepsPreviousCurrent` |
| 失败按类别给出文案 | `TestImportDialog_Error_ShowsMappedMessage` |
| 系统代理开关状态回显 | `TestShell_ProxyCard_ShowsSystemState` |
| 无权限时提示管理员 | `TestShell_ProxyCard_NoPrivilege_ShowsHint` |
| 系统代理写入命令构造 | `TestDarwinEnable_SetsProxyForEveryService` |

以下步骤需要真机执行，**会修改你的系统代理设置**，请在操作前确认可以接受：

## 前置

```bash
mise install && go version        # ≥ go1.27.3
go test ./...                     # 应全绿
go tool mygo dev                  # 启动应用
```

准备一份可用订阅（URL 或本地 YAML）。

## 场景 1：首次启动的引导（FR-005）

1. 删除或备份应用数据目录后启动。
2. 期望：首页显示「还没有配置」与两个入口（粘贴链接 / 选择文件）。
3. 记录：是否出现空白页或报错。

## 场景 2：导入并生效（FR-009～FR-011）

1. 点「粘贴链接」，输入订阅地址，点「导入」。
2. 期望：对话框显示「正在导入…」，随后关闭；首页出现配置名与更新时间。
3. 再导入一个**错误地址**（如 `https://example.invalid/sub`）。
4. 期望：对话框给出网络错误文案，且**第一个配置仍在**。

## 场景 3：开启系统代理（FR-018、SC-005）

1. 在首页打开「系统代理」开关。
2. 期望：开关变为开启；`系统设置 → 网络 → 代理` 指向 `127.0.0.1:7897`。
3. 浏览器访问一个需要代理的站点，确认走代理。
4. 关闭开关，期望：系统代理恢复直连，应用内状态同步为关闭。
5. **连续开关 20 次**，记录成功次数（SC-005 要求 100% 且每次状态一致）。

> macOS 上部分网络服务需要管理员权限。若出现「需要管理员权限」，请在
> 系统设置中用管理员账户授权后重试，并记录该提示是否清晰。

## 场景 4：异常与恢复（FR-019、FR-026）

1. 开启代理后，在系统设置中手动关闭代理。
2. 回到应用，触发一次状态刷新（切换页面或重启应用）。
3. 期望：应用显示为「已关闭」，而不是仍显示已开启。
4. 强杀应用（`kill -9`）后重启。
5. 期望：应用能识别残留状态并如实显示；不会卡在「正在应用…」。

## 记录模板

```
日期 / 平台 / 版本：
场景 1：通过 / 失败（现象）
场景 2：通过 / 失败（现象）
场景 3：20 次中成功 __ 次；浏览器验证：通过 / 失败
场景 4：通过 / 失败（现象）
备注：
```

完成后把结果写回本文件末尾，并把 `tasks.md` 的 T043 勾选。
