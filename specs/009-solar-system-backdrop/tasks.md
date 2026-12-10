# 开发任务 · MyClash 太阳系背景与地平线动效

**功能编号** 009 · **产品需求** SB-01 至 SB-05  
**输入** [规格](spec.md)、[实施计划](plan.md)、[研究](research.md)、[数据模型](data-model.md)、[运镜及绘制契约](contracts/backdrop-ui.md)、[验收手册](quickstart.md)  
**格式** `- [ ] T编号 [P?] [USn?] 动作及仓库相对路径`。标记 `[P]` 的任务可与同批标记任务并行，先满足依赖条目。

## 阶段 1 · 基线和技术验证

- [ ] T001 [P] 在 `specs/009-solar-system-backdrop/quickstart.md` 记录基线提交、测量脚本与原始数据。先用临时探针在基线的 `internal/ui/earth_globe.go` 记录着色提交和背景主动帧请求，在 `main.go` 与首个可交互窗口帧记录启动时间。采集接管录屏、分页面前景刷新、切页帧耗时、RSS 及发布产物体积。保留计数口径供 T006、T028、T038 复用。
- [X] T002 [P] 为 `internal/ui/assets/` 的共享星空、太阳和新增天体列出素材来源、许可、尺寸与压缩体积，确定各天体可在软件渲染和资源失败时使用的静态构图素材。保留现有地球贴图和地平线基线供比对。
- [ ] T003 [P] 在 `specs/009-solar-system-backdrop/research.md` 记录对 `go.mod` 所锁 mygo 的实机验证。验证 `Canvas.Draw` 后只合成 `Canvas.Bitmap()` 的回调次数和物理缩放，验证源纹理持有、`ReleasePixels` 与三个后端实际 GPU 驻留的差异。若后端清扫延迟突破预算，验证可复用纹理槽，再确定释放做法。使用真实解码尺寸核算 CPU/GPU 和定格帧成本。

## 阶段 2 · 共用底座

- [X] T004 [P] 在 `internal/ui/solar_scene.go` 建立从 `internal/ui/router.go` 八个有效路由到机位和天体的映射，定义共享场景坐标、天体包络与首屏可见资源。太阳无独立路由，土星包络包括星环。
- [X] T005 [P] 在 `internal/ui/solar_camera.go` 建立镜头姿态与转场状态，保存当前连续位置、光轴、运动方向和目标代次。使被替代、被取消和窗口销毁前的代次失去落位资格。
- [X] T006 [P] 在 `internal/ui/solar_backdrop_stats.go` 按 T001 口径增加测试及本地测量计数点。区分候选可见性、实际绘制、背景主动请求、天体着色、新 GPU 上传、在途资源预留及退役，前景重绘和单次定格更新另计。
- [X] T007 [P] 在 `internal/ui/assets/solar_textures.go` 建立资源标识及渲染线程的交接边界。提供可控制完成时序和失败的测试加载入口，暂用现有静态底图做降级，以便后续阶段独立验证。

## 阶段 3 · US1 首页地平线与节点（P1，MVP）

**独立验收** 不依赖行星转场，验证系统代理和 TUN 经确认才进入地平线，撤销最后一个接管才返回待机。首页保留待确认航线预览，节点失败或离场后以已生效节点恢复。对应 FR-001、FR-002、FR-012 及 V01、V09。

- [X] T008 [P] [US1] 在 `internal/ui/earth_globe_test.go`、`internal/ui/earth_geo_test.go` 测试接管待确认、成功、失败、双接管、关闭失败且仍有效及减少动态效果。测试节点待确认预览、确认后的聚焦、失败回退、旧失败晚于新请求和离场期间选择失败。覆盖地理数据缺失和返回时仍待确认。
- [X] T009 [US1] 在 `internal/ui/shell.go` 派生背景已确认接管状态，使用 `Sysproxy.Enabled || Tun.Active`，保留其他 `ProxyTakeoverEnabled()` 调用语义。在 `internal/app/usecase_tun.go`、`internal/app/usecase_tun_test.go` 核对关闭失败回滚分支。若已确认仍在接管，发布保留该事实的快照，验证仅关闭意图变化时地平线不会提前退出。
- [X] T010 [US1] 在 `internal/ui/shell.go`、`internal/ui/earth_globe.go`、`internal/ui/page_home_layout.go` 保留既有 850 ms 接管缓动、正反过渡、地平线构图与首页仪表盘联动。停用背景的持续自转驱动，保留可见节点聚焦帧和按需更新。
- [X] T011 [US1] 在 `internal/ui/earth_geo.go`、`internal/ui/earth_globe.go`、`internal/ui/shell.go` 分离首页当前策略组的待确认航线预览和从快照派生的已生效航线。前景保持即时反馈。确认后可见地球短暂聚焦。失败清理对应预览并恢复已生效航线，旧结果不能覆盖新选择。离场或隐藏后只保存已确认节点，返程按最新有效快照落位。
- [X] T012 [US1] 在 `internal/ui/page_settings_appearance.go`、`internal/ui/settings_schema.go`、`internal/ui/page_settings_appearance_test.go` 移除过时的持续自转入口，验证减少动态效果继续生效。保留 `internal/config/verge/model.go` 已有 YAML 字段的读写兼容，更新因移除入口而实际受影响的文案或生成物。

## 阶段 4 · US2 八页定格构图（P1）

**独立验收** 打开八个有效路由，在 3:2、超宽、最小窗口及独立矮窗检查定格构图与地月例外。可用减少动态效果直接验证各终点。对应 FR-003、FR-004、FR-012 及 V02、V07。

- [X] T013 [P] [US2] 在 `internal/ui/solar_camera_test.go`、`internal/ui/solar_backdrop_test.go` 加入机位测试，并归档原生窗口截图基准，覆盖八页、3:2 定格比例、太阳自身露出量、月球页无地球和地平线例外。用最小高度与大于最小窗口的宽度单验目标高度限幅、安全边距及土星环外包络。
- [X] T014 [P] [US2] 将 T002 通过审查的星空、太阳、六颗非地球行星、月球和对应兜底资源放入 `internal/ui/assets/`，在 `internal/ui/assets/solar_textures.go` 登记按天体读取入口。记录压缩体积和资源许可。
- [X] T015 [US2] 在 `internal/ui/solar_scene.go` 实现八页常规机位和地月构图例外。3:2 时目标居右且球径约窗宽 40%，太阳在左露出自身圆盘直径约 1/5。按可用高度与安全边距适配超宽、矮窗和最小窗口。
- [X] T016 [US2] 在 `internal/ui/solar_backdrop.go`、`internal/ui/shell.go` 绘制共享低亮度星空、太阳一角、可见目标和允许出现的月球。深浅主题及软件兜底保持可读性，前景合成不引入轨道线、路线或机位标记。
- [X] T017 [US2] 在 `specs/009-solar-system-backdrop/quickstart.md` 回填 V02 四档窗口的实测尺寸及截图。单独记录矮窗的高度限幅及星环安全边距，确认地月例外达到原型构图。

## 阶段 5 · US3 28 条双向空间运镜（P1）

**独立验收** 先完成 01、12、07 的双向原型，其余 25 条对照图册验收。验证 56 个基础方向及 14 个首页地平线方向。重定向承接当前机位和运动方向，返程使用最新已确认状态。对应 FR-005 至 FR-007 及 V03、V04。

- [X] T018 [P] [US3] 在 `internal/ui/solar_camera_test.go` 校验唯一的路线对和 56 个基础方向，另对 01–07 各测地平线出发与返回。检查端点、光轴连续性、天体净空与改线姿态，地平线变体不强制经过完整地球机位。
- [X] T019 [US3] 在 `internal/ui/solar_camera.go` 实现 01 近距短弧、12 跨区安全弧、07 地月局部弧的双向原型。按图册分别校准位置与光轴。将通过评审的切页时长、缓动和构图容差记录到 `specs/009-solar-system-backdrop/quickstart.md`。
- [X] T020 [US3] 对照 `specs/009-solar-system-backdrop/references/route-atlas.png` 在 `internal/ui/solar_camera.go` 补齐其余 25 条路线的空间弧和必要姿态关键点。B 类默认不抬升，仅在需要净空时小幅升高。反向沿同一几何逆行，光轴按固定机位独立衔接。
- [X] T021 [US3] 将动态航行接进 `internal/ui/shell.go`、`internal/ui/page_transition.go`，收口 `internal/ui/earth_page_transition.go` 原有的首页/模块二值背景机位。前景跟随最新获准路由，保留 `internal/ui/editor_session.go` 的离页确认和设置返回语义。保持真实空间透视与遮挡，直接运镜至目标。
- [X] T022 [US3] 在 `internal/ui/solar_camera.go`、`internal/ui/shell.go` 处理连点和首页落点改线。离开首页从当时的球体或地平线出发，返回时按最新确认状态和节点确定终点。仅有效代次可落位，减少动态效果直接到站。
- [X] T023 [US3] 在 `internal/ui/page_transition_test.go`、`internal/ui/earth_page_transition_test.go`（如收口则迁移到 `internal/ui/solar_camera_test.go`）验证现有切页入口和离页确认，覆盖连续切页、返程接管确认／撤销／失败及节点变化。将 56 个基础方向和 14 个地平线变体的结果分别归入 `specs/009-solar-system-backdrop/quickstart.md`，沿用同一条路线的编号。

## 阶段 6 · US4 视口裁剪与定格缓存（P1）

**独立验收** 贴图均已可用时验证窗口外天体调用归零，前景持续刷新时定格背景的主动帧请求和天体着色增量均归零。对应 FR-008、FR-009 及 V05。

- [X] T024 [P] [US4] 在 `internal/ui/solar_backdrop_test.go` 编写可见性和背景计数测试，覆盖近裁剪、完全离窗、部分入镜、起点与目标同时入镜、太阳/月球例外、星环包络及日志/流量连续刷新。
- [X] T025 [US4] 在 `internal/ui/solar_backdrop.go` 由当前光轴和窗口计算天体、星环的保守投影边界，在着色前裁剪完全不入镜的候选并计数。已加载纹理的离场天体仍应被裁剪。保留部分入镜和临界边缘的连续性。
- [X] T026 [US4] 在 `internal/ui/solar_backdrop.go` 将定格帧绘制到 T003 验证的独立画布，只在背景版本变化时重新绘制。包括窗口尺寸/物理缩放、主题、渲染设备、路由机位和可见航线状态。前景刷新只合成现有背景。
- [X] T027 [US4] 在 `internal/ui/shell.go`、`internal/ui/earth_globe.go`、`internal/ui/solar_backdrop_stats.go` 收口背景调度。只在动效未结束时请求连续帧，定格后取消该请求。设备切换和尺寸或主题变化允许按需更新，窗口释放时脱钩。区分前景重绘、一次性更新与背景驱动。
- [X] T028 [US4] 在 `specs/009-solar-system-backdrop/quickstart.md` 复跑 T001 的同机测量场景，记录 V05 实机数据。分别验证首页网速、流量和日志页持续刷新时，定格后的主动帧请求和着色增量为 0，完整离窗的天体绘制调用为 0。

## 阶段 7 · US5 按需加载与贴图预算（P1）

**独立验收** 控制加载延时、失败、乱序及同资源重新订阅，核对首页与非首页启动清单。分别验证窗口隐藏／恢复及轻量模式销毁／重建。按设备核对预算满载降级、循环驻留和缓存淘汰。对应 FR-010 至 FR-013 及 V04、V06、V08、V10。

- [X] T029 [P] [US5] 在 `internal/ui/assets/solar_textures_test.go`、`internal/ui/solar_backdrop_test.go` 测试贴图、同资源在途复用、乱序、慢加载、失败与重新加载。用所有在用资源均被固定、无离场项可淘汰的场景验证峰值预算、分配拦截、按级降分辨率和兜底。
- [X] T030 [US5] 在 `internal/ui/assets/solar_textures.go`、`internal/ui/assets/assets.go` 实现异步准备。首屏只加载共享星空和构图可见天体。按资源标识和分辨率合并在途加载，保留当前使用者及其优先级，允许最新目标重新订阅。工作协程解码，主线程交接资源状态与 GPU 操作。
- [X] T031 [US5] 在 `internal/ui/solar_backdrop.go`、`internal/ui/shell.go` 验证窗口生命周期和最新订阅代次后才提交画面与落位。快速选回同一目的地时，已有在途加载可以完成最新请求。慢加载或失败时使用最后可用背景或相应静态兜底，保持前景可操作。
- [X] T032 [US5] 在 `internal/ui/assets/solar_textures.go` 和 `internal/ui/solar_backdrop.go` 为 CPU 解码、GPU 上传和定格画布建立分配前核算。计入当前画面引用、有效转场和全部在途预留。回收离场项仍不足时，先降低候选贴图或新定格帧分辨率，再使用预算内静态兜底。已有在用引用不提前释放，容量恢复后按需重载。
- [X] T033 [US5] 沿 `main.go` 的关闭到托盘、热键和轻量化入口，在 `internal/ui/shell.go`、`internal/ui/solar_backdrop.go` 处理隐藏／恢复与销毁／重建。隐藏时撤销背景帧和旧转场落位资格，停止新上传。已在途 CPU 结果只在预算内缓存。恢复时按最新快照直接定格。销毁时解绑旧窗口回调并释放资源。在 `internal/ui/solar_backdrop_stats.go` 分别记录缓存退出与 GPU 实际驻留。
- [X] T034 [US5] 在 `internal/ui/solar_backdrop_test.go` 覆盖 V04 的同目标快速返回与乱序、V08 的转场中隐藏与恢复，以及轻量模式销毁和重建。注入隐藏期间贴图完成或接管及节点变化，断言无背景新帧或新上传，显示后只采用最新路由和已确认状态。
- [ ] T035 [US5] 执行 V06、V08、V10，在 `specs/009-solar-system-backdrop/quickstart.md` 记录冷启动清单、CPU 缓存和 GPU 实际驻留上限、峰值与稳定值、进程 RSS、超预算分配拦截及淘汰／恢复过程。验证隐藏期间零背景活动和满载降级时画面可用。

## 阶段 8 · 整体验收与质量门禁

- [ ] T036 [P] 执行 `specs/009-solar-system-backdrop/quickstart.md` 的 V01 至 V10，归档 56 个基础方向及 14 个地平线变体、四档窗口、接管和节点失败、隐藏恢复、预算满载及同资源复用的实机证据。
- [ ] T037 [P] 按 `.github/workflows/ci.yml` 和 `docs/03-development-rules.md` 执行格式、竞态、视图、`go vet`、Lint、文档检查及 macOS、Windows、Linux 纯 Go 构建。核对相关生成物和旧配置兼容。
- [ ] T038 使用 T001 的同口径采样汇总 `specs/009-solar-system-backdrop/quickstart.md` 数据。按 `docs/03-development-rules.md` §9 的冷启动到可交互 ≤ 800 ms 验收，同时对照仓库空闲内存、轻量模式、帧耗时和发布体积门禁，以及已记录的 CPU/GPU 资源预算。准备带 SB 编号和验收证据的实现评审。

## 依赖和并行安排

- T001–T003 可并行。T004–T007 在阶段 1 就绪后可并行。
- US1 依赖底座。T008 可与 T009 并行编写测试。T010、T011 在确认状态语义后推进。T012 与 T010 共享外壳和自转字段，执行时顺序合并。
- US2 的 T013 和 T014 可并行，T015 依赖 T004，T016 在构图和素材就绪后接入。
- US3 的 T018 可与定格构图工作并行编写，T019 需路由姿态、US1 首页状态和 US2 机位就绪。T020 至 T023 按顺序完成全部路线及入口回归。
- US4 的 T024 可早于绘制改造编写，T025、T026 在 T003 与 US2 场景就绪后开始。T027 和 T028 需要 US3 运镜可供端到端验证。
- US5 的 T029 与 US4 的 T024 可并行。T030 依赖 T007，T031 依赖 T022，T032–T035 在 US4 定格帧持有边界确定后完成。T034 可与不修改测试文件的后端实现配对推进。
- T036、T037 在五个故事均达成后可并行。T038 汇总两项结果。

## 增量交付

MVP 为 US1，先验证确认态驱动的地平线、节点联动及停止持续自转。第二个增量验证八页定格和 A/B/C 原型，再实现全部路线。最后合入裁剪、静态帧复用和贴图预算，通过实机测量后交付完整功能。
