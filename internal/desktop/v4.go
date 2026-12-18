package desktop

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"skills-hub/internal/agentdirs"
	"skills-hub/internal/platform"
	"skills-hub/internal/skills"
	"skills-hub/internal/vcs"
)

//go:embed processor.svg
var processorSVG []byte

var v4Processor = ui.MustParseSVG(processorSVG)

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
	ui.Row(c).FillWidth().Height(46).AlignItems(ui.Center).Children(func() {
		v4Title(c, t, "设置")
	})
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(20).PaddingBottom(24).Children(func() {
			// Section 1: 技能仓库（路径、Git/SVN 状态、远端检查）
			Card(c, t).FillWidth().Gap(16).Children(func() {
				ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
					ui.Row(c).
						Size(40, 40).
						Radius(RadiusM).
						Background(t.Card2).
						Border(1, t.Border).
						Center().
						Shrink(0).
						Children(func() {
							ui.Icon(c, iconFolder).Size(18, 18).TextColor(t.Text)
						})
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							SectionHeader(c, t, "技能仓库")
							if a.config.RepoSource != "" {
								badgeStyle := "default"
								if p.RepoType == vcs.Git || p.RepoType == vcs.SVN {
									badgeStyle = "success"
								}
								StatusBadge(c, t, v4RepoType(string(p.RepoType)), badgeStyle)
							}
						})
						MutedText(c, t, valueOr(a.config.RepoSource, "尚未选择技能库")).MaxLines(1)
					})
					pickLabel, pickVariant := "重新选择目录", "outline"
					if a.config.RepoSource == "" {
						pickLabel, pickVariant = "选择本地文件夹", "primary"
					}
					if drawerActionButton(c, t, iconFolder, pickLabel, pickVariant).Clicked() && !a.busy {
						a.pickSource()
					}
				})

				if a.config.RepoSource != "" && (p.RepoType == vcs.Git || p.RepoType == vcs.SVN) {
					if a.vcsStatusSource != a.config.RepoSource {
						a.vcsStatusSource = a.config.RepoSource
						a.vcsStatusOutput = ""
						a.vcsStatusChecked = false
					}
					if a.remoteIntervalSource != a.config.RepoSource {
						a.remoteIntervalSource = a.config.RepoSource
						a.remoteIntervalInput = strconv.Itoa(p.RemoteCheckIntervalMinutes)
					}
					statusTitle := "Git 状态"
					if p.RepoType == vcs.SVN {
						statusTitle = "SVN 状态"
					}
					remoteStatus := p.RemoteStatus

					DividerThemed(c, t)
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, statusTitle).FontSize(FontSizeM).FontWeight(600).TextColor(t.Text)
								if remoteStatus.State == skills.RemoteUpdatesAvailable {
									StatusBadge(c, t, "远端有更新", "info")
								}
							})
							if !remoteStatus.CheckedAt.IsZero() {
								SubtleText(c, t, "最近远端检查 "+remoteStatus.CheckedAt.Local().Format("2006-01-02 15:04"))
							}
						})
						statusBtnLabel := "查看状态"
						if a.vcsStatusChecked {
							statusBtnLabel = "刷新状态"
						}
						if drawerActionButton(c, t, nil, statusBtnLabel, "outline").Clicked() && !a.busy {
							a.startTaskLocked("查看"+statusTitle, func() error {
								_, out, err := a.svc.RepoVCSStatus(context.Background())
								if err != nil {
									return err
								}
								a.mu.Lock()
								a.vcsStatusOutput = out
								a.vcsStatusChecked = true
								a.mu.Unlock()
								return nil
							}, nil)
						}
						if drawerActionButton(c, t, nil, "检查远端", "outline").Clicked() && !a.busy {
							a.startTaskLocked("检查远端", func() error { return a.svc.CheckRemote(context.Background()) }, nil)
						}
						if remoteStatus.State == skills.RemoteUpdatesAvailable && drawerActionButton(c, t, iconDownload, "拉取更新", "primary").Clicked() && !a.busy {
							a.updateRemoteLocked()
						}
					})

					if a.vcsStatusChecked {
						Panel(c, t).FillWidth().Children(func() {
							if strings.TrimSpace(a.vcsStatusOutput) == "" {
								MutedText(c, t, "工作区干净，无本地变更。")
							} else {
								ui.Scroll(c).MaxHeight(180).FillWidth().Children(func() {
									ui.Text(c, a.vcsStatusOutput).FontSize(FontSizeXS).TextColor(t.Text).LineHeight(1.45)
								})
							}
						})
					}

					DividerThemed(c, t)
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, "远端检查间隔").FontSize(FontSizeM).FontWeight(500).TextColor(t.Text)
							SubtleText(c, t, "定时检测远端仓库更新频率")
						})
						ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
							inputField := ui.TextInput(c, &a.remoteIntervalInput).Width(84).Placeholder("分钟")
							a.remoteIntervalFocused = inputField.Focused()
							SubtleText(c, t, "分钟")
							save := inputField.Submitted() || drawerActionButton(c, t, nil, "保存", "outline").Clicked()
							if save && !a.busy && a.remoteIntervalInput != strconv.Itoa(p.RemoteCheckIntervalMinutes) {
								input := a.remoteIntervalInput
								a.startTaskLocked("保存远端检查间隔", func() error {
									minutes, err := strconv.Atoi(strings.TrimSpace(input))
									if err != nil {
										return errors.New("远端检查间隔必须是正整数分钟")
									}
									return a.svc.SetRemoteCheckInterval(minutes)
								}, nil)
							}
						})
					})
				}
			})

			// Section 2: 本地同步检查
			if a.svc.HasStore() {
				if a.localIntervalSource != a.config.RepoSource {
					a.localIntervalSource = a.config.RepoSource
					a.localIntervalInput = strconv.Itoa(a.svc.LocalSyncIntervalMinutes())
				}
				Card(c, t).FillWidth().Gap(14).Children(func() {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							SectionHeader(c, t, "本地同步检查")
							if !p.LastBackgroundSync.IsZero() {
								SubtleText(c, t, "最近自动同步 "+p.LastBackgroundSync.Local().Format("01-02 15:04"))
							} else {
								SubtleText(c, t, "定时核验本地技能与同步目录状态")
							}
						})
						ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
							inputField := ui.TextInput(c, &a.localIntervalInput).Width(84).Placeholder("分钟")
							SubtleText(c, t, "分钟")
							save := inputField.Submitted() || drawerActionButton(c, t, nil, "保存", "outline").Clicked()
							if save && !a.busy && a.localIntervalInput != strconv.Itoa(a.svc.LocalSyncIntervalMinutes()) {
								input := a.localIntervalInput
								a.startTaskLocked("保存本地同步间隔", func() error {
									minutes, err := strconv.Atoi(strings.TrimSpace(input))
									if err != nil {
										return errors.New("本地同步间隔必须是正整数分钟")
									}
									return a.svc.SetLocalSyncInterval(minutes)
								}, nil)
							}
							if drawerActionButton(c, t, iconSync, "立即同步", "primary").Clicked() && !a.busy {
								a.syncAllLocked()
							}
						})
					})
				})
			}

			// Section 3: 同步目录
			if len(a.config.Directories) > 0 {
				Card(c, t).FillWidth().Gap(12).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						SectionHeader(c, t, "同步目录")
						ui.Spacer(c).Grow(1)
						SubtleText(c, t, fmt.Sprintf("共 %d 个", len(a.config.Directories)))
					})
					ui.Column(c).FillWidth().Children(func() {
						for i, d := range a.config.Directories {
							if i > 0 {
								DividerThemed(c, t)
							}
							ui.Row(c).Key(d.ID).FillWidth().Height(58).Gap(13).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, iconFolder).Size(18, 18).TextColor(t.TextMuted).Shrink(0)
								ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
									ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
										ui.Text(c, d.Agent).FontSize(14).FontWeight(600).TextColor(t.Text)
										if d.Scope == skills.ProjectScope {
											if proj, ok := a.config.ProjectByID(d.ProjectID); ok {
												OutlineTag(c, t, proj.Name)
											}
										}
									})
									MutedText(c, t, d.Path).MaxLines(1)
								})
								if drawerActionButton(c, t, nil, "重新选择目录", "outline").Clicked() && !a.busy {
									a.replaceDirectoryID = d.ID
									a.replaceDirectoryPath = ""
									a.browseIntoLocked(&a.replaceDirectoryPath, "重新选择目录")
								}
								if (d.Discovery == skills.DiscoveryCustom || d.Scope == skills.ProjectScope) &&
									drawerActionButton(c, t, iconTrash, "删除", "danger").Clicked() && !a.busy {
									dirToRemove := d
									hasStore := a.svc.HasStore()
									wasEligible := slices.Contains(p.EligibleTargetIDs, dirToRemove.ID)
									a.startJobLocked("删除目录 "+dirToRemove.Agent, func() ([]skills.Result, error) {
										var results []skills.Result
										if hasStore && wasEligible {
											res, err := a.svc.SetTargetEligibility(dirToRemove.ID, false)
											results = append(results, res...)
											if err != nil {
												return results, err
											}
										}
										err := a.svc.UpdateConfig(func(cfg *skills.Config) error {
											cfg.RemoveDirectory(dirToRemove.ID)
											if dirToRemove.Scope == skills.ProjectScope && dirToRemove.ProjectID != "" {
												hasSibling := false
												for _, other := range cfg.Directories {
													if other.ProjectID == dirToRemove.ProjectID {
														hasSibling = true
														break
													}
												}
												if !hasSibling {
													cfg.RemoveProject(dirToRemove.ProjectID)
												}
											}
											return nil
										})
										return results, err
									}, func() {
										if a.svc.HasStore() {
											a.checks = a.svc.Check(nil, nil)
										}
									})
								}
							})
						}
					})
				})
			}
		})
	})
	if a.replaceDirectoryPath != "" {
		a.renderV4DirectoryImpact(c)
	}
}

func drawerActionButton(c *ui.Context, t Theme, icon *ui.SVG, label, variant string) ui.Element {
	btn := ui.ButtonBase(c).
		Cursor(ui.CursorPointer).
		Height(32).
		PaddingX(11).
		Gap(6).
		Radius(RadiusM).
		AlignItems(ui.Center).
		Shrink(0)

	var bg, hoverBg, pressedBg, fg, border ui.Color
	switch variant {
	case "primary":
		bg, hoverBg, pressedBg, fg, border = t.Accent, t.AccentHover, t.AccentPressed, t.AccentFg, t.Accent
	case "danger":
		bg, hoverBg, pressedBg, fg, border = t.Card, t.DangerSoft, t.DangerSoft, t.Danger, t.DangerBorder
	default:
		bg, hoverBg, pressedBg, fg, border = t.Card, t.Muted, t.SurfacePressed, t.Text, t.BorderInput
	}

	fill := bg
	if btn.Pressed() {
		fill = pressedBg
	} else if btn.Hovered() {
		fill = hoverBg
	}
	btn = btn.Background(fill).Border(1, border)

	return btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(fg)
		}
		ui.Text(c, label).FontSize(FontSizeS).FontWeight(500).TextColor(fg)
	})
}

func (a *App) renderV4EditorDrawer(c *ui.Context) {
	t := a.theme
	isCreate := a.editMode == 1
	headerTitle := "编辑 · " + valueOr(a.editFile, skills.SkillFileName)
	if isCreate {
		headerTitle = "新建技能"
	}

	ui.Row(c).FillWidth().Height(64).PaddingX(24).AlignItems(ui.Center).Children(func() {
		ui.Text(c, headerTitle).Grow(1).MinWidth(0).FontSize(20).FontWeight(650).TextColor(t.Text).MaxLines(1)
		if ShadButtonSm(c, t, "×", "ghost").Clicked() {
			a.detailOpen = false
			a.editMode = 0
			a.editPreview = false
		}
	})
	DividerThemed(c, t)

	if a.editMessage != "" {
		a.pushNoticeLocked(NoticeWarning, a.editMessage, "", nil)
		a.editMessage = ""
	}

	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(24).Gap(18).Children(func() {
			if isCreate {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "技能名称").FontSize(FontSizeS).FontWeight(600).TextColor(t.Text)
						if trimmed := strings.TrimSpace(a.editName); trimmed != "" {
							OutlineTag(c, t, trimmed+"/"+skills.SkillFileName)
						}
					})
					ui.TextInput(c, &a.editName).FillWidth().Placeholder("例如 code-review")
				})
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Text(c, "技能描述").FontSize(FontSizeS).FontWeight(600).TextColor(t.Text)
					ui.TextInput(c, &a.editDesc).FillWidth().Placeholder("简要说明此技能的用途与触发场景")
				})
			}

			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					contentLabel := "文件内容"
					if isCreate || a.editFile == skills.SkillFileName {
						contentLabel = "技能内容"
					}
					ui.Text(c, contentLabel).FontSize(FontSizeS).FontWeight(600).TextColor(t.Text)
					ui.Spacer(c).Grow(1)
					ui.Row(c).Background(t.Muted).Radius(RadiusM).Padding(2).Gap(2).AlignItems(ui.Center).Children(func() {
						for _, tab := range []struct {
							preview bool
							label   string
						}{
							{false, "编辑"},
							{true, "预览"},
						} {
							active := a.editPreview == tab.preview
							btn := ui.ButtonBase(c).
								Cursor(ui.CursorPointer).
								Height(26).
								PaddingX(10).
								Radius(RadiusS).
								AlignItems(ui.Center)
							fg := t.TextMuted
							if active {
								btn = btn.Background(t.Card).Shadow(0, 1, 2, 0, t.ShadowColor)
								fg = t.Text
							} else if btn.Hovered() {
								btn = btn.Background(t.SurfaceHover)
								fg = t.Text
							}
							btn.Children(func() {
								ui.Text(c, tab.label).FontSize(FontSizeXS).FontWeight(500).TextColor(fg)
							})
							if btn.Clicked() {
								a.editPreview = tab.preview
							}
						}
					})
				})

				if !a.editPreview {
					placeholder := "使用 Markdown 编写技能说明、步骤与示例…"
					if !isCreate {
						placeholder = "输入文件内容…"
					}
					ui.TextArea(c, &a.editBody).FillWidth().Lines(14, 28).Placeholder(placeholder)
				} else {
					var previewSrc, skillDir string
					if isCreate {
						previewName := valueOr(strings.TrimSpace(a.editName), "untitled-skill")
						previewSrc = skills.FormatFrontmatter(previewName, strings.TrimSpace(a.editDesc), a.editBody)
					} else {
						if skill, ok := a.svc.Skill(a.selected); ok {
							skillDir = a.svc.SkillDir(skill)
						}
						previewSrc = markdownSource(a.editFile, a.editBody)
					}
					ui.Column(c).
						FillWidth().
						MinHeight(240).
						Background(t.Card2).
						Border(1, t.Border).
						Radius(RadiusM).
						Padding(16).
						Children(func() {
							if strings.TrimSpace(previewSrc) == "" {
								SubtleText(c, t, "暂无内容可预览")
							} else {
								markdown.View(c, previewSrc, a.markdownOptionsLocked(skillDir)).FillWidth()
							}
						})
				}
			})

			if a.editConflict {
				ui.Row(c).
					FillWidth().
					Background(t.WarningSoft).
					Border(1, t.WarningBorder).
					Radius(RadiusM).
					PaddingX(12).
					PaddingY(10).
					Gap(8).
					AlignItems(ui.Center).
					Children(func() {
						ui.Text(c, "检测到外部修改冲突").Grow(1).FontSize(FontSizeS).FontWeight(500).TextColor(t.Warning)
						if ShadButtonSm(c, t, "载入外部版本", "outline").Clicked() && !a.busy {
							a.beginEditFileLocked(a.selected, a.editFile)
						}
						if ShadButtonSm(c, t, "保留我的内容", "primary").Clicked() && !a.busy {
							_, digest, err := a.svc.ReadSkillText(a.selected, a.editFile)
							if err != nil {
								a.pushNoticeLocked(NoticeError, "读取版本失败", err.Error(), nil)
							} else {
								a.editExpected = digest
								a.saveEditorLocked(false)
							}
						}
					})
			}
		})
	})

	DividerThemed(c, t)
	lineCount := 0
	if a.editBody != "" {
		lineCount = strings.Count(a.editBody, "\n") + 1
	}
	runeCount := utf8.RuneCountInString(a.editBody)
	ui.Row(c).FillWidth().PaddingX(24).Height(68).Gap(10).AlignItems(ui.Center).Children(func() {
		SubtleText(c, t, fmt.Sprintf("%d 行 · %d 字", lineCount, runeCount))
		ui.Spacer(c).Grow(1)
		if drawerActionButton(c, t, nil, "取消", "outline").Clicked() {
			if isCreate {
				a.detailOpen = false
			}
			a.editMode = 0
			a.editPreview = false
			a.editMessage = ""
		}
		if !a.editConflict {
			if isCreate {
				if drawerActionButton(c, t, iconPlus, "创建技能", "primary").Clicked() && !a.busy {
					a.saveEditorLocked(false)
				}
			} else {
				if slices.Contains(a.svc.Profile().SelectedSkillIDs, a.selected) {
					if drawerActionButton(c, t, iconSync, "保存并同步", "outline").Clicked() && !a.busy {
						a.saveEditorLocked(true)
					}
				}
				if drawerActionButton(c, t, iconCheck, "保存", "primary").Clicked() && !a.busy {
					a.saveEditorLocked(false)
				}
			}
		}
	})
}

func (a *App) renderV4Detail(c *ui.Context) {
	if !a.detailOpen || a.svc == nil {
		return
	}
	t := a.theme
	drawer(c, &a.detailOpen, t.Overlay, 640, func(panel ui.Element) {
		panel.Background(t.Card).Border(1, t.Border).Children(func() {
			if a.editMode != 0 {
				a.renderV4EditorDrawer(c)
				return
			}

			skill, ok := a.svc.Skill(a.selected)
			if !ok {
				ui.Row(c).FillWidth().Height(64).PaddingX(24).AlignItems(ui.Center).Children(func() {
					SectionHeader(c, t, "技能详情").Grow(1)
					if ShadButtonSm(c, t, "×", "ghost").Clicked() {
						a.detailOpen = false
					}
				})
				DividerThemed(c, t)
				EmptyState(c, t, "暂无 Skill", "")
				return
			}

			isSaved := slices.Contains(a.svc.Profile().SelectedSkillIDs, skill.ID)
			summary := a.skillRelationSummaryLocked(skill, isSaved)
			syncLabel, syncVariant, _ := a.skillSyncStatusLocked(skill, isSaved, summary)

			ui.Column(c).FillWidth().PaddingX(24).PaddingTop(20).PaddingBottom(16).Gap(12).Background(t.Card).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, skill.Name).
						Grow(1).
						MinWidth(0).
						FontSize(20).
						FontWeight(650).
						TextColor(t.Text).
						MaxLines(1)
					ui.Row(c).Shrink(0).AlignItems(ui.Center).Children(func() {
						StatusBadge(c, t, syncLabel, syncVariant)
					})
					closeBtn := ShadButtonSm(c, t, "×", "ghost")
					closeBtn.Shrink(0)
					if closeBtn.Clicked() {
						a.detailOpen = false
						a.editMode = 0
					}
				})
				if skill.Description != "" {
					MutedText(c, t, skill.Description).LineHeight(1.5)
				}
				summaryBtn := ui.ButtonBase(c).
					Cursor(ui.CursorPointer).
					FillWidth().
					Background(t.Card2).
					Border(1, t.Border).
					Radius(RadiusM).
					PaddingX(10).
					PaddingY(7).
					Gap(8).
					AlignItems(ui.Center)
				if summaryBtn.Hovered() {
					summaryBtn = summaryBtn.Background(t.SurfaceHover)
				}
				summaryBtn.Children(func() {
					ui.Icon(c, iconFolder).Size(13, 13).TextColor(t.TextMuted).Shrink(0)
					var summaryText string
					switch {
					case summary.EnabledCount == 0 && summary.LinkedCount == 0:
						summaryText = "尚未配置或开启同步目录"
					case summary.EnabledCount > 0:
						summaryText = fmt.Sprintf("已同步 %d/%d 个启用目录", summary.HealthyCount, summary.EnabledCount)
					default:
						summaryText = fmt.Sprintf("已关联 %d 个目录", summary.LinkedCount)
					}
					ui.Text(c, summaryText).FontSize(FontSizeXS).FontWeight(500).TextColor(t.Text).Shrink(0)
					if summary.IssueCount > 0 {
						StatusBadge(c, t, fmt.Sprintf("%d 项异常", summary.IssueCount), "danger")
					}
					var names []string
					for _, link := range summary.Links {
						if link.Installation != nil || link.Enabled {
							names = append(names, link.ChipLabel)
						}
					}
					if len(names) > 0 {
						SubtleText(c, t, strings.Join(names, " · ")).Grow(1).MinWidth(0).MaxLines(1)
					} else {
						ui.Spacer(c).Grow(1)
					}
					SubtleText(c, t, "查看详情 ›").Shrink(0)
				})
				if summaryBtn.Clicked() {
					a.detailTab = 2
				}
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).PaddingTop(2).Children(func() {
					editTarget := a.detailPath
					if editTarget == "" {
						editTarget = skills.SkillFileName
					}
					if drawerActionButton(c, t, iconEdit, "编辑", "primary").Clicked() {
						a.beginEditFileLocked(skill.ID, editTarget)
					}
					if drawerActionButton(c, t, iconRename, "重命名", "outline").Clicked() {
						a.renameOpen = true
						a.renameValue = skill.Name
						a.renameMessage = ""
					}
					if drawerActionButton(c, t, iconUpload, "导入文件", "outline").Clicked() && !a.busy {
						go a.pickAttachment(skill.ID)
					}
					if drawerActionButton(c, t, iconUnlink, "去除关联关系", "outline").Clicked() && !a.busy {
						skillID := skill.ID
						var remaining []string
						for _, id := range a.svc.Profile().SelectedSkillIDs {
							if id != skillID {
								remaining = append(remaining, id)
							}
						}
						a.startJobLocked("去除关联关系", func() ([]skills.Result, error) {
							return a.svc.SetSyncSelection(remaining)
						}, func() { a.checks = a.svc.Check(nil, nil) })
					}
					ui.Spacer(c).Grow(1)
					if drawerActionButton(c, t, iconTrash, "删除", "danger").Clicked() {
						a.deleteOpen = true
						a.deleteMessage = ""
					}
				})
			})
			DividerThemed(c, t)
			ui.Column(c).Grow(1).FillWidth().Children(func() {
				a.renderWorkbenchDetail(c)
			})
		})
	})
}

func (a *App) renderV4Directories(c *ui.Context) {
	if a.svc == nil {
		return
	}
	t := a.theme
	p := a.svc.Profile()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			v4Title(c, t, "同步目录")
			MutedText(c, t, "展示自动识别的 Agent 内置技能目录与手动添加的同步目录，开启同步后将自动关联技能。")
		})
		if ShadButton(c, t, "＋ 添加目录", "primary").Clicked() {
			a.openAddDirectoryDrawerLocked()
		}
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
				if scope != skills.UserScope {
					SectionHeader(c, t, scopeText(scope)+"目录")
				}
				Card(c, t).FillWidth().Children(func() {
					for i, d := range directories {
						if i > 0 {
							DividerThemed(c, t)
						}
						enabled := a.directorySyncEnabledLocked(d, p)
						wasEnabled := enabled
						dirSummary := a.directoryRelationSummaryLocked(d)
						ui.Row(c).Key(d.ID).FillWidth().Height(62).Gap(13).AlignItems(ui.Center).Children(func() {
							infoBtn := ui.ButtonBase(c).
								Grow(1).
								MinWidth(0).
								Shrink(1).
								PaddingX(6).
								PaddingY(6).
								Radius(RadiusM).
								Gap(13).
								Justify(ui.Start).
								AlignItems(ui.Center).
								Cursor(ui.CursorPointer)
							if infoBtn.Hovered() {
								infoBtn = infoBtn.Background(t.SurfaceHover)
							}
							infoBtn.Children(func() {
								ui.Icon(c, iconFolder).Size(18, 18).TextColor(t.Text).Shrink(0)
								ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
									ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
										ui.Text(c, d.Agent).FontWeight(600).TextColor(t.Text)
										if d.Scope == skills.ProjectScope {
											if proj, ok := a.config.ProjectByID(d.ProjectID); ok {
												OutlineTag(c, t, proj.Name)
											}
										}
									})
									MutedText(c, t, d.Path).MaxLines(1)
								})
								if a.svc.HasStore() {
									ui.Row(c).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
										if dirSummary.IssueCount > 0 {
											StatusBadge(c, t, fmt.Sprintf("%d 项异常", dirSummary.IssueCount), "danger")
										}
										if enabled {
											if dirSummary.SelectedCount > 0 {
												variant := "success"
												if dirSummary.HealthyCount < dirSummary.SelectedCount {
													variant = "info"
												}
												StatusBadge(c, t, fmt.Sprintf("已同步 %d/%d 项", dirSummary.HealthyCount, dirSummary.SelectedCount), variant)
											} else {
												StatusBadge(c, t, "0 项技能", "default")
											}
										} else if dirSummary.HealthyCount+dirSummary.IssueCount > 0 {
											StatusBadge(c, t, fmt.Sprintf("残留 %d 项", dirSummary.HealthyCount+dirSummary.IssueCount), "warning")
										}
										SubtleText(c, t, "›")
									})
								}
							})
							if infoBtn.Clicked() {
								a.dirDetailID = d.ID
								a.dirDetailOpen = true
							}
							ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
								statusLabel := "不同步"
								statusColor := t.TextMuted
								if enabled {
									statusLabel = "同步"
									statusColor = t.Success
								}
								ui.Text(c, statusLabel).Width(42).FontSize(FontSizeS).FontWeight(500).TextColor(statusColor)
								syncSwitch(c, t, &enabled, a.busy, "同步 "+d.Path)
							})
						})
						if enabled != wasEnabled && !a.busy {
							a.toggleDirectorySyncLocked(d, enabled)
						}
					}
				})
			}
		})
	})
	if a.directoryForm {
		a.renderAddDirectoryDrawer(c)
	}
	if a.eligibilityOpen || a.replaceDirectoryPath != "" {
		a.renderV4DirectoryImpact(c)
	}
}

func (a *App) directorySyncEnabledLocked(d skills.AgentDirectory, p skills.SourceProfile) bool {
	if d.SyncDisabled {
		return false
	}
	if !a.svc.HasStore() {
		return true
	}
	return slices.Contains(p.EligibleTargetIDs, d.ID)
}

func (a *App) toggleDirectorySyncLocked(d skills.AgentDirectory, enabled bool) {
	title := "关闭目录同步"
	if enabled {
		title = "开启目录同步"
	}
	for i := range a.config.Directories {
		if a.config.Directories[i].ID == d.ID {
			a.config.Directories[i].SyncDisabled = !enabled
			break
		}
	}
	hasStore := a.svc.HasStore()
	a.startJobLocked(title, func() ([]skills.Result, error) {
		if err := a.svc.UpdateConfig(func(cfg *skills.Config) error {
			for i := range cfg.Directories {
				if cfg.Directories[i].ID == d.ID {
					cfg.Directories[i].SyncDisabled = !enabled
					break
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
		if !hasStore {
			return nil, nil
		}
		return a.svc.SetTargetEligibility(d.ID, enabled)
	}, func() {
		if a.svc.HasStore() {
			a.checks = a.svc.Check(nil, nil)
		}
	})
}

func (a *App) openAddDirectoryDrawerLocked() {
	a.addDirRoot = ""
	a.addDirDiscovered = nil
	a.addDirSelected = nil
	a.addDirDirect = false
	a.directoryForm = true
}

func (a *App) directoryExistsInConfigLocked(path string) bool {
	for _, existing := range a.config.Directories {
		if platform.SamePath(existing.Path, path) {
			return true
		}
	}
	return false
}

func (a *App) scanAddDirectoryRootLocked(root string) {
	a.addDirRoot = root
	found := agentdirs.DiscoverInDir(root)
	if len(found) > 0 {
		a.addDirDirect = false
		a.addDirDiscovered = found
	} else {
		a.addDirDirect = true
		a.addDirDiscovered = []agentdirs.DiscoveredDir{{
			Agent:      agentdirs.FolderLabel(root),
			Path:       root,
			Exists:     true,
			DirectRoot: true,
		}}
	}
	a.addDirSelected = map[string]bool{}
	for _, item := range a.addDirDiscovered {
		if !a.directoryExistsInConfigLocked(item.Path) && !agentdirs.OverlapsRepo(a.config.RepoSource, item.Path) {
			a.addDirSelected[item.Path] = true
		}
	}
}

func (a *App) pickAddDirectoryRoot() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, Title: "选择目录"})
		if err != nil || len(paths) == 0 {
			return
		}
		a.mu.Lock()
		a.scanAddDirectoryRootLocked(paths[0])
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) renderAddDirectoryDrawer(c *ui.Context) {
	t := a.theme
	drawer(c, &a.directoryForm, t.Overlay, 560, func(panel ui.Element) {
		panel.Background(t.Card).Border(1, t.Border).Children(func() {
			ui.Row(c).FillWidth().Height(64).PaddingX(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "添加同步目录").Grow(1).FontSize(20).FontWeight(650).TextColor(t.Text)
				if ShadButtonSm(c, t, "×", "ghost").Clicked() {
					a.directoryForm = false
				}
			})
			DividerThemed(c, t)

			selectableCount := 0
			selectedCount := 0
			for _, item := range a.addDirDiscovered {
				disabled := a.directoryExistsInConfigLocked(item.Path) || agentdirs.OverlapsRepo(a.config.RepoSource, item.Path)
				if !disabled {
					selectableCount++
					if a.addDirSelected[item.Path] {
						selectedCount++
					}
				}
			}

			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(24).Gap(20).Children(func() {
					if a.addDirRoot == "" {
						ui.Column(c).
							FillWidth().
							Background(t.Card2).
							Border(1, t.Border).
							Radius(RadiusL).
							Padding(32).
							Center().
							Children(func() {
								if ShadButtonIcon(c, t, iconFolder, "选择文件夹", "primary").Clicked() {
									a.pickAddDirectoryRoot()
								}
							})
						return
					}

					ui.Row(c).
						FillWidth().
						Background(t.Card2).
						Border(1, t.Border).
						Radius(RadiusL).
						Padding(16).
						Gap(12).
						AlignItems(ui.Center).
						Children(func() {
							ui.Icon(c, iconFolder).Size(20, 20).TextColor(t.Accent).Shrink(0)
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, filepath.Base(filepath.Clean(a.addDirRoot))).
									FontSize(FontSizeM).
									FontWeight(600).
									TextColor(t.Text).
									MaxLines(1)
								SubtleText(c, t, a.addDirRoot).MaxLines(1)
							})
							if ShadButtonSm(c, t, "重新选择", "outline").Clicked() {
								a.pickAddDirectoryRoot()
							}
						})

					ui.Column(c).FillWidth().Gap(10).Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							heading := "自动发现的 Agent 目录"
							if a.addDirDirect {
								heading = "使用当前文件夹"
							}
							SectionHeader(c, t, heading)
							if !a.addDirDirect {
								StatusBadge(c, t, fmt.Sprint(len(a.addDirDiscovered)), "default")
							}
							ui.Spacer(c).Grow(1)
							if selectableCount > 1 {
								allChecked := selectedCount == selectableCount
								toggleLabel := "全选"
								if allChecked {
									toggleLabel = "取消全选"
								}
								if ShadButtonSm(c, t, toggleLabel, "ghost").Clicked() {
									for _, item := range a.addDirDiscovered {
										if !a.directoryExistsInConfigLocked(item.Path) && !agentdirs.OverlapsRepo(a.config.RepoSource, item.Path) {
											a.addDirSelected[item.Path] = !allChecked
										}
									}
								}
							}
						})

						ui.Column(c).FillWidth().Children(func() {
							DividerThemed(c, t)
							for _, item := range a.addDirDiscovered {
								alreadyAdded := a.directoryExistsInConfigLocked(item.Path)
								overlaps := agentdirs.OverlapsRepo(a.config.RepoSource, item.Path)
								disabled := alreadyAdded || overlaps
								checked := !disabled && a.addDirSelected[item.Path]

								row := ui.Row(c).FillWidth().PaddingX(10).PaddingY(12).Gap(12).AlignItems(ui.Center)
								if !disabled && row.Hovered() {
									row.Background(t.SurfaceHover)
								}
								row.Children(func() {
									if disabled {
										cb := false
										ui.Checkbox(c, &cb, "").Shrink(0).Disabled(true)
									} else {
										ui.Checkbox(c, &checked, "").Shrink(0)
										a.addDirSelected[item.Path] = checked
									}
									ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
										ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
											ui.Text(c, item.Agent).FontSize(14).FontWeight(600).TextColor(t.Text)
											if item.Relative != "" {
												OutlineTag(c, t, item.Relative)
											}
										})
										SubtleText(c, t, item.Path).MaxLines(1)
									})
									ui.Row(c).Shrink(0).AlignItems(ui.Center).Children(func() {
										switch {
										case alreadyAdded:
											StatusBadge(c, t, "已添加", "default")
										case overlaps:
											StatusBadge(c, t, "与技能库重叠", "danger")
										case !item.Exists:
											StatusBadge(c, t, "将自动创建", "info")
										default:
											StatusBadge(c, t, "可添加", "success")
										}
									})
								})
								DividerThemed(c, t)
							}
						})
					})
				})
			})

			DividerThemed(c, t)
			ui.Row(c).FillWidth().PaddingX(24).Height(68).Gap(10).AlignItems(ui.Center).Children(func() {
				if a.addDirRoot != "" {
					MutedText(c, t, fmt.Sprintf("已选择 %d 个目录", selectedCount))
				}
				ui.Spacer(c).Grow(1)
				if drawerActionButton(c, t, nil, "取消", "outline").Clicked() {
					a.directoryForm = false
				}
				confirmLabel := "添加目录"
				if a.svc.HasStore() {
					confirmLabel = "添加并同步"
				}
				confirmVariant := "primary"
				if selectedCount == 0 {
					confirmVariant = "outline"
				}
				if drawerActionButton(c, t, nil, confirmLabel, confirmVariant).Clicked() && selectedCount > 0 && !a.busy {
					a.commitAddDirectoriesLocked()
				}
			})
		})
	})
}

func (a *App) commitAddDirectoriesLocked() {
	root := a.addDirRoot
	direct := a.addDirDirect
	var chosen []agentdirs.DiscoveredDir
	for _, item := range a.addDirDiscovered {
		if a.addDirSelected[item.Path] &&
			!a.directoryExistsInConfigLocked(item.Path) &&
			!agentdirs.OverlapsRepo(a.config.RepoSource, item.Path) {
			chosen = append(chosen, item)
		}
	}
	if len(chosen) == 0 {
		return
	}
	isProject := !direct && !agentdirs.IsHomeDir(root, agentdirs.CurrentEnv())
	hasStore := a.svc.HasStore()
	a.directoryForm = false
	a.addDirRoot = ""
	a.addDirDiscovered = nil
	a.addDirSelected = nil

	a.startJobLocked("添加同步目录", func() ([]skills.Result, error) {
		var projectID string
		if isProject {
			var project skills.Project
			if err := a.svc.UpdateConfig(func(cfg *skills.Config) error {
				var err error
				project, err = cfg.AddProject(filepath.Base(filepath.Clean(root)), root)
				return err
			}); err != nil {
				return nil, err
			}
			projectID = project.ID
		}
		var allResults []skills.Result
		for _, item := range chosen {
			scope := skills.UserScope
			discovery := skills.DiscoveryCustom
			if isProject {
				scope = skills.ProjectScope
				discovery = skills.DiscoveryAuto
			} else if !item.DirectRoot {
				discovery = skills.DiscoveryAuto
			}
			dir := skills.AgentDirectory{
				Agent:     item.Agent,
				Scope:     scope,
				ProjectID: projectID,
				Path:      item.Path,
				Discovery: discovery,
			}
			if hasStore {
				res, err := a.svc.RegisterSyncDirectory(dir, "")
				allResults = append(allResults, res...)
				if err != nil {
					return allResults, err
				}
			} else {
				if err := a.svc.UpdateConfig(func(cfg *skills.Config) error {
					_, err := cfg.AddDirectory(dir)
					return err
				}); err != nil {
					return allResults, err
				}
			}
		}
		return allResults, nil
	}, func() {
		if a.svc.HasStore() {
			a.checks = a.svc.Check(nil, nil)
		}
	})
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
			if drawerActionButton(c, t, nil, "取消", "outline").Clicked() {
				open = false
			}
			if drawerActionButton(c, t, nil, "确认", "primary").Clicked() && !a.busy {
				hasStore := a.svc.HasStore()
				a.startJobLocked(title, func() ([]skills.Result, error) {
					if replacement != "" {
						updated := directory
						updated.ID = ""
						updated.Path = replacement
						if !hasStore {
							err := a.svc.UpdateConfig(func(cfg *skills.Config) error {
								cfg.RemoveDirectory(directory.ID)
								_, err := cfg.AddDirectory(updated)
								return err
							})
							return nil, err
						}
						results, err := a.svc.RegisterSyncDirectory(updated, directory.ID)
						if err != nil {
							return results, err
						}
						_ = a.svc.UpdateConfig(func(cfg *skills.Config) error {
							cfg.RemoveDirectory(directory.ID)
							return nil
						})
						return results, nil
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
