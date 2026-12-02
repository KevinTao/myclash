# THIRD_PARTY_NOTICES

MyClash 以 GPL-3.0 发布。下列第三方组件随源码或构建产物分发；版本以
`go.mod` / `go.sum` 为准。完整许可证文本见各模块目录中的 `LICENSE`。

## 直接依赖

| 组件 | 版本 | 许可证 | 用途 |
|---|---|---|---|
| `github.com/egoist/mygo` | v0.10.0 | MIT | 原生 UI、窗口、托盘、i18n |
| `github.com/kevintao/goglass` | v0.0.0（`replace` → `../goglass`） | MIT | 顶栏的 Solid 按钮与 Liquid 标签栏（ADR-0005）；模块尚未发布，本地开发期指向同级仓库 |
| `github.com/metacubex/mihomo` | v1.19.33 | GPL-3.0 | 代理内核（以 Go 库嵌入） |
| `gopkg.in/yaml.v3` | v3.0.1 | MIT / Apache-2.0（双许可，取 MIT） | YAML 解析与保真写回 |
| `github.com/dop251/goja` | v0.0.0-20261110204830-f493a2b600d6 | MIT | Clash Verge 兼容的 JS 覆写脚本 |
| `golang.org/x/image` | v0.46.0 | BSD-3-Clause | WebP 图标解码 |
| `golang.org/x/sys` | v0.48.0 | BSD-3-Clause | unix socket 对端凭据（`SO_PEERCRED`/`LOCAL_PEERCRED`）、Windows 命名管道与进程令牌 |

## goja 引入的传递依赖

| 组件 | 版本 | 许可证 | 用途 |
|---|---|---|---|
| `github.com/dlclark/regexp2/v2` | v2.11.0 | MIT | JS 正则表达式 |
| `github.com/go-sourcemap/sourcemap` | v2.1.3+incompatible | BSD-3-Clause | 源码映射（goja 依赖） |

## 其他传递依赖

其余模块为 mihomo 与 goja 的传递依赖，清单与版本见 `go.sum`；许可证以各模块
`LICENSE` 文件为准。若新增直接依赖或升级大版本，必须同步更新本文件。

## 地球贴图

| 内置资源 | 来源 |
|---|---|
| `earth_day.jpg` | NASA Earth Observatory，[Blue Marble: Next Generation](https://science.nasa.gov/earth/earth-observatory/blue-marble-next-generation/base-map/)，2004 年 7 月 MODIS 地表合成图 |
| `earth_clouds.jpg` | NASA Goddard Space Flight Center，[Blue Marble (2002)](https://science.nasa.gov/earth/earth-observatory/the-blue-marble-true-color-global-imagery-at-1km-resolution/)，Reto Stöckli 与 Robert Simmon 的 MODIS 全球云层合成图 |
| `earth_night.jpg` | NASA Earth Observatory，[Black Marble 2016](https://science.nasa.gov/earth/earth-observatory/earth-at-night/maps/)，Suomi NPP VIIRS 夜间灯光图 |

`bg_*.jpg` 静态壁纸由同一组贴图渲染。使用说明见 [NASA 图像与媒体指南](https://www.nasa.gov/nasa-brand-center/images-and-media/)。
