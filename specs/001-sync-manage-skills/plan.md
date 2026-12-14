# Implementation Plan: Skills 同步、安装与可视化管理

**Branch**: `main`（Feature `001-sync-manage-skills`） | **Date**: 2026-12-12 | **Spec**: [spec.md](spec.md)

## Summary

在 Go/MyGo 桌面应用中以用户指定的本地源文件夹作为唯一 Skills 来源，提供目录同步资格管理、统一勾选分发、手动 MD5 版本核验、源目录整项增删自动监听、无界面启动与后台 15 分钟本地定时同步，以及 Git/SVN 源仓库类型自动识别、可配置周期的后台只读远端检查、远端变化提示图标和仅用户点击“更新”按钮后触发的手动拉取更新。

## Technical Context

- **Language/Version**: Go 1.27.4，固定 `github.com/egoist/mygo v0.11.1`。
- **Primary Dependencies**: MyGo 原生 UI（Linux GTK 3）、Go 标准库（文件、JSON、MD5、`os/exec`、`context`）、Windows `cmd.exe`（`mklink /D`）、本机 `git` / `svn` 客户端（仅用于 Git/SVN 源仓库检测、只读状态检查和手动更新）。
- **Storage**: 应用配置目录（Windows `%APPDATA%\skills-hub`，Linux `${XDG_CONFIG_HOME:-$HOME/.config}/skills-hub`）按源隔离保存应用配置、源配置、远端检查间隔与状态、源清单快照、版本记录与恢复记录；源文件夹仅存放 Skill 内容本身，避免污染 Git/SVN 工作区。
- **Testing**: Go 单元与临时目录集成测试（含本地 Git bare 远端与 SVN `file://` 远端夹具）、Windows 11 amd64 与 Linux amd64 GTK 3 真机桌面及 `--headless` 验收。
- **Target Platform**: Windows 11 amd64 与 Linux amd64 GTK 3。
- **Project Type**: 本地桌面应用（支持 `--headless` 无界面启动与关闭窗口最小化后台运行）。
- **Performance Goals**: 100 Skills、1000 文件、≤100 MB 本地集内，搜索筛选 ≤1 秒、完整变更检查 ≤10 秒。
- **Constraints**: 普通用户运行、受限路径核验与单项系统授权、目标冲突零覆盖、只读远端检查零本地修改、仅点击“更新”按钮后拉取、所有外部命令独立参数传参并设超时。
- **Scale/Scope**: 当前用户及指定项目，支持多个 Agent 用户级目录、项目级目录及自定义目标路径。

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Go 与 MyGo**: 通过。桌面端、后台调度、源监听与 Git/SVN 命令适配全部采用 Go，原生界面采用 MyGo v0.11.1。
- **II. Windows 与 Linux 支持**: 通过。通用功能双端一致；Windows `mklink /D` 与 UAC、Linux `os.Symlink` 与授权提示、以及双端 `git`/`svn` 工具缺失提示均在规格与契约中明确定义。
- **III. 最小权限**: 通过。默认普通用户运行，仅在受保护路径操作时按单项请求授权；无界面期间需授权操作记为待处理，不静默提权；Git/SVN 命令以当前普通用户凭证执行。
- **IV. 系统盘读写**: 通过。配置与版本记录写入应用配置目录，Skill 写入与远端更新限定在已核验源文件夹，目标侧仅在空闲路径建链或移除可核验受管链接，目标冲突保留原内容。
- **V. PowerShell 调用**: 通过。常规链接、监听、定时同步及 Git/SVN 命令均不依赖 PowerShell；若特定平台扩展调用 PowerShell，须按独立参数传参并分别报告运行时缺失、策略阻止、权限不足与命令失败。

**Post-Design Re-check**: Phase 1 数据模型、桌面交互契约与双平台验证指南均满足上述五项原则，无章程例外。

## Project Structure

### Documentation (this feature)

- [规格](spec.md)
- [技术研究](research.md)
- [数据模型](data-model.md)
- [桌面交互契约](contracts/desktop.md)
- [验收指南](quickstart.md)

### Source Code (repository root)

```text
main.go
go.mod
mygo.json
internal/
  desktop/        # MyGo 界面、源与远端状态栏（提示图标/更新按钮/间隔设置）、后台托盘与 --headless 入口
  skills/         # 源仓库管理、统一勾选、目录资格、MD5 版本、源监听、本地 15 分钟定时同步与写入协调器
  vcs/            # Git/SVN/普通目录识别、只读远端定时检查命令、手动安全更新与错误分类
  agentdirs/      # 内置 Agent 目录规则与目标路径解析（仅用于统一目标设置，不扫描已有安装）
  platform/       # Windows mklink / Linux symlink、路径边界校验、原子发布与单项系统授权
```

**Structure Decision**: 在现有 `internal/` 结构基础上新增专注版本控制适配的 `internal/vcs` 包，隔离 `git`/`svn` 命令调用、超时控制与错误分类；`internal/skills` 负责源监听、本地定时同步、远端状态调度协调及写入串行化；`internal/desktop` 负责主窗口最小化后台、无界面模式启动及远端提示图标/更新按钮交互。测试与各包同目录。

## Implementation Phases

1. **配置与源边界重构（US1, US2 / FR-001–008, FR-021）**：将版本与管理记录迁至应用配置目录按源隔离；移除对目标目录已有安装的扫描与导入；实现按源保存的目录同步资格与统一 Skill 勾选分发及冲突保护。
2. **版本核验与维护（US3, US4 / FR-009–016）**：完善 MD5 变更检查、手动同步、应用内新建/编辑/改名/删除及受管链接归属核验（含断链清理）。
3. **源目录监听与后台定时同步（US5, US6 / FR-017–020, FR-022–024）**：实现整项 Skill 增删监听、离线清单补做、写入协调器、`--headless` 无界面启动、关闭主窗口最小化后台及 15 分钟本地定时同步。
4. **Git/SVN 检测、只读远端检查与手动更新（US7 / FR-025–029）**：在 `internal/vcs` 实现仓库类型检测、可配置间隔（默认 15 分钟）后台只读远端状态检查、错误分类与手动安全更新；在 `internal/desktop` 接入提示图标、状态详情、间隔配置与“更新”按钮，并与源监听串行协调。
5. **双平台验收（SC-001–SC-012）**：在 Windows 11 amd64 与 Linux amd64 GTK 3 按 [验收指南](quickstart.md) 完成自动化测试、性能夹具与真机/无界面验收。

## Complexity Tracking

章程无需例外。
