# 技术研究

## 桌面运行时

**Decision** 采用 MyGo 原生 UI。首轮 Windows 11 amd64、Linux amd64 GTK 3 为验收环境，应用初始化时锁定依赖版本。

**Rationale** MyGo 文档明确原生项目采用 Go，Linux 使用 GTK 3。后台扫描与批量操作通过进度事件更新界面。[MyGo 入门](https://mygo.run/docs/getting-started)

**Alternatives considered** MyGo WebView 会增加前端工具及平台运行时依赖。

## Agent 目录与 PromptHub

**Decision** 内置可核实的 Agent 路径规则，保留用户级和项目级区分，并允许登记任意 Agent 的实际目录。扫描限定当前用户规则及选定项目和自定义目录，展示只读、内置和无法访问状态。

**Rationale** 本地 PromptHub 的 skill-installer-agent-discovery.ts 按平台枚举扫描根并保留只读发现。skill-repo-sync.ts 比较正文、元数据、目录指纹。skill-platform-symlink-reconciliation.ts 校验安装记录和链接归属后修复。上述文件位于 PromptHub 的 apps/desktop/src/main/services/。

**Alternatives considered** 全盘递归扫描会扩大访问范围且难以判定目录属于哪个 Agent。

## 目录链接与权限

**Decision** Windows 使用系统 cmd.exe 固定调用 mklink /D，Linux 用 os.Symlink。Windows 只允许经过验证且能安全传递给 cmd 的绝对路径，路径展开或解析存在歧义时报告具体路径。对空格、中文和命令元字符做平台测试。安装后读取链接并核验解析目标。Windows 需要时用 UAC 启动限定单项操作的辅助进程。Linux 在系统具备合适授权机制时使用受限辅助进程，否则指明所缺权限并允许用户修正后重试。

**Rationale** 真实目录符号链接覆盖整个 Skill，保留正文和附件的共享更新。[Microsoft mklink 文档](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/mklink)

**Alternatives considered** Windows junction 和独立副本改变安装语义。PowerShell 并非 mklink 的运行依赖。

## 内容版本和恢复

**Decision** 对普通文件计算 MD5，对按 UTF-8 相对路径排序、以长度界定边界的路径与文件 MD5 序列再计算整体 MD5。统一路径分隔符，保留名称大小写并验证目标平台冲突。版本文件写入同目录临时文件后由平台适配层发布，保留可恢复基线和待处理操作。单实例写锁与操作前复核减少并发冲突。

**Rationale** 摘要可识别内容及路径变化，记录能区分内容版本与链接结果。发布前后复核避免把并发编辑记为已同步。

**Alternatives considered** 修改时间无法可靠判断内容变化。仅记录 SKILL.md 摘要会遗漏附件。

## 文件边界

**Decision** 导入仅复制经过核验的普通文件与目录。对于有效且解析到扫描范围内的 Skill 根链接，显示来源并在用户确认后扫描目标。Skill 内部链接及特殊文件报告并阻止不完整导入。写入前再次检查实际路径及目标归属，受保护目标操作由辅助进程独立验证。

**Rationale** Agent 链接可被发现，分发范围仍限定在用户确认的目录内。移动同步根时保留旧根，直到新链接和版本记录均通过核验。

**Alternatives considered** 无条件跟随链接会跨越已选边界。


### 目录规则初始化

PromptHub 的 packages/shared/tests/agent-platform-definitions.test.ts 覆盖 Claude 的 CLAUDE_CONFIG_DIR、Codex 的 CODEX_HOME 及 Windows Codex 默认用户目录。以这些定义和测试为内置清单起点。优先使用有效的 Agent 专属覆盖路径，再检查平台默认路径。项目级规则按 Agent 明确登记，未知规则要求用户选定实际目录。验收覆盖共享目录去重，以及自动发现缺失时通过自定义目录继续安装。
