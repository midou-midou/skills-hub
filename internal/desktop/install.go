package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"skills-hub/internal/skills"
)

func (a *App) renderInstall(c *ui.Context) {
	t := a.theme
	if a.svc == nil {
		ShadAlert(c, t, "配置无法读取", "无法执行批量安装。", "danger")
		return
	}
	if a.config.RepoSource == "" {
		ShadAlert(c, t, "未配置 Skills 仓库源", "请先在“目录与项目”设置 Skills 仓库源目录。", "warning")
		return
	}

	ui.Column(c).Grow(1).FillHeight().Gap(SpacingL).Children(func() {
		PageHeader(c, t, "安装分发", "直接从 Skills 仓库源向多 Agent 与多作用域批量创建目录符号链接，安装前预览每个最终路径", func() {
			if ShadButton(c, t, "管理 Agent 与项目", "outline").Clicked() {
				a.tab = 3
			}
			if ShadButton(c, t, "刷新预览", "secondary").Clicked() {
				a.refreshInstallPreviewLocked()
			}
			if ShadButtonIcon(c, t, iconInstall, "安装选定", "primary").Clicked() {
				a.executeInstallLocked()
			}
		})

		// Replace option strip
		ui.Row(c).
			FillWidth().
			Background(t.Card).
			Border(1, t.Border).
			Radius(RadiusM).
			PaddingX(14).
			PaddingY(9).
			Gap(SpacingM).
			AlignItems(ui.Center).
			Children(func() {
				ui.Checkbox(c, &a.installReplace, "允许替换冲突目标（替换前在同一父目录保留可恢复备份）")
				ui.Spacer(c).Grow(1)
				skillsIDs, targetIDs := a.selectedInstallIDsLocked()
				OutlineTag(c, t, fmt.Sprintf("已选 %d Skill × %d 目标", len(skillsIDs), len(targetIDs)))
			})

		if a.installMessage != "" {
			ShadAlert(c, t, "", a.installMessage, "warning")
		}

		// 3-column selector & preview
		ui.Row(c).Grow(1).FillWidth().Gap(SpacingM).Children(func() {
			a.renderInstallSkills(c, t)
			a.renderInstallTargets(c, t)
			a.renderInstallPreview(c, t)
		})

		// Full-width installed links table
		a.renderInstalledLinksCard(c, t)
	})
}

func (a *App) renderInstallSkills(c *ui.Context, t Theme) {
	Card(c, t).Width(240).FillHeight().Padding(14).Gap(SpacingS).Children(func() {
		ui.Row(c).FillWidth().Gap(SpacingXS).AlignItems(ui.Center).Children(func() {
			SectionHeader(c, t, "选择 Skills").Grow(1)
			if ShadButtonSm(c, t, "全选", "ghost").Clicked() {
				for _, skill := range a.skills {
					a.installSkills[skill.ID] = true
				}
			}
			if ShadButtonSm(c, t, "清空", "ghost").Clicked() {
				a.installSkills = map[string]bool{}
			}
		})
		DividerThemed(c, t)
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				if len(a.skills) == 0 {
					MutedText(c, t, "技能库为空")
				}
				for _, skill := range a.skills {
					skill := skill
					checked := a.installSkills[skill.ID]
					bg := t.Card2
					border := t.Border
					if checked {
						bg = t.AccentSoft
						border = t.AccentBorder
					}
					ui.Column(c).
						FillWidth().
						PaddingX(10).
						PaddingY(7).
						Radius(RadiusM).
						Background(bg).
						Border(1, border).
						Children(func() {
							ui.Checkbox(c, &checked, skill.Name)
							a.installSkills[skill.ID] = checked
						})
				}
			})
		})
	})
}

func (a *App) renderInstallTargets(c *ui.Context, t Theme) {
	Card(c, t).Width(280).FillHeight().Padding(14).Gap(SpacingS).Children(func() {
		ui.Row(c).FillWidth().Gap(SpacingXS).AlignItems(ui.Center).Children(func() {
			SectionHeader(c, t, "安装目标").Grow(1)
			if ShadButtonSm(c, t, "全选", "ghost").Clicked() {
				for _, target := range a.targets {
					a.installTargets[target.ID] = true
				}
			}
			if ShadButtonSm(c, t, "清空", "ghost").Clicked() {
				a.installTargets = map[string]bool{}
			}
		})
		DividerThemed(c, t)
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, target := range a.targets {
					target := target
					checked := a.installTargets[target.ID]
					bg := t.Card2
					border := t.Border
					if checked {
						bg = t.AccentSoft
						border = t.AccentBorder
					}
					ui.Column(c).
						FillWidth().
						PaddingX(10).
						PaddingY(8).
						Gap(3).
						Radius(RadiusM).
						Background(bg).
						Border(1, border).
						Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
								ui.Checkbox(c, &checked, target.Agent)
								a.installTargets[target.ID] = checked
								ui.Spacer(c).Grow(1)
								OutlineTag(c, t, scopeText(target.Scope))
							})
							SubtleText(c, t, target.Path).Ellipsis(target.Path)
						})
				}
				if len(a.targets) == 0 {
					MutedText(c, t, "没有可用目标，请到“目录与项目”添加。")
				}
			})
		})
	})
}

func (a *App) renderInstallPreview(c *ui.Context, t Theme) {
	Card(c, t).Grow(1).FillHeight().Padding(14).Gap(SpacingS).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			SectionHeader(c, t, "最终路径预览").Grow(1)
			if len(a.installPreview) > 0 {
				OutlineTag(c, t, fmt.Sprintf("%d 项", len(a.installPreview)))
			}
		})
		DividerThemed(c, t)
		if len(a.installPreview) == 0 {
			ui.Column(c).Grow(1).Center().Children(func() {
				MutedText(c, t, "勾选左侧 Skills 与目标后，点击“刷新预览”核验每个最终目标路径。")
			})
		} else {
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					for _, preview := range a.installPreview {
						preview := preview
						badgeVariant := "info"
						if preview.NeedsConfirm {
							badgeVariant = "warning"
						}
						ui.Column(c).
							FillWidth().
							PaddingX(10).
							PaddingY(8).
							Gap(3).
							Radius(RadiusM).
							Background(t.Card2).
							Border(1, t.Border).
							Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
									ui.Text(c, preview.SkillName).FontSize(FontSizeS).FontWeight(600).TextColor(t.Text)
									OutlineTag(c, t, joinNonEmpty(preview.Agent, scopeText(preview.Scope)))
									ui.Spacer(c).Grow(1)
									StatusBadge(c, t, preview.StateText, badgeVariant)
								})
								SubtleText(c, t, preview.LinkPath).Ellipsis(preview.LinkPath)
							})
					}
				})
			})
		}
	})
}

func (a *App) renderInstalledLinksCard(c *ui.Context, t Theme) {
	Card(c, t).FillWidth().Padding(14).Gap(SpacingS).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
			SectionHeader(c, t, "已安装链接")
			OutlineTag(c, t, fmt.Sprintf("%d 条", len(a.installations)))
			ui.Spacer(c).Grow(1)
			SubtleText(c, t, "单目标卸载仅移除对应受管链接，不影响仓库源与其他目标")
		})
		DividerThemed(c, t)
		if len(a.installations) == 0 {
			MutedText(c, t, "暂无已安装记录。")
			return
		}
		ui.Column(c).FillWidth().MaxHeight(156).Children(func() {
			ui.Scroll(c).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					for _, record := range a.installations {
						record := record
						name := record.SkillID
						if skill, ok := a.svc.Skill(record.SkillID); ok {
							name = skill.Name
						}
						targetLabel := record.Agent
						if target, ok := a.targetLocked(record.TargetID); ok {
							targetLabel = joinNonEmpty(target.Agent, scopeText(target.Scope))
						}
						ui.Row(c).
							FillWidth().
							Background(t.Card2).
							Border(1, t.Border).
							Radius(RadiusM).
							PaddingX(12).
							PaddingY(8).
							Gap(SpacingM).
							AlignItems(ui.Center).
							Children(func() {
								ui.Text(c, name).FontSize(FontSizeS).FontWeight(600).TextColor(t.Text).Width(120).Ellipsis(name)
								OutlineTag(c, t, targetLabel)
								MutedText(c, t, record.LinkPath).Grow(1).Ellipsis(record.LinkPath)
								StatusBadge(c, t, installStateText(record.State), installStateColor(record.State))
								if ShadButtonSm(c, t, "卸载", "outline").Clicked() {
									a.startJobLocked("卸载", func() ([]skills.Result, error) {
										return []skills.Result{a.svc.Uninstall(record.SkillID, record.TargetID)}, nil
									}, nil)
								}
							})
					}
				})
			})
		})
	})
}

// installStateColor maps a recorded installation state to a badge variant.
func installStateColor(state string) string {
	switch state {
	case skills.InstallHealthy:
		return "success"
	case skills.InstallMissing, skills.InstallBroken:
		return "warning"
	case skills.InstallConflict, skills.InstallPermission:
		return "danger"
	case skills.InstallRetry:
		return "info"
	default:
		return "default"
	}
}

func (a *App) selectedInstallIDsLocked() ([]string, []string) {
	var skillsIDs, targetIDs []string
	for id, on := range a.installSkills {
		if on {
			skillsIDs = append(skillsIDs, id)
		}
	}
	for id, on := range a.installTargets {
		if on {
			targetIDs = append(targetIDs, id)
		}
	}
	return skillsIDs, targetIDs
}

func (a *App) refreshInstallPreviewLocked() {
	skillsIDs, targetIDs := a.selectedInstallIDsLocked()
	if len(skillsIDs) == 0 || len(targetIDs) == 0 {
		a.installMessage = "请选择至少一个 Skill 和一个目标"
		return
	}
	a.installMessage = ""
	a.installPreview = a.svc.PreviewInstall(skillsIDs, targetIDs)
	conflicts := 0
	for _, preview := range a.installPreview {
		if preview.NeedsConfirm {
			conflicts++
		}
	}
	if conflicts > 0 && !a.installReplace {
		a.installMessage = fmt.Sprintf("%d 个目标存在冲突，勾选“允许替换冲突目标”后才能覆盖", conflicts)
	}
}

func (a *App) executeInstallLocked() {
	skillsIDs, targetIDs := a.selectedInstallIDsLocked()
	if len(skillsIDs) == 0 || len(targetIDs) == 0 {
		a.installMessage = "请选择至少一个 Skill 和一个目标"
		return
	}
	replace := a.installReplace
	previews := a.svc.PreviewInstall(skillsIDs, targetIDs)
	for _, preview := range previews {
		if preview.NeedsConfirm && !replace {
			a.installMessage = "存在冲突目标，请勾选“允许替换冲突目标”后重试"
			a.installPreview = previews
			return
		}
	}
	a.installMessage = ""
	a.startJobLocked("安装", func() ([]skills.Result, error) {
		return a.svc.Install(skills.InstallOptions{SkillIDs: skillsIDs, TargetIDs: targetIDs, Replace: replace}), nil
	}, func() {
		a.installPreview = a.svc.PreviewInstall(skillsIDs, targetIDs)
	})
}
