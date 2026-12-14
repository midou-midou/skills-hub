# Tasks: Skills 同步、安装与可视化管理

**Input**: Design documents from `specs/001-sync-manage-skills/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md), [contracts/desktop.md](contracts/desktop.md), [quickstart.md](quickstart.md)

## Format: `[ID] [P?] [Story] Description`

- **[P]**: 可与同阶段其他 `[P]` 任务并行（不同文件、无未完成前置依赖）
- **[Story]**: 所属用户故事标签（`[US1]`–`[US7]`），仅用于用户故事阶段
- 所有路径均相对于仓库根目录

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: 确认 Go/MyGo 工具链与新增包骨架就绪

- [X] T001 确认 Go 1.27.4 与 `github.com/egoist/mygo v0.11.1` 双端依赖配置于 `go.mod` 与 `mygo.json`
- [X] T002 [P] 创建版本控制适配包骨架及错误类型定义于 `internal/vcs/types.go`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: 建立按源隔离的持久化模型、路径边界校验、写入协调器与统一结果模型，完成后方可展开各用户故事

- [X] T003 更新核心实体模型于 `internal/skills/model.go`，定义 `AppConfig`、`SourceProfile`（含 `repo_type` 枚举 `git`/`svn`/`plain`、`repo_root`、`remote_check_interval_minutes` 默认 `15` 且最小 `1`、`selected_skill_ids`、`eligible_target_ids`、`last_skill_manifest`）、`RemoteRepoStatus`（含 `not_applicable`/`up_to_date`/`updates_available`/`checking`/`updating`/`error` 与提示图标标记）、`SyncTarget`（含 `eligible`/`revoked` 资格状态）、`VersionRecord`、`ManagedLink` 与 `OperationRecord`
- [X] T004 [P] 强化路径解析与边界校验于 `internal/platform/paths.go`，确保源路径与所有分发目标绝对化且禁止相同或互相嵌套、拒绝路径穿越与越界链接
- [X] T005 将配置、源清单快照、版本记录与远端状态缓存迁移至源外应用配置目录（Windows `%APPDATA%\skills-hub`、Linux `${XDG_CONFIG_HOME:-$HOME/.config}/skills-hub`）按源隔离存储，并实现单实例写入协调器与同目录临时文件原子发布于 `internal/skills/store.go`
- [X] T006 [P] 扩展统一操作结果与错误分类框架于 `internal/desktop/operations.go`，支持本地同步结果（`success`/`already_synced`/`conflict`/`broken_link`/`permission_denied`/`auth_pending`/`auth_canceled`/`source_unavailable`/`record_write_failed`）及远端结果（`not_applicable`/`up_to_date`/`updates_available`/`tool_missing`/`no_remote`/`network_or_timeout`/`auth_failed`/`local_conflict`/`command_failed`）
- [X] T007 [P] 调整共享单项授权入口于 `internal/platform/authorization.go`，支持无界面运行期间将需额外权限的操作记录为 `auth_pending`，前台重试时按单项请求授权且取消仅终止当前项

**Checkpoint**: 基础设施与数据边界就绪，各用户故事可按优先级增量实现。

---

## Phase 3: User Story 1 - 管理指定源文件夹中的 Skills (Priority: P1) 🎯 MVP

**Goal**: 将技能库严格限定于当前指定源文件夹，支持查看、搜索与切换源，彻底排除用户级与项目级目录中的已有独立安装。

**Independent Test**: 准备两个可用源文件夹，并在用户级和项目级目录各放置同名与不同名的已有 Skill；验证未指定源为空、指定源后仅列出源内有效项、重启恢复及切换源不引入或修改源外安装。

- [X] T008 [P] [US1] 更新按源保存的配置持久化逻辑于 `internal/skills/config.go`，支持未指定源初始态、活动源切换保留旧源配置及源路径不可用时回退原配置
- [X] T009 [P] [US1] 收缩 `internal/agentdirs/discovery.go` 与 `internal/agentdirs/registry.go`，仅保留内置 Agent 目录路径解析与共享根去重，移除对用户级与项目级目录已有 Skills 的扫描与导入
- [X] T010 [US1] 实现仅面向当前源文件夹的 Skill 发现与校验（必含有效 `SKILL.md`、名称冲突与源外链接跳过并报告路径）于 `internal/skills/validate.go` 与 `internal/skills/service.go`
- [X] T011 [US1] 更新技能库列表、空源提示、搜索与详情视图于 `internal/desktop/library.go`，仅展示当前源有效 Skills 的相对路径、正文与附属文件

**Checkpoint**: User Story 1 可独立运行并验收 SC-001（查询/切换部分）与 SC-007。

---

## Phase 4: User Story 2 - 勾选要同步的源 Skills (Priority: P1)

**Goal**: 提供按源保存的目录同步资格管理与统一 Skill 勾选分发，支持冲突保护与可核验受管链接清理。

**Independent Test**: 配置两个用户级与两个项目级目录并授予资格，勾选一个 Skill 验证四目标建链、同名独立安装冲突保留、取消勾选清理、以及撤销旧目录资格并授予新目录资格的链接结算。

- [X] T012 [P] [US2] 核验并完善 Windows `cmd.exe` 固定 `mklink /D` 建链、真实指向核验与断链归属检查于 `internal/platform/links_windows.go`
- [X] T013 [P] [US2] 核验并完善 Linux `os.Symlink` 建链、真实指向核验与断链归属检查于 `internal/platform/links_unix.go`
- [X] T014 [US2] 重构目录同步资格授予/撤销/更换与统一勾选分发服务于 `internal/skills/install.go`，分发前严格检查空闲路径（已占用且无本应用可核验记录时报 `conflict` 并保留原内容，禁止覆盖或备份替换），支持重启恢复与失败重试
- [X] T015 [US2] 更新目录同步资格设置页于 `internal/desktop/settings.go`，支持查看、授予、撤销与更换目标目录并预览受影响路径
- [X] T016 [US2] 更新统一勾选同步视图于 `internal/desktop/install.go`，移除逐 Skill 选择目录交互，展示只读目标列表、逐目标核验结果与失败重试入口

**Checkpoint**: User Story 2 可独立验收 SC-002、SC-006 与 SC-009。

---

## Phase 5: User Story 3 - 检测变更并同步版本 (Priority: P1)

**Goal**: 通过手动检查识别正文及附属文件的内容与相对路径变更（MD5），更新修订号并核验所有受管链接。

**Independent Test**: 修改正文、二进制附件并新增/删除/重命名文件，验证手动检查 100% 识别变更（仅修改时间无误报）、不触发自动分发、同步后修订号递增且重启可恢复。

- [X] T017 [P] [US3] 核验普通文件 MD5 与按 UTF-8 相对路径排序的整体 MD5 计算逻辑于 `internal/skills/digest.go`，确保忽略文件时间变化且排除非普通文件
- [X] T018 [P] [US3] 更新源外版本文件读写与损坏重建逻辑于 `internal/skills/versions.go`，区分内容修订号与逐目标同步状态，重建时保留无法核验归属的外部链接
- [X] T019 [US3] 实现手动变更检查、内容同步前后一致性复核与中断恢复于 `internal/skills/sync.go`
- [X] T020 [US3] 更新手动检查、版本摘要展示、逐目标结果与重试入口于 `internal/desktop/sync.go`

**Checkpoint**: User Story 3 可独立验收 SC-003 与 SC-004。

---

## Phase 6: User Story 5 - 自动同步源中新增和删除的 Skills (Priority: P1)

**Goal**: 仅监听当前源中整项 Skill 的新增与删除（新增默认未勾选、删除自动清理受管链接），并在重启或切源时按上次清单补做离线变动。

**Independent Test**: 在运行期间与退出期间分别新增和删除源 Skill，验证新增项默认未勾选、勾选后分发到全部具备资格目标、删除项清理受管链接（含断链）、正文/附件编辑不触发自动分发。

- [X] T021 [US5] 实现当前源整项 Skill 新增/删除监听、防抖校验、源根目录可访问性守卫及与写入协调器的串行协调于 `internal/skills/watcher.go`
- [X] T022 [US5] 实现启动与切源时的离线源清单比对补做（显示未勾选新增项、恢复已保存勾选并清理已删除项的可核验受管链接）于 `internal/skills/service.go`
- [X] T023 [US5] 在技能库与同步状态界面接入监听事件实时刷新与删除清理结果展示于 `internal/desktop/app.go` 与 `internal/desktop/library.go`

**Checkpoint**: User Story 5 可独立验收 SC-008。

---

## Phase 7: User Story 6 - 在后台定时同步 (Priority: P1)

**Goal**: 支持 `--headless` 无界面启动、主窗口关闭最小化到后台、15 分钟本地定时同步及明确退出停止全部后台任务。

**Independent Test**: 分别在关闭主窗口后与 `--headless` 启动后移除一个已勾选 Skill 的受管链接，验证下一轮定时同步补建链接、重新打开窗口可查看最近同步结果、明确退出后停止定时任务。

- [X] T024 [US6] 实现 15 分钟本地定时同步调度器（重叠请求合并、无源或无具备资格目录时跳过、记录最近一次同步时间与逐目标结果）于 `internal/skills/scheduler.go`
- [X] T025 [US6] 接入 `--headless` 启动参数解析、关闭主窗口最小化到后台、系统托盘/应用入口重新打开主窗口与明确退出释放监听和全部定时任务于 `main.go` 与 `internal/desktop/app.go`
- [X] T026 [US6] 在界面展示最近一次后台定时同步时间、逐目标结果及无界面期间记录的 `auth_pending` 待授权重试入口于 `internal/desktop/sync.go`

**Checkpoint**: User Story 6 可独立验收 SC-010。

---

## Phase 8: User Story 7 - 识别源仓库类型并手动更新远端变化 (Priority: P1)

**Goal**: 自动识别源仓库为 Git、SVN 或普通本地目录，按可配置周期（默认 15 分钟，后台持续运行）执行只读远端检查并显示提示图标，仅在用户点击“更新”按钮后拉取更新。

**Independent Test**: 分别使用本地 Git bare 远端、SVN `file://` 远端与普通本地目录，验证类型识别 100% 准确、自定义周期前台/后台/`--headless` 只读检查触发提示图标且本地零改动、点击“更新”后拉取并结算新增/删除/修改，以及工具缺失/断网/超时/认证失败/本地冲突的错误分类。

- [X] T027 [P] [US7] 实现源仓库类型就近识别（检测 `.git`/`.svn` 并结合 `git rev-parse --show-toplevel` / `svn info --show-item wc-root` 识别 `git`/`svn`/`plain` 与歧义提示）于 `internal/vcs/detect.go`
- [X] T028 [P] [US7] 实现只读远端状态检查命令（Git `rev-parse @{u}` + `ls-remote`、SVN `status -u --xml --non-interactive`）、独立参数调用、30 秒超时控制与错误分类于 `internal/vcs/status.go`
- [X] T029 [P] [US7] 实现手动安全更新命令（更新前本地冲突/锁定检查、Git `pull --ff-only`、SVN `update --non-interactive --accept postpone`、120 秒超时与冲突保护）于 `internal/vcs/update.go`
- [X] T030 [US7] 在后台调度器中集成按源可配置间隔（默认 15 分钟、最小 1 分钟、切源取消旧源在途结果、后台与 `--headless` 持续只读检查）的远端状态定时检查与手动更新协调（更新期间暂停源监听，完成后统一刷新源清单）于 `internal/skills/remote.go` 与 `internal/skills/scheduler.go`
- [X] T031 [US7] 在桌面端接入仓库类型标签、远端变化提示图标、最近检查时间与错误状态展示、远端检查间隔配置校验（正整数且 ≥1 分钟）、“立即检查”与“更新”按钮于 `internal/desktop/app.go`、`internal/desktop/settings.go` 与 `internal/desktop/icons.go`

**Checkpoint**: User Story 7 可独立验收 SC-011 与 SC-012。

---

## Phase 9: User Story 4 - 编辑和删除 Skills (Priority: P2)

**Goal**: 支持在桌面端新建、编辑、重命名和删除当前源中的 Skills，并提供并发编辑冲突提示与删除/改名影响预览。

**Independent Test**: 新建、编辑、重命名并删除一个已勾选 Skill，验证内容、并发冲突提示、改名保留稳定 ID 与勾选状态、以及删除前预览与受管链接清理。

- [X] T032 [P] [US4] 更新新建、文本编辑、二进制附件管理与保存时并发版本冲突检测于 `internal/skills/edit.go`
- [X] T033 [P] [US4] 更新重命名（保留稳定 ID 与勾选状态、重绑定受管链接）与删除（先清理可核验受管链接、失败保留源与重试记录）于 `internal/skills/lifecycle.go`
- [X] T034 [US4] 更新编辑、附件管理、改名/删除影响预览与确认对话框于 `internal/desktop/edit.go`

**Checkpoint**: User Story 4 可独立验收。

---

## Phase 10: Polish & Cross-Cutting Concerns

**Purpose**: 清理遗留代码、补齐跨故事自动化测试与双平台发布验收

- [X] T035 [P] 清理与旧版“扫描导入/同步根迁移”冲突的遗留逻辑与测试夹具于 `internal/skills/backup.go` 与 `internal/skills/acceptance_test.go`
- [X] T036 [P] 补充 Git bare 远端与 SVN `file://` 远端集成测试（覆盖类型识别、只读定时检查、点击更新拉取、离线/工具缺失/本地冲突保护）于 `internal/vcs/vcs_test.go` 与 `internal/skills/remote_test.go`
- [ ] T037 按 `specs/001-sync-manage-skills/quickstart.md` 在 Windows 11 amd64 与 Linux amd64 GTK 3 执行 `go vet ./...`、`go test ./...`、`go tool mygo build`、100 Skills 性能夹具与双端真机/`--headless` 验收，并记录实测结果于 `specs/001-sync-manage-skills/quickstart.md`

---

## Dependencies & Execution Order

### Phase Dependencies

```mermaid
flowchart LR
  Setup["Phase 1: Setup"] --> Foundation["Phase 2: Foundational"]
  Foundation --> US1["Phase 3: US1 (P1)"]
  US1 --> US2["Phase 4: US2 (P1)"]
  US2 --> US3["Phase 5: US3 (P1)"]
  US2 --> US5["Phase 6: US5 (P1)"]
  US5 --> US6["Phase 7: US6 (P1)"]
  US5 --> US7["Phase 8: US7 (P1)"]
  US3 --> US4["Phase 9: US4 (P2)"]
  US6 --> Polish["Phase 10: Polish"]
  US7 --> Polish
  US4 --> Polish
```

- **Setup (Phase 1)** → **Foundational (Phase 2)** 阻塞所有用户故事。
- **US1** 提供源边界与源配置基础，**US2** 在其上建立目录资格与统一勾选分发。
- **US3** 与 **US5** 可在 **US2** 完成后并行推进；**US6**（后台定时同步）与 **US7**（Git/SVN 远端检查与手动更新）共享调度器与后台生命周期，可在 **US5** 完成后并行推进；**US4** 复用 **US3** 的版本基线。

### Parallel Opportunities

- **Phase 2**: `T004`（路径边界）、`T006`（统一结果模型）、`T007`（单项授权）可并行。
- **Phase 3 (US1)**: `T008`（按源配置）与 `T009`（目录规则收缩）可并行。
- **Phase 4 (US2)**: `T012`（Windows 链接）与 `T013`（Linux 链接）可并行。
- **Phase 5 (US3)**: `T017`（MD5 摘要）与 `T018`（源外版本文件）可并行。
- **Phase 8 (US7)**: `T027`（类型检测）、`T028`（只读状态检查）与 `T029`（手动安全更新）在 `internal/vcs/` 下完全独立，可并行实现后再由 `T030`/`T031` 集成。
- **Phase 9 (US4)**: `T032`（编辑与附件）与 `T033`（改名与删除）可并行。
- **Phase 10**: `T035` 与 `T036` 可并行，随后执行 `T037` 双平台验收。

## Implementation Strategy

- **MVP 范围**: Phase 1 + Phase 2 + Phase 3（User Story 1），交付干净的本地源文件夹管理与源外独立安装严格隔离。
- **核心同步增量**: Phase 4（US2）+ Phase 5（US3）+ Phase 6（US5），交付目录同步资格、统一勾选、MD5 版本核验与整项 Skill 自动监听。
- **后台与远端协作增量**: Phase 7（US6）+ Phase 8（US7），交付 `--headless`/后台定时同步、Git/SVN 自动识别、可配置周期只读远端检查、提示图标与手动点击更新。
- **日常维护与验收**: Phase 9（US4）+ Phase 10（Polish），补齐应用内增删改查并完成双平台验收。
