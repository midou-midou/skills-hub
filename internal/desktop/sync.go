package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"skills-hub/internal/skills"
)

func (a *App) renderSync(c *ui.Context) {
	t := a.theme
	if a.svc == nil {
		ShadAlert(c, t, "配置无法读取", "无法执行同步。", "danger")
		return
	}
	if a.config.RepoSource == "" {
		ShadAlert(c, t, "未配置 Skills 仓库源", "请先在“目录与项目”设置 Skills 仓库源目录。", "warning")
		return
	}

	ui.Column(c).Grow(1).FillHeight().Gap(SpacingL).Children(func() {
		PageHeader(c, t, "同步中心", "基于全文件 MD5 与相对路径检测变更，核验每个受管链接并记录内容修订", func() {
			if ShadButton(c, t, "检查链接", "outline").Clicked() {
				a.startJobLocked("检查链接", func() ([]skills.Result, error) {
					return a.svc.CheckLinks(nil, nil), nil
				}, nil)
			}
			if ShadButton(c, t, "检查全部", "secondary").Clicked() {
				a.startJobLocked("检查全部", func() ([]skills.Result, error) {
					checks := a.svc.Check(nil, nil)
					a.mu.Lock()
					a.checks = checks
					a.mu.Unlock()
					return checkResults(checks), nil
				}, nil)
			}
			if ShadButtonIcon(c, t, iconSync, "同步全部", "sync").Clicked() {
				a.syncAllLocked()
			}
		})

		profile := a.svc.Profile()
		for _, result := range profile.LastSourceResults {
			MutedText(c, t, statusText(result.Status)+" · "+result.Path+" "+result.Message)
		}
		if !profile.LastBackgroundSync.IsZero() {
			SubtleText(c, t, "最近后台同步 "+profile.LastBackgroundSync.Local().Format("2006-01-02 15:04"))
			for _, result := range profile.LastBackgroundResults {
				MutedText(c, t, statusText(result.Status)+" · "+result.Path+" "+result.Message)
			}
			if ShadButton(c, t, "重试同步链接", "outline").Clicked() {
				selected := profile.SelectedSkillIDs
				a.startJobLocked("重试同步链接", func() ([]skills.Result, error) {
					return a.svc.SetSyncSelection(selected)
				}, nil)
			}
		}

		if a.busy {
			ShadAlert(c, t, "正在执行后台任务", a.progress.Text(), "accent")
		}

		// Summary bar
		changedCount, syncedCount := 0, 0
		for _, check := range a.checks {
			if check.Changed {
				changedCount++
			} else if check.State == skills.SyncSynced {
				syncedCount++
			}
		}
		ui.Row(c).
			FillWidth().
			Background(t.Card).
			Border(1, t.Border).
			Radius(RadiusM).
			PaddingX(14).
			PaddingY(10).
			Gap(SpacingM).
			AlignItems(ui.Center).
			Children(func() {
				MutedText(c, t, "MD5 摘要覆盖全部普通文件与相对路径；修订号仅随确认的内容变化递增。").Grow(1)
				if len(a.checks) > 0 {
					StatusBadge(c, t, fmt.Sprintf("已同步 %d", syncedCount), "success")
					if changedCount > 0 {
						StatusBadge(c, t, fmt.Sprintf("待同步 %d", changedCount), "info")
					}
				}
			})

		if len(a.checks) == 0 {
			Card(c, t).FillWidth().Children(func() {
				EmptyState(c, t, "尚未执行内容与链接检查", "点击右上角“检查全部”读取当前磁盘摘要、本地版本文件与受管链接状态。")
			})
			return
		}

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(SpacingS).Children(func() {
				for _, check := range a.checks {
					a.renderSyncRow(c, t, check)
				}
			})
		})
	})
}

func (a *App) renderSyncRow(c *ui.Context, t Theme, check skills.CheckResult) {
	CompactCard(c, t).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
			ui.Text(c, check.SkillName).FontSize(FontSizeM).FontWeight(600).Width(180).TextColor(t.Text).Ellipsis(check.SkillName)
			stateLabel := contentStateText(check.State)
			StatusBadge(c, t, stateLabel, stateColor(stateLabel))
			revision := "无版本"
			if check.Versioned {
				revision = fmt.Sprintf("v%d", check.Revision)
			}
			OutlineTag(c, t, revision)
			if check.MD5 != "" {
				OutlineTag(c, t, "MD5 "+shortMD5(check.MD5))
			}
			SubtleText(c, t, "同步于 "+timeText(check.SyncedAt)).Grow(1)
			if ShadButtonSm(c, t, "同步", "outline").Clicked() {
				id := check.SkillID
				a.startJobLocked("同步 "+check.SkillName, func() ([]skills.Result, error) {
					return syncResults(a.svc.Sync(skills.SyncOptions{SkillIDs: []string{id}})), nil
				}, func() { a.checks = a.svc.Check(nil, nil) })
			}
		})
		if check.Message != "" {
			MutedText(c, t, check.Message)
		}
		if len(check.Targets) > 0 {
			DividerThemed(c, t)
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for _, target := range check.Targets {
					target := target
					ui.Row(c).
						FillWidth().
						Background(t.Card2).
						Border(1, t.Border).
						Radius(RadiusS).
						PaddingX(10).
						PaddingY(6).
						Gap(SpacingS).
						AlignItems(ui.Center).
						Children(func() {
							StatusBadge(c, t, statusText(target.Status), statusBadgeVariant(target.Status))
							MutedText(c, t, target.TargetPath).Grow(1).Ellipsis(target.TargetPath)
							if target.Message != "" {
								SubtleText(c, t, target.Message)
							}
						})
				}
			})
		}
	})
}

func (a *App) syncAllLocked() {
	a.startJobLocked("检查并同步", func() ([]skills.Result, error) {
		a.svc.Check(nil, nil)
		return syncResults(a.svc.SyncSelection(skills.SyncOptions{})), nil
	}, func() { a.checks = a.svc.Check(nil, nil) })
}
