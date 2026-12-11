# Tasks: Skills 同步、安装与可视化管理

依据 [规格](spec.md)、[实施计划](plan.md)、[研究](research.md)、[数据模型](data-model.md)、[交互契约](contracts/desktop.md)及[验收指南](quickstart.md)。路径相对于仓库根。`[P]` 标明可与同阶段标记项并行的任务，须先满足下述依赖。

## Phase 1 — Setup

建立可启动的原生桌面应用。

- [X] T001 固定 Go 1.27+ 与可双端构建的 MyGo 工具和依赖版本于 `go.mod`
- [X] T002 接入普通用户运行的 MyGo 原生窗口和启动入口于 `main.go`、`mygo.json`

## Phase 2 — Foundational

建立共享模型、路径边界和写入协调。

- [X] T003 定义配置、目录、Skill、摘要、安装及操作模型于 `internal/skills/model.go`，按数据模型实现作用域、稳定 ID、必含有效 SKILL.md、内容修订与目标状态约束
- [X] T004 [P] 实现解析真实路径、禁止根重叠、写前复核、拒绝越界和特殊文件于 `internal/platform/paths.go`
- [X] T005 实现单实例写锁、操作意图、同目录临时文件发布及恢复基线于 `internal/skills/store.go`，验证记录格式、身份和路径
- [X] T006 [P] 实现后台进度及逐目标错误展示框架于 `internal/desktop/operations.go`，统一成功、权限不足、取消、冲突和失败状态
- [X] T007 实现共享授权入口于 `internal/platform/authorization.go`，覆盖扫描主动重试、导入、编辑、迁移、建链及删除；展示目标和预期操作，取消仅终止当前项，辅助进程重新验证路径和操作

## Phase 3 — User Story 1 - 发现与集中管理 (P1)

扫描、导入及查询本地 Skills。

**独立验收** 扫描两个 Agent 和一个项目，导入同名变体并检索正文与附件。

- [X] T008 [P] [US1] 参照 PromptHub agent-definitions 建立 Windows/Linux 内置规则、环境覆盖及共享根去重于 `internal/agentdirs/registry.go`
- [X] T009 [P] [US1] 实现同步根、Agent 自定义路径及多项目配置持久化于 `internal/skills/config.go`，路径绝对化且安装目标与同步根不得重叠
- [X] T010 [US1] 实现用户级和项目级扫描于 `internal/agentdirs/discovery.go`，标识只读、不可访问、断链与来源
- [X] T011 [US1] 实现完整 Skill 导入及同名保留、改名、确认替换于 `internal/skills/import.go`，保留正文和附件并拒绝越界及不完整导入
- [X] T012 [US1] 接入目录设置、来源选择、搜索筛选和详情于 `internal/desktop/library.go`

## Phase 4 — User Story 2 - 链接安装与卸载 (P1)

按 Agent 和作用域分发完整 Skill。

**独立验收** 使用夹具将一个 Skill 安装到两个用户级目标和两个项目目标，核验冲突、替换失败恢复、重试及重启后的单目标卸载。

- [X] T013 [P] [US2] 实现固定 mklink /D 调用、路径安全传递、链接核验、按操作请求系统授权于 `internal/platform/links_windows.go`
- [X] T014 [P] [US2] 实现目录软链接、链接核验及适用的单操作授权于 `internal/platform/links_linux.go`
- [X] T015 [US2] 实现安装目标去重、健康与断链识别、确认替换、幂等安装、受管卸载及逐项恢复于 `internal/skills/install.go`，归属须同时核对记录和现场；在基础存储中持久化目标路径、预期链接指向及最后结果并支持重启恢复；同父目录备份原目标后再建链，建链或提交失败时恢复，恢复受阻时显示备份路径
- [X] T016 [US2] 接入批量选择、最终路径预览、权限结果与重试于 `internal/desktop/install.go`

## Phase 5 — User Story 3 - 变更检测与同步版本 (P1)

自动检查并持久化同步结果。

**独立验收** 修改正文、附件及路径后同步并重启，验证摘要、修订、目标结果及重复运行。

- [X] T017 [P] [US3] 实现普通文件 MD5 与按相对路径排序且有边界的整体 MD5 于 `internal/skills/digest.go`，保留文件名大小写，排除独立管理目录
- [X] T018 [P] [US3] 在 US2 已持久化的安装记录上增加 MD5、内容修订、同步时间和损坏记录重建于 `internal/skills/versions.go`，首次确认计为修订 1，内容变化才递增，目标状态独立保存
- [X] T019 [US3] 实现操作前后核验、同步及中断恢复于 `internal/skills/sync.go`，所选目标均成功且记录已发布才推进完整同步时间
- [X] T020 [US3] 接入启动检查、手动检查、同步、逐项进度与重试于 `internal/desktop/sync.go`

## Phase 6 — User Story 4 - 编辑与删除 (P2)

从桌面维护受管 Skills。

**独立验收** 使用已有库和链接夹具完成新建、编辑、改名、迁移及删除，检查外部副本和恢复状态。

- [X] T021 [P] [US4] 实现创建、文本编辑、附属文件管理及编辑时版本冲突于 `internal/skills/edit.go`
- [X] T022 [P] [US4] 实现预览同步根迁移、重新绑定并核验目标于 `internal/skills/migrate.go`，失败时保留旧根和恢复记录
- [X] T023 [US4] 实现改名保留 ID、删除先解除受管链接、失败时保留源于 `internal/skills/lifecycle.go`
- [X] T024 [US4] 接入编辑、附件操作、影响预览、确认和恢复入口于 `internal/desktop/edit.go`

## Phase 7 — Polish & Cross-Cutting Concerns

双平台验证与交付。

- [X] T025 按 `specs/001-sync-manage-skills/quickstart.md` 在 Windows 与 Linux 执行 Go 检查、MyGo 构建和端到端验收，记录授权拒绝、替换回滚、重启后卸载、断链、中断恢复及固定夹具性能实测于 `specs/001-sync-manage-skills/quickstart.md`

## Dependencies & Execution Order

T001 → T002 → 基础阶段。基础阶段先完成 T003，T004 与 T006 并行，T005 与 T007 在 T004 路径层完成后接入。全部基础任务完成后进入用户故事。

```mermaid
flowchart LR
  Setup --> Foundation
  Foundation --> US1
  US1 --> US2
  US2 --> US3
  US3 --> US4
  US4 --> Acceptance
```

安装使用 US1 的库和目标配置，变更同步使用 US2 的链接核验，编辑流程复用 US3 的版本基线和恢复能力。各故事通过独立夹具验证，无需重复前序故事的界面操作。

## Parallel Examples

- US1 并行实现 T008 的发现规则与 T009 的持久化配置，随后接入扫描与界面。
- US2 并行实现 T013 和 T014 的平台适配，随后接入安装服务。
- US3 并行实现 T017 的摘要规则与 T018 的记录读写，两者以基础模型为契约，再接入同步。
- US4 并行实现 T021 的编辑与 T022 的迁移，两者复用已完成的基础存储和安装接口。

## Implementation Strategy

基础设施和 US1 构成首个可演示版本，可验证发现、导入与查询。首个可用同步版本再交付 US2 和 US3，完成两种作用域的安装和版本追踪。US4 完成维护流程，最后运行双端验收。

规格覆盖分工为 US1 对应 FR-001–005 的发现与读取部分，US2 对应 FR-006–008、FR-013–015 的安装部分，US3 对应 FR-009–012、FR-016，US4 补齐 FR-003、FR-005、FR-013 的迁移、编辑与删除。
