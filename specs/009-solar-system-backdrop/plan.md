# 实施计划 · MyClash 太阳系背景与地平线动效

**日期** 2026-12-10 · **功能编号** 009 · **规格** [spec.md](spec.md)  
**关联产品需求** SB-01、SB-02、SB-03、SB-04、SB-05

## 方案

在主窗口外壳内建立共享太阳系背景。将当前路由、快照中的真实接管状态和有效节点摘要转换为目标机位。保留首页现有地球外观、接管动画曲线和地理叠层，扩展页面间镜头从当前姿态沿图册路线移动的能力。绘制前判定天体可见性，定格后复用背景。贴图按需异步准备，由具备预算、优先级和淘汰记录的缓存管理。

## 技术上下文

| 项目 | 约束与方案 |
|---|---|
| 运行时 | Go 1.27.4，仓库已锁定的 mygo v0.10.0、goglass v0.1.5，保持原生绘制 |
| 状态来源 | `app.Snapshot` 中系统代理、TUN 和已确认节点状态。首页现有待确认节点只用于局部预览。用例和路由守卫保持原有职责 |
| 资源与线程 | 复用 `internal/ui/assets/`。贴图随应用提供，按需在工作协程解码，由 UI 线程提交可见状态和处理渲染资源生命周期 |
| 平台 | macOS、Windows、Linux。支持现有减少动态效果和软件／资源不可用时的静态兜底 |
| 测试 | Go 单元测试、`ui.Tester` 无窗口视图测试、真窗口截图与时间序列、三平台构建、CPU 和 GPU 驻留测量 |
| 量化目标 | 视口外天体绘制调用为 0。静置和隐藏期间背景主动帧请求和天体着色增量为 0。冷启动到可交互按 [PR 门禁](../../docs/03-development-rules.md#9-性能与资源预算) 验收，使用 800 ms 上限。分别记录 CPU 缓存和 GPU 实际驻留的预算与峰值 |
| 标定 | 在原型双向验证 01、12、07 后记录切页时长、缓动及构图容差。保留约 850 ms 的首页接管动画。测量目标设备后定稿贴图预算 |

## 宪章检查

| 宪章 | 设计约束 |
|---|---|
| I 原生单进程 | 使用已有 mygo 路径，保持 `CGO_ENABLED=0`。设计图只用于规格和验收 |
| II 状态即真相 | 前景仍从原有快照与路由读取。背景只持有镜头、纹理、缓存与计数等视图状态。解码与大对象操作移出每帧视图 |
| III 可恢复 | 慢加载、解码失败、软件绘制和设备重建保留可用背景。产生诊断时复用现有错误分类与记录方式 |
| IV 兼容性 | 保留旧配置字段的读取和回写。继续尊重减少动态效果，更新过时的自转设置入口 |
| V 权限与隐私 | 背景只消费业务状态，不发起系统代理、TUN 或节点变更。背景资源随应用交付，统计存于本地诊断 |
| VI 质量门禁 | 记录同机前后数据、截图和验证方法。实现后通过竞态检测、视图测试、静态检查和 CI 现有三平台门禁 |

阶段 1 设计完成复查同样适用上述约束。绘制保留和真 GPU 资源释放能力由技术任务先在已锁版本验证，按 [research.md](research.md) 的决策落地。

## 文件归属与实施顺序

下列新增 Go 文件名是实施落点。现有代码沿用其所属文件和入口。

| 组件 | 文件 | 实施内容 |
|---|---|---|
| 主窗口接入 | `internal/ui/shell.go`、`internal/ui/page_transition.go`、`internal/ui/editor_session.go`、`main.go` | 在路由确认及快照更新后协调背景，接入现有主窗口隐藏、恢复和轻量化销毁生命周期。设置返回、编辑器阻止离开、前景交互与减少动态效果均沿原入口工作 |
| 地球与航线 | `internal/ui/earth_globe.go`、`internal/ui/earth_geo.go`、`internal/ui/page_home_layout.go`、作为确认语义依据的 `internal/app/idle_memory.go` | 复用地球着色和航线构图，核对系统代理与 TUN 确认字段，隔离首页接管进度和切页进度 |
| 场景与运镜 | `internal/ui/solar_scene.go`、`internal/ui/solar_camera.go`、`internal/ui/solar_routes.go`、`internal/ui/earth_page_transition.go` | 八页固定机位、共享坐标、28 条路由记录、独立光轴关键帧与改线。替换原有首页/模块二值背景镜头 |
| 绘制与资源 | `internal/ui/solar_backdrop.go`、`internal/ui/solar_backdrop_stats.go`、`internal/ui/assets/solar_textures.go`、`internal/ui/assets/assets.go` | 天体投影裁剪、定格帧、资源句柄及生命周期。复用仍合适的地球图和降级资源 |
| 设置兼容 | `internal/ui/page_settings_appearance.go`、`internal/ui/settings_schema.go`、`internal/config/verge/model.go`、`locales/zh-Hans.json`、`locales/en.json` | 收口旧持续自转选项及其 UI 元数据，保留旧配置兼容和减少动态效果 |
| 验收 | `internal/ui/*_test.go`、`internal/ui/assets/*_test.go`、`specs/009-solar-system-backdrop/quickstart.md` | 单元、快照、视图、慢加载与乱序、资源压力、真窗口的前后基线 |

先完成现状基线、资源来源和渲染能力验证。实施按 US1 首页地平线、US2 定格构图、US3 运镜、US4 裁剪和定格、US5 贴图预算推进。渲染侧用单独的测量收尾验证。完整发布包含五个故事。

基线版本通过临时探针采集地球着色入口、背景主动帧请求和首个可交互帧。实现版复用相同的计数定义、设备和操作脚本。普通切页校验 56 个方向，另用已接管首页校验同一组七条路线的 14 个双向机位，矮窗构图单独留档。

底层加载以资源标识去重，窗口和有效转场代次决定能否提交画面。隐藏时停止背景调度和新上传，保留预算内的可复用结果。资源分配前核算在用项和在途峰值，从降分辨率到静态兜底逐级降级，窗口显示、缩放变化或资源腾出空间后再按需恢复。

## 设计交付

- [研究与技术决策](research.md)
- [视图数据与生命周期](data-model.md)
- [页面机位、路线编号及绘制契约](contracts/backdrop-ui.md)
- [验收操作手册](quickstart.md)
