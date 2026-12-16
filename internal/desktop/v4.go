package desktop

import (
	_ "embed"
	"fmt"
	"github.com/egoist/mygo/ui"
	"skills-hub/internal/skills"
	"slices"
)

//go:embed processor.svg
var processorSVG []byte

var v4Processor = ui.MustParseSVG(processorSVG)
var v4Logo = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="36" height="36" viewBox="0 0 36 36" fill="#3056da"><path d="M18 1 35 10 18 19 1 10Z"/><path fill="#19a995" d="M1 18l5-3 12 6.4L30 15l5 3-17 9Z"/><path d="M1 26l5-3 12 6.4L30 23l5 3-17 9Z"/></svg>`))

func v4Theme() Theme {
	t := LightTheme()
	t.Background = ui.RGB(255, 255, 255)
	t.Sidebar = ui.RGB(242, 245, 252)
	t.Card2 = ui.RGB(248, 249, 253)
	t.Muted = ui.RGB(239, 242, 250)
	t.Border = ui.RGB(222, 227, 239)
	t.Line = ui.RGB(233, 237, 246)
	t.BorderInput = ui.RGB(208, 216, 232)
	t.Text = ui.RGB(25, 35, 60)
	t.TextMuted = ui.RGB(75, 89, 116)
	t.TextSubtle = ui.RGB(91, 106, 134)
	t.Accent = ui.RGB(45, 83, 215)
	t.AccentHover = ui.RGB(34, 66, 183)
	t.AccentPressed = ui.RGB(27, 49, 148)
	t.AccentSoft = ui.RGB(226, 234, 255)
	t.AccentBorder = ui.RGB(188, 205, 255)
	t.Selection = t.AccentSoft
	t.Success, t.SuccessSoft = ui.RGB(0, 117, 102), ui.RGB(232, 246, 238)
	t.Warning, t.WarningSoft = ui.RGB(169, 101, 16), ui.RGB(255, 244, 223)
	t.Danger, t.DangerSoft = ui.RGB(194, 49, 73), ui.RGB(254, 238, 236)
	return t
}

func v4Title(c *ui.Context, t Theme, text string) {
	ui.Text(c, text).FontSize(26).FontWeight(650).TextColor(t.Text)
}

func v4RepoType(kind string) string {
	switch kind {
	case "git":
		return "Git"
	case "svn":
		return "SVN"
	default:
		return "本地目录"
	}
}

func (a *App) renderV4Repo(c *ui.Context) {
	if a.svc == nil {
		return
	}
	t := a.theme
	p := a.svc.Profile()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		v4Title(c, t, "源仓库")
		ui.Spacer(c).Grow(1)
		if ShadButton(c, t, "切换源", "outline").Clicked() && !a.busy {
			a.pickSource()
		}
	})
	Card(c, t).FillWidth().Children(func() {
		SectionHeader(c, t, "当前源文件夹")
		MutedText(c, t, valueOr(a.config.RepoSource, "尚未选择源文件夹"))
		if a.config.RepoSource != "" {
			StatusBadge(c, t, v4RepoType(string(p.RepoType)), "success")
			DividerThemed(c, t)
			SectionHeader(c, t, "源目录监听")
			MutedText(c, t, "整项新增后默认不勾选，整项删除后清理受管链接。")
		}
	})
	if a.config.RepoSource != "" {
		Card(c, t).FillWidth().Children(func() { a.renderRemote(c, t) })
	}
}

func (a *App) renderV4Detail(c *ui.Context) {
	if !a.detailOpen || a.svc == nil {
		return
	}
	t := a.theme
	ui.DialogBase(c, &a.detailOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(t.Overlay)
		panel.Absolute().Right(0).Top(0).Bottom(0).Width(565).Background(t.Card).Children(func() {
			ui.Row(c).FillWidth().Height(70).PaddingX(25).AlignItems(ui.Center).Children(func() {
				label := "技能详情"
				if a.editMode == 1 {
					label = "新建 Skill"
				} else if a.editMode != 0 {
					label = "编辑 Skill"
				}
				SectionHeader(c, t, label).Grow(1)
				if ShadButtonSm(c, t, "×", "ghost").Clicked() {
					a.detailOpen = false
					a.editMode = 0
				}
			})
			DividerThemed(c, t)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(25).Gap(15).Children(func() { a.renderWorkbenchDetail(c) })
			})
			if skill, ok := a.svc.Skill(a.selected); ok && a.editMode == 0 {
				DividerThemed(c, t)
				ui.Row(c).FillWidth().PaddingX(25).Height(75).Gap(10).AlignItems(ui.Center).Children(func() {
					if ShadButtonSm(c, t, "删除", "danger").Clicked() {
						a.deleteOpen = true
						a.deleteMessage = ""
					}
					ui.Spacer(c).Grow(1)
					if ShadButton(c, t, "重命名", "outline").Clicked() {
						a.renameOpen = true
						a.renameValue = skill.Name
						a.renameMessage = ""
					}
					if ShadButton(c, t, "编辑 Skill", "primary").Clicked() {
						a.beginEditFileLocked(skill.ID, skills.SkillFileName)
					}
				})
			}
		})
	})
}

func (a *App) renderV4Directories(c *ui.Context) {
	if a.svc == nil {
		return
	}
	t := a.theme
	p := a.svc.Profile()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		v4Title(c, t, "同步目录")
		ui.Spacer(c).Grow(1)
		if ShadButton(c, t, "＋ 添加目录", "primary").Clicked() {
			a.directoryForm = true
		}
	})
	ui.Row(c).FillWidth().Padding(14).Radius(9).Background(t.Sidebar).Children(func() {
		MutedText(c, t, fmt.Sprintf("已授权 %d 个目录。当前源中已勾选的 %d 个 Skills 将同步到所有已授权目录。", len(p.EligibleTargetIDs), len(p.SelectedSkillIDs)))
	})
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(18).Children(func() {
			for _, scope := range []skills.Scope{skills.UserScope, skills.ProjectScope} {
				var directories []skills.AgentDirectory
				for _, d := range a.config.Directories {
					if d.Scope == scope {
						directories = append(directories, d)
					}
				}
				if len(directories) == 0 {
					continue
				}
				SectionHeader(c, t, scopeText(scope)+"目录")
				Card(c, t).FillWidth().Children(func() {
					for i, d := range directories {
						if i > 0 {
							DividerThemed(c, t)
						}
						eligible := slices.Contains(p.EligibleTargetIDs, d.ID)
						ui.Row(c).FillWidth().Height(58).Gap(13).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconFolder).Size(18, 18).TextColor(t.Text)
							ui.Column(c).Grow(1).Gap(3).Children(func() {
								ui.Text(c, d.Agent).FontWeight(600).TextColor(t.Text)
								MutedText(c, t, d.Path).Ellipsis(d.Path)
							})
							label, style := "授予资格", "ghost"
							if eligible {
								label, style = "撤销资格", "danger"
								StatusBadge(c, t, "已授权", "success")
							} else {
								StatusBadge(c, t, "未授权", "default")
							}
							if ShadButtonSm(c, t, "更换", "outline").Clicked() && !a.busy {
								a.replaceDirectoryID = d.ID
								a.replaceDirectoryPath = ""
								a.browseIntoLocked(&a.replaceDirectoryPath, "选择新的同步目录")
							}
							if ShadButtonSm(c, t, label, style).Clicked() && !a.busy && a.svc.HasStore() {
								a.eligibilityDirectory = d
								a.eligibilityOpen = true
							}
						})
					}
				})
			}
		})
	})
	if a.directoryForm {
		ui.DialogBase(c, &a.directoryForm, func(back, panel ui.Element) {
			back.Background(t.Overlay)
			panel.Width(760).Height(520).Padding(24).Radius(16).Background(t.Card).Children(func() { a.renderDirectories(c) })
		})
	}
	if a.eligibilityOpen || a.replaceDirectoryPath != "" {
		a.renderV4DirectoryImpact(c)
	}
}

func (a *App) renderV4DirectoryImpact(c *ui.Context) {
	t := a.theme
	replacement := a.replaceDirectoryPath
	directory := a.eligibilityDirectory
	if replacement != "" {
		for _, d := range a.config.Directories {
			if d.ID == a.replaceDirectoryID {
				directory = d
				break
			}
		}
	}
	eligible := slices.Contains(a.svc.Profile().EligibleTargetIDs, directory.ID)
	title := "授予同步资格"
	if eligible {
		title = "撤销同步资格"
	}
	if replacement != "" {
		title = "确认更换目录"
	}
	open := true
	ShadDialog(c, t, &open, 510, func() {
		SectionHeader(c, t, title)
		MutedText(c, t, directory.Path)
		if replacement != "" {
			MutedText(c, t, "新目录 · "+replacement)
		}
		if eligible {
			MutedText(c, t, "将核验并清理该目录中的受管链接。")
			ui.Scroll(c).MaxHeight(230).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					for _, record := range a.installations {
						if record.TargetID == directory.ID {
							SubtleText(c, t, record.LinkPath)
						}
					}
				})
			})
		}
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			ui.Spacer(c).Grow(1)
			if ShadButton(c, t, "取消", "outline").Clicked() {
				open = false
			}
			if ShadButton(c, t, "确认", "primary").Clicked() && !a.busy {
				a.startJobLocked(title, func() ([]skills.Result, error) {
					if replacement != "" {
						updated := directory
						updated.ID = ""
						updated.Path = replacement
						return a.svc.RegisterSyncDirectory(updated, directory.ID)
					}
					return a.svc.SetTargetEligibility(directory.ID, !eligible)
				}, nil)
				open = false
			}
		})
	})
	if !open {
		a.eligibilityOpen = false
		a.replaceDirectoryPath = ""
		a.replaceDirectoryID = ""
	}
}

func (a *App) renderV4SkillActions(c *ui.Context) {
	if !a.skillActionsOpen || a.svc == nil {
		return
	}
	skill, ok := a.svc.Skill(a.selected)
	if !ok {
		a.skillActionsOpen = false
		return
	}
	t := a.theme
	ShadDialog(c, t, &a.skillActionsOpen, 320, func() {
		SectionHeader(c, t, skill.Name)
		if ShadButton(c, t, "查看详情", "outline").Clicked() {
			a.skillActionsOpen = false
			a.detailOpen = true
		}
		if ShadButton(c, t, "编辑", "outline").Clicked() {
			a.skillActionsOpen = false
			a.detailOpen = true
			a.beginEditFileLocked(skill.ID, skills.SkillFileName)
		}
		if ShadButton(c, t, "重命名", "outline").Clicked() {
			a.skillActionsOpen = false
			a.renameOpen = true
			a.renameValue = skill.Name
			a.renameMessage = ""
		}
		if ShadButton(c, t, "删除", "danger").Clicked() {
			a.skillActionsOpen = false
			a.deleteOpen = true
			a.deleteMessage = ""
		}
	})
}
