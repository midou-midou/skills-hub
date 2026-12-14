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
		EmptyState(c, t, "选择 Skills 源", "")
		if ShadButton(c, t, "选择文件夹", "primary").Clicked() && !a.busy {
			a.pickSource()
		}
		return
	}
	profile := a.svc.Profile()
	ui.Column(c).Grow(1).FillWidth().Gap(SpacingM).Children(func() {
		ui.Row(c).FillWidth().Gap(SpacingM).AlignItems(ui.Center).Children(func() {
			SectionHeader(c, t, fmt.Sprintf("技能库 %d", len(a.skills)))
			ui.SearchField(c, &a.query).Grow(1).Placeholder("名称或描述")
			if ShadButton(c, t, "新建", "ghost").Clicked() {
				a.beginCreateLocked()
			}
			if ShadButton(c, t, "检查并同步", "primary").Clicked() {
				a.syncAllLocked()
			}
		})
		ui.Row(c).Gap(SpacingS).Children(func() {
			for _, filter := range []string{"全部", "已勾选", "待同步", "异常"} {
				variant := "ghost"
				if a.stateFilter == filter || (a.stateFilter == "" && filter == "全部") {
					variant = "secondary"
				}
				if ShadButtonSm(c, t, filter, variant).Clicked() {
					a.stateFilter = filter
				}
			}
		})
		DividerThemed(c, t)
		ui.Row(c).Grow(1).FillWidth().Gap(SpacingM).Children(func() {
			ui.Column(c).Width(320).FillHeight().Children(func() {
				ui.Scroll(c).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Children(func() {
						for _, skill := range a.skills {
							query := strings.ToLower(strings.TrimSpace(a.query))
							if !strings.Contains(strings.ToLower(skill.Name), query) && !strings.Contains(strings.ToLower(skill.Description), query) {
								continue
							}
							selected := slices.Contains(profile.SelectedSkillIDs, skill.ID)
							state, status := a.skillStateLocked(skill)
							switch a.stateFilter {
							case "已勾选":
								if !selected {
									continue
								}
							case "待同步":
								if !selected || (state != "待同步" && state != "未同步") {
									continue
								}
							case "异常":
								if status == skills.StatusOK || status == skills.StatusRetry {
									continue
								}
							}
							ui.Row(c).FillWidth().Padding(SpacingS).Gap(SpacingS).AlignItems(ui.Center).Children(func() {
								checked := selected
								ui.Checkbox(c, &checked, "").Tooltip("同步 " + skill.Name)
								if !a.busy && checked != selected {
									ids := append([]string(nil), profile.SelectedSkillIDs...)
									if checked {
										ids = append(ids, skill.ID)
									} else {
										ids = slices.DeleteFunc(ids, func(id string) bool { return id == skill.ID })
									}
									a.startJobLocked("同步选择", func() ([]skills.Result, error) { return a.svc.SetSyncSelection(ids) }, nil)
								}
								background := ui.Transparent
								if a.selected == skill.ID {
									background = t.AccentSoft
								}
								row := ui.ButtonBase(c).Grow(1).Padding(SpacingS).Radius(RadiusM).Background(background).Cursor(ui.CursorPointer)
								row.Children(func() {
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										ui.Text(c, skill.Name).FontWeight(600).TextColor(t.Text)
										if skill.Description != "" {
											SubtleText(c, t, skill.Description).Ellipsis(skill.Description)
										}
									})
								})
								if row.Clicked() && !a.busy {
									a.selectSkillLocked(skill.ID)
									a.detailTab = 0
								}

								if selected {
									StatusBadge(c, t, state, stateColor(state))
								}
							})
							DividerThemed(c, t)
						}
					})
				})
				SubtleText(c, t, fmt.Sprintf("勾选即同步 · %d 个目录", len(profile.EligibleTargetIDs)))
			})
			ui.Box(c).Width(1).FillHeight().Background(t.Line)
			ui.Scroll(c).Grow(1).FillHeight().Children(func() {
				ui.Column(c).FillWidth().Gap(SpacingM).Children(func() { a.renderWorkbenchDetail(c) })
			})
		})
	})
}

func (a *App) renderWorkbenchDetail(c *ui.Context) {
	t := a.theme
	if a.editMode == 1 {
		a.renderEditor(c)
		return
	}
	skill, ok := a.svc.Skill(a.selected)
	if !ok {
		EmptyState(c, t, "暂无 Skill", "")
		return
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
		SectionHeader(c, t, skill.Name).Grow(1)
		if ShadButtonSm(c, t, "重命名", "ghost").Clicked() {
			a.renameOpen = true
			a.renameValue = skill.Name
			a.renameMessage = ""
		}
		if ShadButtonSm(c, t, "删除", "ghost").Clicked() {
			a.deleteOpen = true
			a.deleteMessage = ""
		}
	})
	SubtleText(c, t, skill.Name+"/"+skills.SkillFileName)
	ui.Row(c).Gap(SpacingS).Children(func() {
		for i, label := range []string{"内容", fmt.Sprintf("附属文件 %d", max(0, len(a.files)-1)), "同步结果"} {
			variant := "ghost"
			if a.detailTab == i {
				variant = "secondary"
			}
			if ShadButtonSm(c, t, label, variant).Clicked() {
				if a.editMode == 0 || (a.editMode == 3 && a.editBody == a.editOriginal) {
					a.editMode = 0
					a.detailTab = i
				}
			}
		}
	})
	if a.editMode != 0 {
		a.renderEditor(c)
	} else if a.detailTab == 0 {
		// Keep the digest of the opened document so concurrent edits are detected.
		a.beginEditFileLocked(skill.ID, skills.SkillFileName)
		if a.editMode != 0 {
			a.editMode = 3
			a.renderEditor(c)
		}
	} else if a.detailTab == 1 {
		if ShadButtonSm(c, t, "添加附件", "ghost").Clicked() {
			go a.pickAttachment(skill.ID)
		}
		for _, file := range a.files {
			if file.Path == skills.SkillFileName {
				continue
			}
			ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
				MutedText(c, t, file.Path).Grow(1)
				SubtleText(c, t, sizeText(file.Size))
				if !file.Binary && ShadButtonSm(c, t, "编辑", "ghost").Clicked() {
					a.beginEditFileLocked(skill.ID, file.Path)
				}
				if ShadButtonSm(c, t, "删除", "ghost").Clicked() {
					a.startTaskLocked("删除附件", func() error { return a.svc.RemoveAttachment(skill.ID, file.Path) }, nil)
				}
			})
		}
	}
	if v, ok := a.svc.Version(skill.ID); ok {
		SubtleText(c, t, fmt.Sprintf("r%d · MD5 %s · 最近同步 %s", v.Revision, shortMD5(v.MD5), timeText(v.SyncedAt)))
	}
	if a.detailTab != 1 {
		SectionHeader(c, t, "目标结果")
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
	PageHeader(c, t, "运行设置", "", nil)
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
				Card(c, t).Grow(1).Children(func() { SectionHeader(c, t, "远端仓库"); a.renderRemote(c, t) })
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
