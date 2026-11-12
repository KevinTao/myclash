# Quickstart：配置与订阅管理（002）

**Feature**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md) | **Date**: 2026-11-12

本指南用于本地开发、自动化验证与人工验收。所有命令在仓库根目录执行。

---

## 0. 前置

```bash
mise install          # Go 1.27.3 + golangci-lint 2.15.0
go version            # go1.27.3
go mod download       # 首次需要网络；goja 下载见 §7
```

数据目录（首次运行自动创建）：

| 平台 | 路径 |
|---|---|
| macOS | `~/Library/Application Support/io.github.myclash.myclash/` |
| Windows | `%APPDATA%\io.github.myclash.myclash\` |
| Linux | `~/.config/io.github.myclash.myclash/` |

> 人工验收会**修改系统代理**。开始前确认可以接受；结束时关闭系统代理。

---

## 1. 自动化门禁

```bash
gofmt -l .                                   # 应无输出
go vet ./...
go run ./tools/checkdoc -root .
golangci-lint run ./...
go test ./...
go test -race ./internal/...
CGO_ENABLED=0 GOOS=linux go build ./...
CGO_ENABLED=0 GOOS=windows go build ./...
go tool mygo generate && git diff --exit-code locales/
```

新增测试的重点包：

```bash
go test ./internal/config/profiles/...    # 模型、迁移、路径
go test ./internal/enhance/...            # 13 阶段、丢弃键、脚本
go test ./internal/profile/...            # 拉取、元数据、更新、图标
go test ./internal/app/...                # 用例、调度、并发
go test ./internal/ui/...                 # 配置页、对话框、拦截
```

**通过标准**：全绿；`-race` 无告警；`golangci-lint` 0 issues。

---

## 2. 启动

```bash
go tool mygo dev
```

首次启动无配置，首页显示导入引导；配置页（`/profiles`）从占位变为列表空态。

---

## 3. 准备测试数据

### 3.1 本地配置（推荐，无需网络）

保存为 `/tmp/myclash-local.yaml`：

```yaml
mixed-port: 7897
mode: rule
proxies:
  - name: demo-ss
    type: ss
    server: 127.0.0.1
    port: 8388
    cipher: aes-128-gcm
    password: demo
proxy-groups:
  - name: PROXY
    type: select
    proxies: [demo-ss, DIRECT]
rules:
  - MATCH,PROXY
```

### 3.2 远程订阅

任选一个可用订阅 URL；不可用时用一个本地 HTTP 服务模拟：

```bash
python3 -m http.server 18080 --directory /tmp/myclash-fixtures
# 另一个终端
curl -I http://127.0.0.1:18080/sub.yaml
```

`/tmp/myclash-fixtures/sub.yaml` 内容同上；`missing.yaml` 不存在用于失败场景。

---

## 4. 验收场景

### 场景 1：导入与空态（FR-002、FR-009～FR-012）

1. 备份或清空数据目录后启动。
2. 打开「配置」：应显示「还没有配置」与「导入订阅」「新建本地配置」。
3. 粘贴 `http://127.0.0.1:18080/sub.yaml` 导入。
4. 期望：列表出现该项并标为当前；首页配置卡同步；无白屏。
5. 再次导入同一 URL：提示「已存在」，选择「更新已有」后不新增条目。

**失败记录**：空白页 / 无错误原因 / 重复条目。

### 场景 2：切换与重启保持（FR-003～FR-005）

1. 再导入一份配置（本地文件或第二个 URL）。
2. 点第二项切换：≤1s 生效；首页、代理页、托盘同步。
3. 重启应用：当前项与列表顺序保持。
4. 切到一份损坏配置（把正文改成 `:\n` 后保存）：应保留原生效项并提示失败。

### 场景 3：订阅字段与更新（FR-015～FR-018、FR-022）

1. 右键 → 编辑字段，修改名称、UA、超时、间隔为 1440，保存。
2. 重启：字段保持；间隔小于 1440 时被拒绝并说明。
3. 点「更新」：显示进行中；成功后时间刷新。
4. 把 URL 改为 `http://127.0.0.1:18080/missing.yaml` 保存：立即拉取失败；**旧正文仍生效**，字段修改保留。
5. 「全部更新」：汇总成功/失败，单条失败不影响其他。

### 场景 4：自动更新与暂停（FR-019～FR-021、FR-027）

1. 确认「下次更新时间」显示为「上次 + 间隔」，缺失时显示「尚未更新」。
2. 自动更新的到期行为由自动化测试覆盖（注入时钟）；人工只核对展示。
3. 打开远程配置的 YAML 编辑器并解锁编辑：列表出现「更新已暂停」。
4. 保存或重新锁定：暂停标记消失，计划恢复。

### 场景 5：YAML 编辑与未保存拦截（FR-023～FR-028）

1. 打开当前配置 → 编辑 YAML：有行号、高亮、诊断。
2. 把 `mixed-port` 改为非法值（如 `abc`）保存：拒绝并定位行；内核不受影响。
3. 改一个合法值（如 `mode: global`）保存：立即生效；运行时查看同步。
4. 输入内容不保存，点另一份配置 / 关闭窗口 / 退出：弹保存/放弃/取消；取消后内容还在。
5. 打开 3000 行文件（`for i in $(seq 1 3000); do echo "# line $i"; done` 追加）：打开 ≤1s，滚动/输入不卡。

### 场景 6：覆写与运行时查看（FR-029～FR-034）

1. 全局 Merge 写入：

   ```yaml
   dns:
     enable: true
     nameserver: [1.1.1.1]
   ```

   保存并启用；运行时查看应出现 `dns.enable: true`。
2. 配置级 Script：

   ```js
   function main(config, profileName) {
     config["log-level"] = "debug";
     return config;
   }
   ```

   保存后只有该配置的 `log-level` 变化。
3. 在 Merge 中写 `mixed-port: 9999`：运行时仍是应用端口；界面提示 `mixed-port` 被覆盖。
4. 写一个死循环脚本 `while(true){}`：保存被拒绝，提示脚本超时，上一版仍生效。
5. 写非法 YAML：保存被拒绝，内核仍运行。

### 场景 7：排序、删除与回退（FR-005～FR-008）

1. 拖拽排序 → 重启后顺序保持。
2. 删除非当前项：条目与 `profiles/<uid>.yaml` 均消失。
3. 删除当前项（列表还有配置）：二次确认后自动切到相邻项并提示。
4. 删除最后一项：转发停止，首页回到导入引导。
5. 多选批量删除（含当前项）：确认文案说明后果；删除后无孤立文件。

### 场景 8：图标、用量与主页（FR-036～FR-038）

1. 为配置设置本地 PNG：列表显示；重启仍显示。
2. 替换图标：新图标生效，`icons/` 中旧文件被清理。
3. 图标名包含 `../`：被拒绝并提示。
4. 订阅带 `subscription-userinfo`：显示已用/总量/到期；缺失显示「—」。
5. 有 `home` 时点「打开主页」：系统浏览器打开。

---

## 5. 性能与稳定性检查

| 项 | 方法 | 目标 |
|---|---|---|
| 切换 | 秒表 / 日志时间戳 | ≤1s；界面反馈 ≤200ms |
| 编辑器 | 3000 行文件，滚动 + 连续输入 | ≥55fps，打开 ≤1s，保存 ≤2s |
| 列表 | 50 份配置滚动 | ≥55fps |
| 管道 | `go test -bench ./internal/enhance` | 无脚本 ≤150ms/次 |
| 并发 | 快速连续切换/更新/保存 20 次 | 0 崩溃、0 半截文件 |
| 强杀 | 编辑保存中 `kill -9`，重启 | 恢复最近可用配置，索引不损坏 |
| 内存 | 常驻 8 小时 | 无持续增长（±10%） |

---

## 6. 兼容性检查

1. 用 001 的数据目录启动（保留 `profiles.yaml` + `profiles/`）。
2. 期望：配置、节点选择、主题/语言不丢；当前项自动生效。
3. 手工在 `profiles.yaml` 加一个未知字段，重启并保存一次：未知字段仍在。
4. 手工修改正文注释，重启后编辑器仍显示注释。

---

## 7. 常见问题

**`go mod download` 超时**

```bash
GOPROXY=https://goproxy.cn,direct go mod download github.com/dop251/goja
go mod tidy
```

**脚本保存提示「沙箱不可用」**

- 确认 `os.Executable()` 可执行且未被杀软隔离；
- 查看日志中的子进程退出码与 stderr；
- 若退出码为内存/超时限制，简化脚本后重试。

**编辑后「运行时查看」没变**

- 检查保存是否成功（有诊断/Toast）；
- 检查覆写是否启用；
- 检查内核是否 ready；失败时 runtime 保持上一版。

**删除当前项后没有自动切换**

- 确认列表还有其他项且正文可读；
- 若相邻项失败，会继续尝试下一项，最终回落到「无生效配置」。

---

## 8. 验收记录模板

```text
日期 / 平台 / 版本：
场景 1：通过 / 失败（现象）
场景 2：通过 / 失败
场景 3：通过 / 失败
场景 4：通过 / 失败（展示项）
场景 5：通过 / 失败；3000 行打开 __ ms；输入帧率 __
场景 6：通过 / 失败；丢弃键提示：有 / 无
场景 7：通过 / 失败；删除后残留：有 / 无
场景 8：通过 / 失败
性能：切换 __ ms；管道 __ ms；内存 __ MB
```

完成后写入 `specs/002-config-profiles/acceptance-config.md`，并在 `tasks.md` 勾选收尾任务。
