package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"skills-hub/internal/skills"
)

// Progress is the single running task shown in the top bar.
type Progress struct {
	Running bool
	Title   string
	Message string
	Done    int
	Total   int
}

func (p Progress) Text() string {
	text := p.Title
	if p.Total > 0 {
		text = fmt.Sprintf("%s %d/%d", text, p.Done, p.Total)
	}
	if p.Message != "" {
		text += " · " + p.Message
	}
	return text
}

// summarize counts completed and failed results.
func summarize(results []skills.Result) string {
	if len(results) == 0 {
		return "没有结果"
	}
	ok, failed := 0, 0
	for _, result := range results {
		if result.Status.Success() {
			ok++
		} else {
			failed++
		}
	}
	return fmt.Sprintf("成功 %d · 失败 %d", ok, failed)
}

// statusText is the localized label of one result status.
func statusText(status skills.Status) string {
	switch status {
	case skills.StatusOK:
		return "成功"
	case skills.StatusUnchanged:
		return "无变化"
	case skills.StatusPermissionDenied:
		return "权限不足"
	case skills.StatusAuthorizationPending:
		return "待授权"
	case skills.StatusAuthorizationCancel:
		return "已取消授权"
	case skills.StatusConflict:
		return "冲突"
	case skills.StatusBrokenLink:
		return "断链"
	case skills.StatusSourceUnavailable:
		return "源不可用"
	case skills.StatusRecordFailure:
		return "记录写入失败"
	case skills.StatusNeedsRecovery:
		return "待恢复"
	case skills.StatusRetry:
		return "待重试"
	default:
		return "失败"
	}
}

func statusBadgeVariant(status skills.Status) string {
	if status.Success() {
		return "success"
	}
	switch status {
	case skills.StatusConflict, skills.StatusPermissionDenied, skills.StatusAuthorizationPending, skills.StatusAuthorizationCancel, skills.StatusNeedsRecovery:
		return "warning"
	case skills.StatusRetry:
		return "info"
	default:
		return "danger"
	}
}

func statusColor(c *ui.Context, status skills.Status) ui.Color {
	theme := c.Theme()
	if status.Success() {
		return theme.Success
	}
	switch status {
	case skills.StatusConflict, skills.StatusPermissionDenied, skills.StatusAuthorizationPending, skills.StatusAuthorizationCancel:
		return theme.Warning
	default:
		return theme.Danger
	}
}

// resultLine renders one compact shadcn result row.
func resultLine(c *ui.Context, theme Theme, result skills.Result) {
	ui.Column(c).
		FillWidth().
		Background(theme.Card2).
		Border(1, theme.Border).
		Radius(RadiusM).
		PaddingX(10).
		PaddingY(7).
		Gap(3).
		Children(func() {
			ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
				StatusBadge(c, theme, statusText(result.Status), statusBadgeVariant(result.Status))
				label := result.SkillName
				if label == "" {
					label = result.SkillID
				}
				if result.TargetPath != "" {
					if label != "" {
						label += " → " + result.TargetPath
					} else {
						label = result.TargetPath
					}
				} else if result.Path != "" {
					if label != "" {
						label += " · " + result.Path
					} else {
						label = result.Path
					}
				}
				ui.Text(c, valueOr(label, result.Action)).FontSize(FontSizeS).TextColor(theme.Text).Grow(1).Ellipsis(valueOr(label, result.Action))
			})
			if result.Message != "" {
				MutedText(c, theme, result.Message)
			}
			if result.Recovery != "" {
				ui.Text(c, "恢复建议："+result.Recovery).FontSize(FontSizeXS).TextColor(theme.Warning)
			}
			if result.BackupPath != "" {
				SubtleText(c, theme, "备份路径："+result.BackupPath)
			}
		})
}

func timeText(value *time.Time) string {
	if value == nil {
		return "未同步"
	}
	return value.Local().Format("2006-01-02 15:04:05")
}

func joinNonEmpty(parts ...string) string {
	var kept []string
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " · ")
}

// scopeText localizes a directory scope.
func scopeText(scope skills.Scope) string {
	switch scope {
	case skills.UserScope:
		return "用户级"
	case skills.ProjectScope:
		return "项目级"
	default:
		return string(scope)
	}
}

// installStateText localizes a recorded installation state.
func installStateText(state string) string {
	switch state {
	case skills.InstallHealthy:
		return "健康"
	case skills.InstallMissing:
		return "未安装"
	case skills.InstallBroken:
		return "断链"
	case skills.InstallConflict:
		return "冲突"
	case skills.InstallPermission:
		return "权限不足"
	case skills.InstallRetry:
		return "待重试"
	default:
		return state
	}
}

// contentStateText localizes a skill content state.
func contentStateText(state string) string {
	switch state {
	case skills.SyncUnknown:
		return "未核验"
	case skills.SyncUnsynced:
		return "未同步"
	case skills.SyncSynced:
		return "已同步"
	case skills.SyncPending:
		return "待同步"
	case skills.SyncNeedsRecovery:
		return "待恢复"
	default:
		return state
	}
}
