package desktop

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"skills-hub/internal/skills"
)

func (a *App) pickSource() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, Title: "选择 Skills 源"})
		if err != nil || len(paths) == 0 {
			return
		}
		a.mu.Lock()
		a.startTaskLocked("切换源", func() error { return a.svc.SetRepoSource(paths[0]) }, func() {
			a.selected = ""
			a.editMode = 0
			a.checks = nil
		})
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) checkRemoteLocked() {
	a.startTaskLocked("检查远端", func() error { return a.svc.CheckRemote(context.Background()) }, nil)
}

func (a *App) updateRemoteLocked() {
	a.startJobLocked("更新源仓库", func() ([]skills.Result, error) {
		return a.svc.UpdateRemote(context.Background())
	}, nil)
}

func (a *App) renderLibrary(c *ui.Context) {
	if a.svc == nil {
		return
	}
	t := a.theme
	if !a.svc.HasStore() {
		ui.Column(c).Grow(1).FillWidth().Center().Gap(12).Children(func() {
			EmptyState(c, t, "尚未选择源文件夹", "选择一个本地文件夹，加载其中有效的 Skills。")
			if ShadButton(c, t, "选择文件夹", "primary").Clicked() {
				a.pickSource()
			}
		})
		return
	}
	profile := a.svc.Profile()
	saved := profile.SelectedSkillIDs
	if a.selectionDraft == nil {
		a.selectionDraft = map[string]bool{}
		for _, id := range saved {
			a.selectionDraft[id] = true
		}
	}
	var visible []skills.Skill
	counts := map[string]int{}
	total, changed := 0, false
	for _, skill := range a.skills {
		checked := a.selectionDraft[skill.ID]
		if checked {
			total++
		}
		changed = changed || checked != slices.Contains(saved, skill.ID)
		if !strings.Contains(strings.ToLower(skill.Name+" "+skill.Description), strings.ToLower(strings.TrimSpace(a.query))) {
			continue
		}
		state, status := a.skillStateLocked(skill)
		filters := []string{"全部"}
		if checked {
			filters = append(filters, "已勾选")
		} else {
			filters = append(filters, "未勾选")
		}
		if checked && (state == "待同步" || state == "未同步") {
			filters = append(filters, "待同步")
		}
		if checked && status != skills.StatusOK && status != skills.StatusRetry {
			filters = append(filters, "异常")
		}
		for _, filter := range filters {
			counts[filter]++
		}
		if slices.Contains(filters, valueOr(a.stateFilter, "全部")) {
			visible = append(visible, skill)
		}
	}
	ui.Row(c).FillWidth().Height(46).AlignItems(ui.Center).Gap(12).Children(func() {
		v4Title(c, t, "技能库")
		StatusBadge(c, t, fmt.Sprint(len(a.skills)), "default")
		ui.Spacer(c).Grow(1)
		if ShadButtonIcon(c, t, iconDiscover, "检查变更", "outline").Clicked() && !a.busy {
			var checks []skills.CheckResult
			a.startJobLocked("检查变更", func() ([]skills.Result, error) {
				checks = a.svc.Check(nil, nil)
				return checkResults(checks), nil
			}, func() { a.checks = checks })
		}
		if ShadButtonIcon(c, t, iconPlus, "新建 Skill", "primary").Clicked() && !a.busy {
			a.beginCreateLocked()
			a.detailOpen = true
		}
	})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
		ui.SearchField(c, &a.query).Width(270).Placeholder("搜索名称或描述")
		ui.Spacer(c).Grow(1)
		for _, filter := range []string{"全部", "已勾选", "待同步", "异常", "未勾选"} {
			style := "ghost"
			if filter == valueOr(a.stateFilter, "全部") {
				style = "secondary"
			}
			if ShadButtonSm(c, t, fmt.Sprintf("%s  %d", filter, counts[filter]), style).Clicked() {
				a.stateFilter = filter
			}
		}
	})
	ui.Column(c).Grow(1).FillWidth().Border(1, t.Border).Radius(12).Children(func() {
		checked := len(visible) > 0 && slices.IndexFunc(visible, func(s skills.Skill) bool { return !a.selectionDraft[s.ID] }) < 0
		wasChecked := checked
		ui.Row(c).FillWidth().Height(42).PaddingX(18).Gap(10).AlignItems(ui.Center).Background(t.Card2).Children(func() {
			ui.Checkbox(c, &checked, "").Tooltip("全选当前结果")
			ui.Text(c, "技能名称").Grow(1).TextColor(t.TextMuted).FontSize(12)
			for i, label := range []string{"内容版本", "同步状态", "最近同步"} {
				ui.Text(c, label).Width(v4ColumnWidths[i]).TextColor(t.TextMuted).FontSize(12)
			}
			ui.Box(c).Width(32)
		})
		if checked != wasChecked && !a.busy {
			for _, skill := range visible {
				a.selectionDraft[skill.ID] = checked
			}
		}
		DividerThemed(c, t)
		if len(visible) == 0 {
			title := "没有匹配的技能"
			if len(a.skills) == 0 {
				title = "源文件夹为空"
			}
			EmptyState(c, t, title, "")
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for index, skill := range visible {
					a.renderV4Skill(c, skill, index, slices.Contains(saved, skill.ID))
				}
			})
		})
	})
	ui.Row(c).FillWidth().Height(58).AlignItems(ui.Center).Gap(12).Children(func() {
		MutedText(c, t, fmt.Sprintf("已勾选  %d / %d 项", total, len(a.skills)))
		if ShadButtonSm(c, t, fmt.Sprintf("同步到 %d 个目录 ›", len(profile.EligibleTargetIDs)), "ghost").Clicked() {
			a.tab = 3
		}
		ui.Spacer(c).Grow(1)
		if changed && ShadButtonSm(c, t, "撤销选择", "ghost").Clicked() {
			a.selectionDraft = nil
		}
		label := "同步所选"
		if changed {
			label = "保存并同步"
			if len(profile.EligibleTargetIDs) == 0 {
				label = "保存选择"
			}
		}
		if ShadButtonIcon(c, t, iconSync, label, "primary").Clicked() && !a.busy {
			if changed {
				ids := make([]string, 0, total)
				for _, skill := range a.skills {
					if a.selectionDraft[skill.ID] {
						ids = append(ids, skill.ID)
					}
				}
				a.startJobLocked(label, func() ([]skills.Result, error) { return a.svc.SetSyncSelection(ids) }, nil)
			} else if total > 0 {
				a.syncAllLocked()
			}
		}
	})
}

var v4ColumnWidths = []float32{98, 115, 109}

func (a *App) renderV4Skill(c *ui.Context, skill skills.Skill, index int, saved bool) {
	t := a.theme
	checked := a.selectionDraft[skill.ID]
	state, _ := a.skillStateLocked(skill)
	variant := stateColor(state)
	if !saved {
		state, variant = "未勾选", "default"
	}
	if checked != saved {
		state, variant = "待移除", "warning"
		if checked {
			state = "待加入"
		}
	}
	revision, last := "—", "—"
	if version, ok := a.svc.Version(skill.ID); ok {
		revision = fmt.Sprintf("r%d", version.Revision)
		if !version.SyncedAt.IsZero() {
			last = version.SyncedAt.Local().Format("01-02 15:04")
		}
	}
	ui.Row(c).FillWidth().Height(69).PaddingX(18).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c, &checked, "").Tooltip("选择 " + skill.Name)
		if !a.busy {
			a.selectionDraft[skill.ID] = checked
		}
		row := ui.ButtonBase(c).Grow(1).Gap(12).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		row.Children(func() {
			palette := []ui.Color{ui.RGB(232, 239, 255), ui.RGB(239, 234, 255), ui.RGB(255, 237, 228), ui.RGB(225, 245, 240)}
			ui.Row(c).Size(39, 39).Radius(11).Background(palette[index%len(palette)]).Center().Children(func() {
				ui.Icon(c, iconLayers).Size(21, 21).TextColor(t.Accent)
			})
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, skill.Name).FontSize(15).FontWeight(600).TextColor(t.Text).Ellipsis(skill.Name)
				MutedText(c, t, skill.Description).Ellipsis(skill.Description)
			})
		})
		ui.Row(c).Width(v4ColumnWidths[0]).Children(func() { StatusBadge(c, t, revision, "default") })
		ui.Row(c).Width(v4ColumnWidths[1]).Children(func() { StatusBadge(c, t, state, variant) })
		MutedText(c, t, last).Width(v4ColumnWidths[2])
		more := ShadButtonSm(c, t, "⋯", "ghost")
		if more.Clicked() {
			a.selectSkillLocked(skill.ID)
			a.skillActionsOpen = true
		}
		if row.Clicked() {
			a.selectSkillLocked(skill.ID)
			a.detailTab = 0
			a.detailOpen = true
		}
	})
	DividerThemed(c, t)
}

func (a *App) renderWorkbenchDetail(c *ui.Context) {
	t := a.theme
	if a.editMode != 0 {
		a.renderEditor(c)
		return
	}
	skill, ok := a.svc.Skill(a.selected)
	if !ok {
		EmptyState(c, t, "暂无 Skill", "")
		return
	}
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Size(39, 39).Radius(11).Center().Background(t.AccentSoft).Children(func() { ui.Icon(c, iconLayers).Size(22, 22).TextColor(t.Accent) })
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, skill.Name).FontWeight(650).FontSize(19).TextColor(t.Text)
			MutedText(c, t, skill.Description)
		})
		state, _ := a.skillStateLocked(skill)
		if !slices.Contains(a.svc.Profile().SelectedSkillIDs, skill.ID) {
			state = "未勾选"
		}
		StatusBadge(c, t, state, stateColor(state))
	})
	ui.Column(c).FillWidth().Padding(14).Gap(5).Radius(9).Background(t.Sidebar).Children(func() {
		MutedText(c, t, "相对路径　"+skill.Name+"/"+skills.SkillFileName)
		if v, ok := a.svc.Version(skill.ID); ok {
			MutedText(c, t, fmt.Sprintf("内容版本　r%d     ·     最近同步　%s", v.Revision, timeText(v.SyncedAt)))
			MutedText(c, t, "MD5　　　"+v.MD5)
		} else {
			MutedText(c, t, "内容版本　尚未记录")
		}
	})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		SectionHeader(c, t, a.detailPath).Grow(1)
		if ShadButtonSm(c, t, "编辑", "ghost").Clicked() {
			a.beginEditFileLocked(skill.ID, a.detailPath)
		}
	})
	ui.Column(c).FillWidth().Padding(15).Radius(9).Background(t.Sidebar).Children(func() { MutedText(c, t, a.detailText) })
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		SectionHeader(c, t, fmt.Sprintf("附属文件 · %d", max(0, len(a.files)-1))).Grow(1)
		if ShadButtonSm(c, t, "导入文件", "outline").Clicked() {
			go a.pickAttachment(skill.ID)
		}
	})
	for _, file := range a.files {
		if file.Path == skills.SkillFileName {
			continue
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, file.Path).Grow(1).TextColor(t.Text).Ellipsis(file.Path)
			MutedText(c, t, sizeText(file.Size))
			if !file.Binary && ShadButtonSm(c, t, "查看", "ghost").Clicked() {
				text, digest, err := a.svc.ReadSkillText(skill.ID, file.Path)
				if err == nil {
					a.detailPath, a.detailText, a.detailMD5 = file.Path, text, digest
				} else {
					a.formMessage = err.Error()
				}
			}
			if ShadButtonSm(c, t, "删除", "danger").Clicked() && !a.busy {
				a.startTaskLocked("删除附件", func() error { return a.svc.RemoveAttachment(skill.ID, file.Path) }, nil)
			}
		})
	}
	DividerThemed(c, t)
	if a.detailTab != 1 {
		SectionHeader(c, t, "目录同步结果")
		profile := a.svc.Profile()
		for _, record := range a.installationsForLocked(skill.ID) {
			ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
				MutedText(c, t, record.Agent)
				SubtleText(c, t, record.LinkPath).Grow(1).Ellipsis(record.LinkPath)
				StatusBadge(c, t, installStateText(record.State), installStateColor(record.State))
				if record.State != skills.InstallHealthy && slices.Contains(profile.SelectedSkillIDs, skill.ID) &&
					slices.Contains(profile.EligibleTargetIDs, record.TargetID) && ShadButtonSm(c, t, "重试", "ghost").Clicked() {
					a.startJobLocked("重试同步", func() ([]skills.Result, error) {
						return syncResults(a.svc.SyncSelection(skills.SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{record.TargetID}})), nil
					}, nil)
				}
			})
		}
		if slices.Contains(profile.SelectedSkillIDs, skill.ID) {
			for _, target := range a.targets {
				if !slices.Contains(profile.EligibleTargetIDs, target.ID) || slices.ContainsFunc(a.installationsForLocked(skill.ID), func(record skills.Installation) bool { return record.TargetID == target.ID }) {
					continue
				}
				ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
					MutedText(c, t, target.Agent)
					path := target.LinkPath(skill.Name)
					SubtleText(c, t, path).Grow(1).Ellipsis(path)
					status := "待同步"
					for _, result := range append(slices.Clone(profile.LastSourceResults), a.results...) {
						if result.SkillID == skill.ID && result.TargetID == target.ID && !result.Status.Success() {
							status = statusText(result.Status) + " · " + result.Message
						}
					}
					MutedText(c, t, status)
					if ShadButtonSm(c, t, "重试", "ghost").Clicked() {
						a.startJobLocked("重试同步", func() ([]skills.Result, error) {
							return syncResults(a.svc.SyncSelection(skills.SyncOptions{SkillIDs: []string{skill.ID}, TargetIDs: []string{target.ID}})), nil
						}, nil)
					}
				})
			}
		}

	}
}

func (a *App) renderRuntime(c *ui.Context) {
	if a.svc == nil {
		return
	}
	t := a.theme
	p := a.svc.Profile()
	v4Title(c, t, "同步记录")
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(SpacingM).Children(func() {
			ui.Row(c).FillWidth().Gap(SpacingM).AlignItems(ui.Stretch).Children(func() {
				Card(c, t).Grow(1).Children(func() {
					SectionHeader(c, t, "本地同步")
					if len(p.EligibleTargetIDs) == 0 {
						MutedText(c, t, "等待同步目录")
					} else {
						MutedText(c, t, "每 15 分钟")
					}
					if !p.LastBackgroundSync.IsZero() {
						MutedText(c, t, "最近同步 "+p.LastBackgroundSync.Local().Format("01-02 15:04"))
						if len(p.EligibleTargetIDs) > 0 {
							MutedText(c, t, "下次同步 "+p.LastBackgroundSync.Add(skills.LocalSyncInterval).Local().Format("15:04"))
						}
					}
					if a.svc.HasStore() && ShadButtonSm(c, t, "立即同步", "ghost").Clicked() {
						a.syncAllLocked()
					}
				})

			})
			SectionHeader(c, t, "最近运行")
			if len(p.LastBackgroundResults) == 0 && len(p.LastSourceResults) == 0 {
				MutedText(c, t, "暂无记录")
			}
			for _, result := range p.LastBackgroundResults {
				a.renderRunResult(c, result)
			}
			for _, result := range p.LastSourceResults {
				a.renderRunResult(c, result)
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				MutedText(c, t, "关闭窗口后 · 后台运行").Grow(1)
				if ShadButtonSm(c, t, "退出应用", "ghost").Clicked() {
					go mygo.App.Quit()
				}
			})
			if ShadButtonSm(c, t, "维护", "ghost").Clicked() {
				a.maintenanceOpen = !a.maintenanceOpen
			}
			if a.maintenanceOpen {
				a.renderMaintenanceCards(c)
			}
		})
	})
}

func (a *App) renderRunResult(c *ui.Context, result skills.Result) {
	resultLine(c, a.theme, result)
	if result.Status.Success() || result.TargetID == "" || result.SkillID == "" {
		return
	}
	if ShadButtonSm(c, a.theme, "重试 "+valueOr(result.SkillName, result.SkillID), "ghost").Clicked() {
		a.startJobLocked("重试同步", func() ([]skills.Result, error) {
			if result.Action == "uninstall" {
				return a.svc.RetryLinkCleanup(result.SkillID, result.TargetID)
			}
			return syncResults(a.svc.SyncSelection(skills.SyncOptions{SkillIDs: []string{result.SkillID}, TargetIDs: []string{result.TargetID}})), nil
		}, nil)
	}
}
