# Implementation Plan: Skills 同步、安装与可视化管理

**Branch**: 001-sync-manage-skills（Spec Kit 标识，当前无 Git 分支） | **Date**: 2026-12-02 | **Spec**: [spec.md](spec.md)

## Summary

在 Go/MyGo 桌面应用集中管理完整 Skills。用户配置同步根、发现或登记 Agent 目录、查看和编辑 Skills，然后通过目录符号链接分发。同步服务核验内容与链接，记录 MD5 修订和逐目标结果，并恢复中断操作。

## Technical Context

- **Language/Version** Go 1.27+，初始化时固定通过双端构建验证的 MyGo 版本。
- **Primary Dependencies** MyGo 原生 UI，Linux GTK 3。Go 标准库处理文件、JSON 和摘要。Windows 使用系统 cmd.exe 的 mklink。
- **Storage** 用户配置目录存配置，选定同步根存 Skills 与独立管理目录和版本文件。
- **Testing** Go 单元与临时目录集成测试，Windows 与 Linux 真机桌面验收。
- **Target Platform** 首轮验收 Windows 11 amd64 与 Linux amd64 GTK 3。
- **Project Type** 本地桌面应用。
- **Performance Goals** 100 Skills、1000 文件、100 MB 内，搜索筛选 ≤1 秒、完整检查 ≤10 秒。
- **Constraints** 普通用户运行、受限路径核验、逐操作授权，文件操作异步且有逐项结果。
- **Scale/Scope** 当前用户及指定项目，支持多个 Agent 与自定义路径。

## Constitution Check

前置检查与设计复核均通过。原生 UI 和业务使用 Go/MyGo，两端共用流程与验收。扫描限制于已登记目录，写入限制于同步根、用户配置和确认目标。系统授权仅用于需额外权限的操作，拒绝或失败报告路径与结果。Windows 链接使用系统命令，Linux 使用 Go 文件 API，常规流程无 PowerShell 依赖。参见[验证指南](quickstart.md)。

### 权限与恢复设计

按规格中的路径权限表验证读、写、移动、删除和建链。共享授权层为扫描重试、导入、编辑、迁移、安装和删除提供单操作授权。辅助进程独立核验目标与允许的操作，拒绝授权仅终止当前项。

US2 使用基础存储持久化安装记录并支持重启恢复。替换目标前登记操作意图和同父目录备份，核验链接后提交记录。建链或提交失败时恢复原目标，恢复受阻时保留备份和操作记录。US3 在同一版本文件中增加内容摘要、修订和同步时间。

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
  desktop/
  skills/
  agentdirs/
  platform/
```

**Structure Decision** 根目录为 MyGo 入口。desktop 管理界面与任务进度，skills 管理仓库、同步、版本与恢复，agentdirs 解析发现规则，platform 提供平台文件和授权操作。测试与各包同目录。

实施顺序为桌面骨架和隔离夹具、目录发现与导入、安装和卸载、摘要与恢复、编辑及迁移，最后完成双端发布验收。导入与搜索覆盖 FR-001–005，分发覆盖 FR-006–008 与 FR-013–015，记录、同步与恢复覆盖 FR-009–012、FR-016。

## Complexity Tracking

章程无需例外。

