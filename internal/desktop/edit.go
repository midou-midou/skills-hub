package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"skills-hub/internal/skills"
)

func (a *App) renderRenameModal(c *ui.Context) {
	if !a.renameOpen {
		return
	}
	skill, ok := a.svc.Skill(a.selected)
	if !ok {
		a.renameOpen = false
		return
	}
	t := a.theme
	ShadDialog(c, t, &a.renameOpen, 500, func() {
		SectionTitleWithDesc(c, t, "重命名 "+skill.Name, "重命名将保留稳定 ID，并同步更新所有受管链接；失败目标会逐项列出并支持重试。")

		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Text(c, "新名称").FontSize(FontSizeS).FontWeight(500).TextColor(t.Text)
			ui.TextInput(c, &a.renameValue).FillWidth().Placeholder("输入新的 Skill 名称")
		})

		for _, record := range a.installationsForLocked(skill.ID) {
			SubtleText(c, t, record.LinkPath)
		}

		if a.renameMessage != "" {
			a.pushNoticeLocked(NoticeWarning, a.renameMessage, "", nil)
			a.renameMessage = ""
		}

		ui.Row(c).FillWidth().Gap(SpacingS).Children(func() {
			ui.Spacer(c).Grow(1)
			if ShadButton(c, t, "取消", "outline").Clicked() {
				a.renameOpen = false
			}
			if ShadButton(c, t, "确认重命名", "primary").Clicked() {
				name := strings.TrimSpace(a.renameValue)
				if name == "" {
					a.pushNoticeLocked(NoticeWarning, "请输入新的技能名称", "名称不能为空", nil)
					return
				}
				a.startJobLocked("改名", func() ([]skills.Result, error) {
					return a.svc.Rename(skill.ID, name, false), nil
				}, nil)
				a.renameOpen = false
			}
		})
	})
}

func (a *App) renderDeleteModal(c *ui.Context) {
	if !a.deleteOpen {
		return
	}
	skill, ok := a.svc.Skill(a.selected)
	if !ok {
		a.deleteOpen = false
		return
	}
	records := a.installationsForLocked(skill.ID)
	t := a.theme
	ShadDialog(c, t, &a.deleteOpen, 580, func() {
		SectionTitleWithDesc(c, t, "删除 "+skill.Name, "源目录："+a.svc.SkillDir(skill))

		ShadAlert(c, t, "删除影响确认", fmt.Sprintf("将先解除 %d 个受管链接，再移除仓库源中的目录内容。", len(records)), "danger")

		if len(records) > 0 {
			Panel(c, t).FillWidth().MaxHeight(150).Children(func() {
				ui.Scroll(c).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						for _, record := range records {
							SubtleText(c, t, "· "+record.LinkPath)
						}
					})
				})
			})
		}

		SubtleText(c, t, "任一受管链接无法解除时，源内容将被保留以便重试。")

		if a.deleteMessage != "" {
			a.pushNoticeLocked(NoticeWarning, a.deleteMessage, "", nil)
			a.deleteMessage = ""
		}

		ui.Row(c).FillWidth().Gap(SpacingS).Children(func() {
			ui.Spacer(c).Grow(1)
			if ShadButton(c, t, "取消", "outline").Clicked() {
				a.deleteOpen = false
			}
			if ShadButton(c, t, "确认删除", "destructive").Clicked() {
				a.startJobLocked("删除 "+skill.Name, func() ([]skills.Result, error) {
					return a.svc.Delete(skill.ID), nil
				}, func() {
					if _, exists := a.svc.Skill(skill.ID); !exists {
						a.selected = ""
						a.detailOpen = false
					}
				})
				a.deleteOpen = false
			}
		})
	})
}

// renderMaintenanceCards renders the version-file rebuild, interrupted-operation
// recovery, and repository overview cards inside the Settings & Maintenance tab.
func (a *App) renderMaintenanceCards(c *ui.Context) {
	t := a.theme
	if a.svc == nil {
		ShadAlert(c, t, "配置无法读取", "无法维护本地版本记录。", "danger")
		return
	}

	// Row of two balanced cards: Version File Rebuild + Pending Operation Recovery
	ui.Row(c).FillWidth().Gap(SpacingL).Children(func() {
		// Card 1: Version file & rebuild
		Card(c, t).Grow(1).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
				ui.Icon(c, iconShield).Size(16, 16).TextColor(t.Accent)
				SectionHeader(c, t, "本地版本文件与重建")
			})
			SubtleText(c, t, "仓库源："+valueOr(a.config.RepoSource, "未设置"))
			recovered, backup := a.svc.Recovery()
			if recovered {
				ShadAlert(c, t, "版本文件已损坏并备份", backup, "warning")
			} else {
				ui.Row(c).FillWidth().Children(func() {
					StatusBadge(c, t, "版本文件状态正常", "success")
				})
			}
			MutedText(c, t, "重建将从仓库源读取 Skill 和摘要，保留现有受管记录。")
			ui.Checkbox(c, &a.rebuildConfirm, "我确认从现存内容重建本地版本记录")
			if a.rebuildMessage != "" {
				ui.Text(c, a.rebuildMessage).FontSize(FontSizeS).TextColor(t.Warning)
			}
			ui.Row(c).FillWidth().Children(func() {
				if ShadButton(c, t, "重建记录", "primary").Clicked() {
					if !a.rebuildConfirm {
						a.rebuildMessage = "请先勾选上方确认选项"
					} else {
						a.startJobLocked("重建记录", func() ([]skills.Result, error) {
							return a.svc.Rebuild(true)
						}, nil)
						a.rebuildMessage = ""
					}
				}
			})
		})

		// Card 2: Interrupted recovery & summary
		Card(c, t).Grow(1).Children(func() {
			SectionTitleWithDesc(c, t, "中断操作恢复", "依据意图记录与磁盘现场完成或回滚中断的安装、卸载操作")
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
				variant := "success"
				label := "无待恢复操作"
				if a.pendingCount > 0 {
					variant = "warning"
					label = fmt.Sprintf("待恢复操作：%d 项", a.pendingCount)
				}
				StatusBadge(c, t, label, variant)
			})
			MutedText(c, t, "恢复受阻时会保留原目录备份路径和恢复记录，避免丢失用户原有文件。")
			ui.Row(c).FillWidth().Gap(SpacingS).Children(func() {
				if ShadButton(c, t, "执行中断恢复", "secondary").Clicked() {
					a.startJobLocked("恢复中断操作", func() ([]skills.Result, error) {
						return a.svc.RecoverPending(), nil
					}, nil)
				}
				if ShadButton(c, t, "管理仓库源", "outline").Clicked() {
					a.tab = 3
				}
			})

			DividerThemed(c, t)
			ui.Text(c, "数据概览").FontSize(FontSizeS).FontWeight(600).TextColor(t.Text)
			ui.Row(c).Gap(SpacingS).Children(func() {
				OutlineTag(c, t, fmt.Sprintf("%d Skills", len(a.skills)))
				OutlineTag(c, t, fmt.Sprintf("%d 目标目录", len(a.targets)))
				OutlineTag(c, t, fmt.Sprintf("%d 安装记录", len(a.installations)))
			})
		})
	})
}
