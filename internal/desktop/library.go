package desktop

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"skills-hub/internal/agentdirs"
	"skills-hub/internal/platform"
	"skills-hub/internal/skills"
)

func (a *App) renderLibrary(c *ui.Context) {
	t := a.theme
	if a.svc == nil {
		return
	}
	if a.detailOpen || a.editMode != 0 {
		a.renderDetail(c)
		return
	}

	ready := a.svc.HasStore()
	ui.Column(c).Grow(1).FillHeight().Gap(SpacingL).Children(func() {
		PageHeader(c, t, "技能库", "集中管理本地 Skills，查看来源、版本摘要与各 Agent 安装状态", func() {
			if ShadButtonIcon(c, t, iconDownload, "发现与导入", "outline").Clicked() {
				a.tab = 1
			}
			if ready {
				if ShadButtonIcon(c, t, iconPlus, "新建 Skill", "primary").Clicked() {
					a.beginCreateLocked()
				}
			}
		})

		installed, pending, issues := 0, 0, 0
		for _, skill := range a.skills {
			healthy, attention := false, false
			for _, record := range a.installationsForLocked(skill.ID) {
				healthy = healthy || record.State == skills.InstallHealthy
				attention = attention || record.State != skills.InstallHealthy
			}
			if healthy {
				installed++
			}
			if attention {
				issues++
			}
			if state, _ := a.skillStateLocked(skill); state == "待同步" || state == "未同步" {
				pending++
			}
		}

		// 4 shadcn KPI stat cards
		ui.Row(c).FillWidth().Gap(SpacingM).Children(func() {
			StatCard(c, t, "全部 Skills", fmt.Sprint(len(a.skills)), fmt.Sprintf("%d 个已登记目标", len(a.targets)), t.Accent)
			StatCard(c, t, "已安装", fmt.Sprint(installed), fmt.Sprintf("%d 条受管链接", len(a.installations)), t.Success)
			StatCard(c, t, "待同步", fmt.Sprint(pending), "正文或附件存在变更", t.Info)
			issueDot := t.TextSubtle
			if issues > 0 {
				issueDot = t.Danger
			}
			StatCard(c, t, "需要处理", fmt.Sprint(issues), "冲突、断链或权限异常", issueDot)
		})

		// Sync root callout bar
		ui.Row(c).
			FillWidth().
			PaddingX(14).
			PaddingY(10).
			Gap(SpacingM).
			AlignItems(ui.Center).
			Radius(RadiusL).
			Background(t.Card).
			Border(1, t.Border).
			Children(func() {
				ui.Box(c).Width(3).Height(18).Radius(RadiusFull).Background(t.Accent)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "当前同步根目录").FontSize(FontSizeXS).FontWeight(600).TextColor(t.TextMuted)
					rootText := valueOr(a.config.SyncRoot, "尚未配置同步根目录，请先设置后再导入或创建 Skill")
					ui.Text(c, rootText).FontSize(FontSizeS).TextColor(t.Text).Ellipsis(rootText)
				})
				if ready {
					if ShadButtonSm(c, t, "检查变更", "outline").Clicked() {
						a.startJobLocked("检查全部", func() ([]skills.Result, error) {
							checks := a.svc.Check(nil, nil)
							a.mu.Lock()
							a.checks = checks
							a.mu.Unlock()
							return checkResults(checks), nil
						}, nil)
					}
					if ShadButtonSm(c, t, "立即同步", "primary").Clicked() {
						a.syncAllLocked()
					}
				} else if ShadButtonSm(c, t, "前往目录设置", "primary").Clicked() {
					a.tab = 4
				}
			})

		// Search & filter bar
		ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
			ui.SearchField(c, &a.query).Placeholder("按名称或描述搜索 Skill…").Grow(1)
			agents := []string{"全部 Agent"}
			for _, target := range a.targets {
				if !containsString(agents, target.Agent) {
					agents = append(agents, target.Agent)
				}
			}
			libraryFilter(c, &a.agentFilter, agents, 136)
			scopes := []string{"全部作用域", "用户级", "项目级"}
			scope := scopes[a.scopeFilter]
			ui.Select(c, &scope, scopes).Width(116)
			for i, label := range scopes {
				if scope == label {
					a.scopeFilter = i
				}
			}
			libraryFilter(c, &a.stateFilter, []string{"全部状态", "已同步", "待同步", "未同步", "冲突", "断链"}, 108)
			if a.query != "" || a.agentFilter != "" || a.scopeFilter != 0 || a.stateFilter != "" {
				if ShadButtonSm(c, t, "重置", "ghost").Clicked() {
					a.query = ""
					a.agentFilter = ""
					a.scopeFilter = 0
					a.stateFilter = ""
				}
			}
		})

		// shadcn Data Table
		ui.Column(c).
			FillWidth().
			Grow(1).
			Background(t.Card).
			Border(1, t.Border).
			Radius(RadiusL).
			Shadow(0, 1, 2, 0, t.ShadowColor).
			Children(func() {
				ui.Row(c).FillWidth().PaddingX(14).PaddingY(10).Gap(SpacingS).Background(t.Card2).Children(func() {
					ui.Text(c, "Skill / 描述").FontSize(FontSizeXS).FontWeight(600).TextColor(t.TextMuted).Grow(1)
					for i, heading := range []string{"安装 Agent", "作用域", "状态", "版本", "操作"} {
						ui.Text(c, heading).FontSize(FontSizeXS).FontWeight(600).TextColor(t.TextMuted).Width(skillTableWidths[i])
					}
				})
				DividerThemed(c, t)
				ui.Scroll(c).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Children(func() {
						filtered := a.filteredLocked()
						if len(filtered) == 0 {
							title := "暂无 Skill"
							desc := "点击右上角“发现与导入”扫描本机目录，或“新建 Skill”直接创建。"
							if len(a.skills) > 0 {
								title = "没有匹配的 Skill"
								desc = "请尝试调整搜索关键词或筛选条件。"
							}
							EmptyState(c, t, title, desc)
						}
						for idx, skill := range filtered {
							a.renderSkillRow(c, skill)
							if idx < len(filtered)-1 {
								DividerThemed(c, t)
							}
						}
					})
				})
			})
	})
}

func libraryFilter(c *ui.Context, filter *string, options []string, width float32) {
	selected := *filter
	if !containsString(options, selected) {
		selected = options[0]
	}
	ui.Select(c, &selected, options).Width(width)
	*filter = selected
	if selected == options[0] {
		*filter = ""
	}
}

var skillTableWidths = [...]float32{128, 86, 78, 52, 118}

func (a *App) renderSkillRow(c *ui.Context, skill skills.Skill) {
	t := a.theme
	var agents, scopes []string
	for _, record := range a.installationsForLocked(skill.ID) {
		if !containsString(agents, record.Agent) {
			agents = append(agents, record.Agent)
		}
		scope := scopeText(record.Scope)
		if !containsString(scopes, scope) {
			scopes = append(scopes, scope)
		}
	}
	version := "—"
	if v, ok := a.svc.Version(skill.ID); ok {
		version = fmt.Sprintf("v%d", v.Revision)
	}

	row := ui.Row(c).FillWidth().PaddingX(14).PaddingY(11).Gap(SpacingS).AlignItems(ui.Center)
	if row.Hovered() {
		row = row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, skill.Name).FontSize(FontSizeM).FontWeight(600).TextColor(t.Text).Ellipsis(skill.Name)
			if skill.Description != "" {
				MutedText(c, t, skill.Description).Ellipsis(skill.Description)
			}
		})
		for i, label := range []string{strings.Join(agents, " · "), strings.Join(scopes, " · ")} {
			label = valueOr(label, "—")
			MutedText(c, t, label).Width(skillTableWidths[i]).Ellipsis(label)
		}
		ui.Row(c).Width(skillTableWidths[2]).AlignItems(ui.Center).Children(func() {
			state, _ := a.skillStateLocked(skill)
			StatusBadge(c, t, state, stateColor(state))
		})
		ui.Row(c).Width(skillTableWidths[3]).AlignItems(ui.Center).Children(func() {
			OutlineTag(c, t, version)
		})
		ui.Row(c).Width(skillTableWidths[4]).Gap(6).AlignItems(ui.Center).Children(func() {
			if ShadButtonSm(c, t, "详情", "outline").Clicked() {
				a.selectSkillLocked(skill.ID)
				a.detailOpen = true
			}
			if ShadButtonSm(c, t, "安装", "secondary").Clicked() {
				a.installSkills = map[string]bool{skill.ID: true}
				a.refreshInstallPreviewLocked()
				a.tab = 2
			}
		})
	})
}

func (a *App) filteredLocked() []skills.Skill {
	query := strings.ToLower(strings.TrimSpace(a.query))
	var out []skills.Skill
	for _, skill := range a.skills {
		if query != "" &&
			!strings.Contains(strings.ToLower(skill.Name), query) &&
			!strings.Contains(strings.ToLower(skill.Description), query) {
			continue
		}
		if a.agentFilter != "" || a.scopeFilter != 0 {
			matched := false
			for _, record := range a.installations {
				if record.SkillID != skill.ID {
					continue
				}
				target, ok := a.targetLocked(record.TargetID)
				if !ok {
					continue
				}
				if a.agentFilter != "" && target.Agent != a.agentFilter {
					continue
				}
				if a.scopeFilter == 1 && target.Scope != skills.UserScope {
					continue
				}
				if a.scopeFilter == 2 && target.Scope != skills.ProjectScope {
					continue
				}
				matched = true
				break
			}
			if !matched {
				continue
			}
		}
		if a.stateFilter != "" {
			state, _ := a.skillStateLocked(skill)
			if state != a.stateFilter {
				continue
			}
		}
		out = append(out, skill)
	}
	return out
}

func (a *App) targetLocked(id string) (skills.Target, bool) {
	for _, target := range a.targets {
		if target.ID == id {
			return target, true
		}
	}
	return skills.Target{}, false
}

func (a *App) skillStateLocked(skill skills.Skill) (string, skills.Status) {
	for _, check := range a.checks {
		if check.SkillID == skill.ID && check.Changed {
			return "待同步", skills.StatusRetry
		}
	}
	for _, record := range a.installations {
		if record.SkillID != skill.ID {
			continue
		}
		switch record.State {
		case skills.InstallConflict:
			return "冲突", skills.StatusConflict
		case skills.InstallBroken, skills.InstallMissing:
			return "断链", skills.StatusBrokenLink
		}
	}
	if _, ok := a.svc.Version(skill.ID); ok {
		return "已同步", skills.StatusOK
	}
	return "未同步", skills.StatusRetry
}

func (a *App) renderDetail(c *ui.Context) {
	t := a.theme
	ui.Column(c).Grow(1).FillHeight().Gap(SpacingM).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
			if ShadButtonIcon(c, t, iconChevronLeft, "返回技能库", "outline").Clicked() {
				a.detailOpen = false
				a.editMode = 0
				a.editMessage = ""
			}
		})

		if a.selected == "" {
			if a.editMode != 0 {
				ui.Scroll(c).Grow(1).FillWidth().Children(func() {
					a.renderEditor(c)
				})
				return
			}
			Card(c, t).FillWidth().Children(func() {
				EmptyState(c, t, "未选择 Skill", "返回技能库列表选择一个 Skill 查看详情、附件与安装状态。")
			})
			return
		}

		skill, ok := a.svc.Skill(a.selected)
		if !ok {
			Card(c, t).FillWidth().Children(func() {
				EmptyState(c, t, "该 Skill 已不存在", "可能已被删除，请返回技能库列表。")
			})
			return
		}

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(SpacingL).Children(func() {
				// Header overview card
				Card(c, t).FillWidth().Children(func() {
					state, _ := a.skillStateLocked(skill)
					version, versioned := a.svc.Version(skill.ID)

					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
						ui.Text(c, skill.Name).FontSize(FontSizeXL).FontWeight(700).TextColor(t.Text)
						StatusBadge(c, t, state, stateColor(state))
						if versioned {
							OutlineTag(c, t, fmt.Sprintf("修订 v%d", version.Revision))
							OutlineTag(c, t, "MD5 "+shortMD5(version.MD5))
						}
						ui.Spacer(c).Grow(1)
						if ShadButtonSm(c, t, "同步", "primary").Clicked() {
							a.startJobLocked("同步 "+skill.Name, func() ([]skills.Result, error) {
								report := a.svc.Sync(skills.SyncOptions{SkillIDs: []string{skill.ID}})
								return syncResults(report), nil
							}, func() { a.checks = a.svc.Check(nil, nil) })
						}
						if ShadButtonSm(c, t, "检查", "outline").Clicked() {
							a.startJobLocked("检查 "+skill.Name, func() ([]skills.Result, error) {
								checks := a.svc.Check([]string{skill.ID}, nil)
								a.mergeChecks(checks)
								return checkResults(checks), nil
							}, nil)
						}
					})

					if skill.Description != "" {
						MutedText(c, t, skill.Description)
					}

					Panel(c, t).FillWidth().Children(func() {
						ui.Row(c).FillWidth().Gap(SpacingL).Children(func() {
							SubtleText(c, t, "稳定 ID: "+skill.ID)
							SubtleText(c, t, "来源: "+valueOr(skill.Source, "本地创建"))
							if versioned {
								SubtleText(c, t, "最近同步: "+timeText(version.SyncedAt))
							}
						})
						SubtleText(c, t, "路径: "+a.svc.SkillDir(skill))
					})

					ui.Row(c).FillWidth().Gap(SpacingS).Children(func() {
						if ShadButtonSm(c, t, "编辑 SKILL.md", "secondary").Clicked() {
							a.beginEditFileLocked(skill.ID, skills.SkillFileName)
						}
						if ShadButtonSm(c, t, "安装到目标", "outline").Clicked() {
							a.installSkills = map[string]bool{skill.ID: true}
							a.refreshInstallPreviewLocked()
							a.detailOpen = false
							a.tab = 2
						}
						if ShadButtonSm(c, t, "改名", "outline").Clicked() {
							a.renameOpen = true
							a.renameValue = skill.Name
							a.renameReplace = false
							a.renameMessage = ""
						}
						ui.Spacer(c).Grow(1)
						if ShadButtonSm(c, t, "删除 Skill", "destructive").Clicked() {
							a.deleteOpen = true
							a.deleteMessage = ""
						}
					})
				})

				// Editor card when editing or creating
				if a.editMode != 0 {
					a.renderEditor(c)
				}

				// Files & attachments card
				Card(c, t).FillWidth().Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						SectionTitleWithDesc(c, t, "文件与附件", "包含 SKILL.md 正文及所有附属文本或二进制文件")
						ui.Spacer(c).Grow(1)
						if ShadButtonSm(c, t, "+ 添加附件", "outline").Clicked() {
							go a.pickAttachment(skill.ID)
						}
					})
					DividerThemed(c, t)
					for _, file := range a.files {
						file := file
						ui.Row(c).
							FillWidth().
							Background(t.Card2).
							Border(1, t.Border).
							Radius(RadiusM).
							PaddingX(12).
							PaddingY(8).
							Gap(SpacingS).
							AlignItems(ui.Center).
							Children(func() {
								ui.Icon(c, iconFile).Size(14, 14).TextColor(t.TextMuted)
								ui.Text(c, file.Path).FontSize(FontSizeS).FontWeight(500).TextColor(t.Text).Grow(1)
								SubtleText(c, t, sizeText(file.Size))
								if file.Binary {
									OutlineTag(c, t, "二进制")
								} else if file.Path != skills.SkillFileName {
									if ShadButtonSm(c, t, "编辑", "outline").Clicked() {
										a.beginEditFileLocked(skill.ID, file.Path)
									}
								}
								if file.Path != skills.SkillFileName {
									if ShadButtonSm(c, t, "删除", "ghost").Clicked() {
										path := file.Path
										a.startTaskLocked("删除 "+path, func() error {
											return a.svc.RemoveAttachment(skill.ID, path)
										}, nil)
									}
								}
							})
					}
					if a.editMode == 0 && a.detailText != "" {
						Panel(c, t).FillWidth().Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
								ui.Text(c, "SKILL.md 预览").FontSize(FontSizeXS).FontWeight(600).TextColor(t.TextMuted)
								ui.Spacer(c).Grow(1)
								if a.detailMD5 != "" {
									SubtleText(c, t, "MD5 "+shortMD5(a.detailMD5))
								}
							})
							ui.Text(c, a.detailText).FontSize(FontSizeS).TextColor(t.Text)
						})
					}
				})

				// Installation targets card
				Card(c, t).FillWidth().Children(func() {
					SectionTitleWithDesc(c, t, "受管安装状态", "仅卸载当前目标的受管链接，不影响同步目录与其他 Agent")
					DividerThemed(c, t)
					records := a.installationsForLocked(skill.ID)
					if len(records) == 0 {
						MutedText(c, t, "尚未安装到任何目标，可点击上方“安装到目标”进行分发。")
					}
					for _, record := range records {
						record := record
						ui.Row(c).
							FillWidth().
							Background(t.Card2).
							Border(1, t.Border).
							Radius(RadiusM).
							PaddingX(12).
							PaddingY(9).
							Gap(SpacingS).
							AlignItems(ui.Center).
							Children(func() {
								label := record.Agent
								if target, ok := a.targetLocked(record.TargetID); ok {
									label = joinNonEmpty(target.Agent, scopeText(target.Scope))
								}
								ui.Text(c, label).FontSize(FontSizeS).FontWeight(500).TextColor(t.Text).Width(148)
								MutedText(c, t, record.LinkPath).Grow(1).Ellipsis(record.LinkPath)
								StatusBadge(c, t, installStateText(record.State), installStateColor(record.State))
								if ShadButtonSm(c, t, "卸载", "outline").Clicked() {
									a.startJobLocked("卸载 "+skill.Name, func() ([]skills.Result, error) {
										return []skills.Result{a.svc.Uninstall(skill.ID, record.TargetID)}, nil
									}, nil)
								}
							})
					}
				})
			})
		})
	})
}

func (a *App) installationsForLocked(skillID string) []skills.Installation {
	var records []skills.Installation
	for _, record := range a.installations {
		if record.SkillID == skillID {
			records = append(records, record)
		}
	}
	return records
}

func (a *App) beginCreateLocked() {
	a.editMode = 1
	a.editName = ""
	a.editDesc = ""
	a.editBody = ""
	a.editFile = skills.SkillFileName
	a.editExpected = ""
	a.editMessage = ""
}

func (a *App) beginEditFileLocked(skillID, rel string) {
	text, digest, err := a.svc.ReadSkillText(skillID, rel)
	if err != nil {
		a.editMessage = err.Error()
		return
	}
	a.editMode = 2
	a.editName = ""
	a.editDesc = ""
	a.editBody = text
	a.editFile = rel
	a.editDigest = digest
	a.editExpected = digest
	a.editMessage = ""
}

func (a *App) renderEditor(c *ui.Context) {
	t := a.theme
	title := "编辑文件 · " + a.editFile
	desc := "保存后标记为待同步；若文件在外部被并发修改，保存时会提示冲突。"
	if a.editMode == 1 {
		title = "新建 Skill"
		desc = "创建包含有效 SKILL.md 的受管 Skill，保存后立即可搜索与安装。"
	}
	Card(c, t).FillWidth().Children(func() {
		SectionTitleWithDesc(c, t, title, desc)
		DividerThemed(c, t)
		if a.editMode == 1 {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, "Skill 名称").FontSize(FontSizeS).FontWeight(500).TextColor(t.Text)
				ui.TextInput(c, &a.editName).FillWidth().Placeholder("例如 code-review")
			})
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, "描述").FontSize(FontSizeS).FontWeight(500).TextColor(t.Text)
				ui.TextInput(c, &a.editDesc).FillWidth().Placeholder("简要说明此 Skill 的用途")
			})
		}
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Text(c, "内容 · "+a.editFile).FontSize(FontSizeS).FontWeight(500).TextColor(t.Text)
			ui.TextArea(c, &a.editBody).FillWidth().Lines(10, 26)
		})
		if a.editMessage != "" {
			ShadAlert(c, t, "", a.editMessage, "warning")
		}
		ui.Row(c).FillWidth().Gap(SpacingS).Children(func() {
			ui.Spacer(c).Grow(1)
			if ShadButton(c, t, "取消", "outline").Clicked() {
				a.editMode = 0
				a.editMessage = ""
			}
			label := "保存更改"
			if a.editMode == 1 {
				label = "创建 Skill"
			}
			if ShadButton(c, t, label, "primary").Clicked() {
				a.saveEditorLocked()
			}
		})
	})
}

func (a *App) saveEditorLocked() {
	name := a.editName
	desc := a.editDesc
	body := a.editBody
	file := a.editFile
	expected := a.editExpected
	mode := a.editMode
	selected := a.selected
	a.editMessage = ""
	switch mode {
	case 1:
		a.startTaskLocked("创建 Skill", func() error {
			_, err := a.svc.CreateSkill(name, desc, body)
			return err
		}, func() { a.editMode = 0 })
	case 2, 3:
		a.startTaskLocked("保存 "+file, func() error {
			_, err := a.svc.SaveSkillText(selected, file, body, expected)
			return err
		}, func() {
			a.editMode = 0
			a.loadDetailLocked()
		})
	}
}

func (a *App) pickAttachment(skillID string) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择附件", Multiple: true})
	if err != nil || len(paths) == 0 {
		return
	}
	a.mu.Lock()
	a.startJobLocked("添加附件", func() ([]skills.Result, error) {
		var results []skills.Result
		for _, path := range paths {
			name, err := a.svc.AddAttachment(skillID, path, false)
			result := skills.Result{Action: "attach", SkillID: skillID, Path: path, Status: skills.StatusOK, Message: name}
			if err != nil {
				result.Status = skills.StatusForError(err)
				result.Message = err.Error()
			}
			results = append(results, result)
		}
		return results, nil
	}, nil)
	a.mu.Unlock()
	a.invalidate()
}

// renderDiscover renders Tab 1: Discover & Import from local folders or Agent directories.
func (a *App) renderDiscover(c *ui.Context) {
	t := a.theme
	if a.svc == nil {
		ShadAlert(c, t, "配置无法读取", "无法扫描与导入 Skills。", "danger")
		return
	}

	ui.Column(c).Grow(1).FillHeight().Gap(SpacingL).Children(func() {
		PageHeader(c, t, "发现与导入", "扫描本机已登记 Agent 目录或选择任意本地目录，校验并导入完整 Skill", func() {
			if ShadButton(c, t, "管理 Agent 目录", "outline").Clicked() {
				a.tab = 4
			}
			if ShadButtonIcon(c, t, iconDiscover, "扫描已配置目录", "primary").Clicked() {
				a.scanDirectoriesLocked()
			}
		})

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(SpacingL).Children(func() {
				// Local source card
				Card(c, t).FillWidth().Children(func() {
					SectionTitleWithDesc(c, t, "从本地目录导入", "选择单个 Skill 目录或其父目录，保留 SKILL.md 及所有附件")
					ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c, &a.importPath).Grow(1).Placeholder("输入 Skill 目录或其父目录路径")
						if ShadButton(c, t, "浏览", "outline").Clicked() {
							a.browseIntoLocked(&a.importPath, "选择导入来源")
						}
						if ShadButton(c, t, "扫描来源", "primary").Clicked() {
							a.scanSourceLocked(a.importPath)
						}
					})
				})

				// Scan results card
				Card(c, t).FillWidth().Children(func() {
					var entries []agentdirs.SkillEntry
					for _, dir := range a.scan.Directories {
						if dir.Available {
							entries = append(entries, dir.Skills...)
						}
					}

					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						SectionTitleWithDesc(c, t, "已配置 Agent 目录扫描结果", "展示发现的 Skills、来源路径、只读/可访问状态及跳过原因")
						ui.Spacer(c).Grow(1)
						if len(entries) > 0 {
							if ShadButton(c, t, fmt.Sprintf("导入扫描到的 %d 个 Skill", len(entries)), "primary").Clicked() {
								a.openImportLocked(entries)
							}
						}
					})
					DividerThemed(c, t)

					if !a.scanned {
						EmptyState(c, t, "尚未执行扫描", "点击右上角“扫描已配置目录”发现本机 Agent 与项目中的 Skills。")
						return
					}
					if len(a.scan.Directories) == 0 {
						EmptyState(c, t, "暂无已登记的 Agent 目录", "请前往“目录与项目”发现内置目录或添加自定义路径。")
						return
					}

					for _, directory := range a.scan.Directories {
						directory := directory
						Panel(c, t).FillWidth().Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
								ui.Text(c, directory.Directory.Agent).FontSize(FontSizeM).FontWeight(600).TextColor(t.Text)
								OutlineTag(c, t, scopeText(directory.Directory.Scope))
								MutedText(c, t, directory.Path).Grow(1).Ellipsis(directory.Path)
								if directory.Available {
									StatusBadge(c, t, fmt.Sprintf("%d 个 Skill", len(directory.Skills)), "success")
								} else {
									StatusBadge(c, t, "不可访问", "danger")
								}
							})

							if !directory.Available {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(SpacingS).Children(func() {
									ui.Text(c, "原因："+directory.Error).FontSize(FontSizeS).TextColor(t.Warning).Grow(1)
									if ShadButtonSm(c, t, "授权并重试此目录", "outline").Clicked() {
										dir := directory.Directory
										a.startJobLocked("重试扫描", func() ([]skills.Result, error) {
											if err := a.svc.Approve(platform.ActionScan, dir.Path, "", "重试扫描目录"); err != nil {
												return []skills.Result{{Action: "scan", Path: dir.Path, Status: skills.StatusForError(err), Message: err.Error()}}, nil
											}
											report := agentdirs.ScanDirectory(dir)
											a.mu.Lock()
											for i := range a.scan.Directories {
												if a.scan.Directories[i].Directory.ID == dir.ID {
													a.scan.Directories[i] = report
												}
											}
											a.mu.Unlock()
											status := skills.StatusOK
											message := fmt.Sprintf("%d 个 Skill", len(report.Skills))
											if !report.Available {
												status = skills.StatusPermissionDenied
												message = report.Error
											}
											return []skills.Result{{Action: "scan", Path: dir.Path, Status: status, Message: message}}, nil
										}, nil)
									}
								})
								return
							}

							for _, item := range directory.Skills {
								ui.Row(c).
									FillWidth().
									Background(t.Card).
									Border(1, t.Border).
									Radius(RadiusS).
									PaddingX(10).
									PaddingY(6).
									Gap(SpacingS).
									AlignItems(ui.Center).
									Children(func() {
										ui.Text(c, item.Name).FontSize(FontSizeS).FontWeight(500).TextColor(t.Text)
										if item.ReadOnly {
											OutlineTag(c, t, "只读")
										}
										MutedText(c, t, item.Description).Grow(1).Ellipsis(item.Description)
									})
							}
							for _, skipped := range directory.Skipped {
								SubtleText(c, t, "已跳过 "+skipped.Path+" · "+skipped.Reason)
							}
						})
					}
				})
			})
		})
	})
}

// renderDirectories renders Tab 4: Sync Root, Projects, and Agent Directories.
func (a *App) renderDirectories(c *ui.Context) {
	t := a.theme
	if a.svc == nil {
		ShadAlert(c, t, "配置无法读取", "无法管理目录配置。", "danger")
		return
	}

	ui.Column(c).Grow(1).FillHeight().Gap(SpacingL).Children(func() {
		PageHeader(c, t, "目录与项目", "配置统一同步根目录、注册项目路径并管理所有内置及自定义 Agent 目录", nil)

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(SpacingL).Children(func() {
				// Card 1: Sync Root
				Card(c, t).FillWidth().Children(func() {
					SectionTitleWithDesc(c, t, "同步根目录", "保存受管 Skill 内容、本地版本文件与恢复记录；变更时将先预览链接迁移影响")
					ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c, &a.syncRootInput).Grow(1).Placeholder(`例如 C:\Users\me\skills-repo`)
						if ShadButton(c, t, "浏览", "outline").Clicked() {
							a.browseIntoLocked(&a.syncRootInput, "选择同步根")
						}
						if a.config.SyncRoot == "" {
							if ShadButton(c, t, "设为同步根", "primary").Clicked() {
								path := a.syncRootInput
								a.startTaskLocked("设置同步根", func() error {
									return a.svc.SetSyncRoot(path)
								}, nil)
							}
						} else if platform.SamePath(a.config.SyncRoot, a.syncRootInput) {
							StatusBadge(c, t, "当前生效", "success")
						} else if ShadButton(c, t, "预览迁移", "primary").Clicked() {
							a.previewMigrationLocked(a.syncRootInput)
						}
					})
					SubtleText(c, t, "当前路径："+valueOr(a.config.SyncRoot, "未设置"))
				})

				// Card 2: Projects
				Card(c, t).FillWidth().Children(func() {
					SectionTitleWithDesc(c, t, "项目根目录", "登记项目根目录以支持扫描与安装项目级 Agent Skills")
					if len(a.config.Projects) == 0 {
						MutedText(c, t, "尚未添加项目。")
					}
					for _, project := range a.config.Projects {
						project := project
						ui.Row(c).
							FillWidth().
							Background(t.Card2).
							Border(1, t.Border).
							Radius(RadiusM).
							PaddingX(12).
							PaddingY(8).
							Gap(SpacingS).
							AlignItems(ui.Center).
							Children(func() {
								ui.Text(c, project.Name).FontSize(FontSizeS).FontWeight(600).TextColor(t.Text).Width(140)
								MutedText(c, t, project.Path).Grow(1).Ellipsis(project.Path)
								if ShadButtonSm(c, t, "移除", "outline").Clicked() {
									id := project.ID
									a.startTaskLocked("移除项目", func() error {
										return a.svc.UpdateConfig(func(config *skills.Config) error {
											config.RemoveProject(id)
											return nil
										})
									}, nil)
								}
							})
					}
					DividerThemed(c, t)
					ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c, &a.projectName).Width(156).Placeholder("项目名称")
						ui.TextInput(c, &a.projectPath).Grow(1).Placeholder("项目根目录路径")
						if ShadButton(c, t, "浏览", "outline").Clicked() {
							a.browseIntoLocked(&a.projectPath, "选择项目根目录")
						}
						if ShadButton(c, t, "添加项目", "secondary").Clicked() {
							name, path := a.projectName, a.projectPath
							a.startTaskLocked("添加项目", func() error {
								return a.svc.UpdateConfig(func(config *skills.Config) error {
									_, err := config.AddProject(name, path)
									return err
								})
							}, nil)
						}
					})
				})

				// Card 3: Agent Directories
				Card(c, t).FillWidth().Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						SectionTitleWithDesc(c, t, "Agent 目录清单", "自动发现已支持 Agent 的用户/项目目录，或添加任意自定义路径")
						ui.Spacer(c).Grow(1)
						if ShadButtonSm(c, t, "发现内置目录", "outline").Clicked() {
							a.startTaskLocked("发现内置目录", func() error {
								return a.svc.UpdateConfig(func(config *skills.Config) error {
									agentdirs.EnsureDefaults(config, config.Projects, agentdirs.CurrentEnv())
									return nil
								})
							}, nil)
						}
						if ShadButtonSm(c, t, "扫描全部", "primary").Clicked() {
							a.scanDirectoriesLocked()
							a.tab = 1
						}
					})

					Panel(c, t).FillWidth().Children(func() {
						ui.Text(c, "添加自定义 Agent 目录").FontSize(FontSizeS).FontWeight(600).TextColor(t.Text)
						ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
							ui.TextInput(c, &a.customAgent).Width(136).Placeholder("Agent 名称")
							ui.TextInput(c, &a.customPath).Grow(1).Placeholder("该 Agent 的 skills 目录路径")
							if ShadButton(c, t, "浏览", "outline").Clicked() {
								a.browseIntoLocked(&a.customPath, "选择 Agent skills 目录")
							}
							ui.Segmented(c, &a.customScope, "用户级", "项目级").Width(156)
						})
						ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
							if a.customScope == 1 {
								var names []string
								for _, project := range a.config.Projects {
									names = append(names, project.Name)
								}
								if len(names) > 0 {
									if a.customProject == "" {
										a.customProject = names[0]
									}
									ui.Select(c, &a.customProject, names).Width(180)
								} else {
									ui.Text(c, "请先在上方添加项目，再登记项目级目录").FontSize(FontSizeS).TextColor(t.Warning)
								}
							}
							ui.Spacer(c).Grow(1)
							if ShadButton(c, t, "添加自定义目录", "secondary").Clicked() {
								agent, path, scope, projectName := a.customAgent, a.customPath, a.customScope, a.customProject
								a.startTaskLocked("添加目录", func() error {
									return a.svc.UpdateConfig(func(config *skills.Config) error {
										directory := skills.AgentDirectory{
											Agent: agent, Path: path, Discovery: skills.DiscoveryCustom,
										}
										if scope == 1 {
											directory.Scope = skills.ProjectScope
											matched := false
											for _, project := range config.Projects {
												if project.Name == projectName {
													directory.ProjectID = project.ID
													matched = true
													break
												}
											}
											if !matched {
												return errors.New("请选择项目")
											}
										} else {
											directory.Scope = skills.UserScope
										}
										_, err := config.AddDirectory(directory)
										return err
									})
								}, nil)
							}
						})
					})

					DividerThemed(c, t)
					if len(a.config.Directories) == 0 {
						MutedText(c, t, "尚未登记 Agent 目录，可点击右上角“发现内置目录”自动识别。")
					}
					for _, directory := range a.config.Directories {
						directory := directory
						statusLabel := "可用"
						statusVariant := "success"
						for _, report := range a.scan.Directories {
							if report.Directory.ID == directory.ID && !report.Available {
								statusLabel = "不可访问"
								statusVariant = "danger"
							}
						}
						ui.Row(c).
							FillWidth().
							Background(t.Card2).
							Border(1, t.Border).
							Radius(RadiusM).
							PaddingX(12).
							PaddingY(8).
							Gap(SpacingS).
							AlignItems(ui.Center).
							Children(func() {
								ui.Text(c, directory.Agent).FontSize(FontSizeS).FontWeight(600).TextColor(t.Text).Width(96)
								OutlineTag(c, t, scopeText(directory.Scope))
								MutedText(c, t, directory.Path).Grow(1).Ellipsis(directory.Path)
								StatusBadge(c, t, statusLabel, statusVariant)
								if ShadButtonSm(c, t, "移除", "ghost").Clicked() {
									id := directory.ID
									a.startTaskLocked("移除目录", func() error {
										return a.svc.UpdateConfig(func(config *skills.Config) error {
											config.RemoveDirectory(id)
											return nil
										})
									}, nil)
								}
							})
					}
				})
			})
		})
	})
}

func (a *App) scanSourceLocked(path string) {
	a.startTaskLocked("扫描来源", func() error {
		entries, skipped, err := agentdirs.ScanSource(path)
		if err != nil {
			return err
		}
		a.mu.Lock()
		a.importEntries = entries
		a.importChecked = map[string]bool{}
		a.importNames = map[string]string{}
		for _, entry := range entries {
			a.importChecked[entry.Dir] = true
			a.importNames[entry.Dir] = entry.Name
		}
		a.importOpen = true
		a.importMessage = ""
		a.scan = agentdirs.Report{}
		for _, skip := range skipped {
			a.importMessage += skip.Path + "：" + skip.Reason + "\n"
		}
		a.mu.Unlock()
		return nil
	}, nil)
}

func (a *App) openImportLocked(entries []agentdirs.SkillEntry) {
	a.importEntries = entries
	a.importChecked = map[string]bool{}
	a.importNames = map[string]string{}
	for _, entry := range entries {
		a.importChecked[entry.Dir] = true
		a.importNames[entry.Dir] = entry.Name
	}
	a.importOpen = true
	a.importReplace = false
	a.importMessage = ""
}

func (a *App) renderImportModal(c *ui.Context) {
	if !a.importOpen {
		return
	}
	t := a.theme
	ShadDialog(c, t, &a.importOpen, 700, func() {
		SectionTitleWithDesc(c, t, "导入 Skill 到同步目录", "导入将复制完整目录（含 SKILL.md 与附件）；同名冲突时可在此改名或勾选覆盖。")

		Panel(c, t).FillWidth().MaxHeight(340).Children(func() {
			ui.Scroll(c).Height(310).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(SpacingS).Children(func() {
					for index := range a.importEntries {
						entry := a.importEntries[index]
						checked := a.importChecked[entry.Dir]
						name := a.importNames[entry.Dir]
						ui.Row(c).
							FillWidth().
							Background(t.Card).
							Border(1, t.Border).
							Radius(RadiusM).
							PaddingX(10).
							PaddingY(7).
							Gap(SpacingS).
							AlignItems(ui.Center).
							Children(func() {
								ui.Checkbox(c, &checked, entry.Name)
								a.importChecked[entry.Dir] = checked
								ui.TextInput(c, &name).Width(170)
								a.importNames[entry.Dir] = name
								SubtleText(c, t, entry.Dir).Grow(1).Ellipsis(entry.Dir)
							})
					}
				})
			})
		})

		ui.Checkbox(c, &a.importReplace, "确认覆盖同名 Skill")
		if a.importMessage != "" {
			ShadAlert(c, t, "", a.importMessage, "warning")
		}

		ui.Row(c).FillWidth().Gap(SpacingS).Children(func() {
			ui.Spacer(c).Grow(1)
			if ShadButton(c, t, "取消", "outline").Clicked() {
				a.importOpen = false
			}
			if ShadButton(c, t, "导入选中", "primary").Clicked() {
				a.executeImportLocked()
			}
		})
	})
}

func (a *App) executeImportLocked() {
	replace := a.importReplace
	var selected []struct {
		entry agentdirs.SkillEntry
		name  string
	}
	for _, entry := range a.importEntries {
		if !a.importChecked[entry.Dir] {
			continue
		}
		selected = append(selected, struct {
			entry agentdirs.SkillEntry
			name  string
		}{entry: entry, name: a.importNames[entry.Dir]})
	}
	if len(selected) == 0 {
		a.importMessage = "请选择至少一个 Skill"
		return
	}
	a.startJobLocked("导入", func() ([]skills.Result, error) {
		var results []skills.Result
		for _, item := range selected {
			_, err := a.svc.Import(skills.ImportSource{
				Dir: item.entry.Dir, Name: item.entry.Name, Description: item.entry.Description, Label: item.entry.Agent,
			}, skills.ImportOptions{Name: item.name, Replace: replace})
			result := skills.Result{Action: "import", SkillName: item.entry.Name, Path: item.entry.Dir, Status: skills.StatusOK}
			if err != nil {
				result.Status = skills.StatusForError(err)
				result.Message = err.Error()
				result.Recovery = "改名或勾选覆盖后重试"
			} else {
				result.Message = "已导入"
			}
			results = append(results, result)
		}
		return results, nil
	}, func() {
		a.loadDetailLocked()
	})
	a.importOpen = false
}

func (a *App) previewMigrationLocked(newRoot string) {
	a.migration = skills.MigrationPreview{}
	a.migrateMessage = ""
	preview, err := a.svc.PreviewMigration(newRoot)
	if err != nil {
		a.migrateMessage = err.Error()
	} else {
		a.migration = preview
	}
	a.migrateRoot = newRoot
	a.migrateOpen = true
}

func (a *App) renderMigrateModal(c *ui.Context) {
	if !a.migrateOpen {
		return
	}
	t := a.theme
	ShadDialog(c, t, &a.migrateOpen, 720, func() {
		SectionTitleWithDesc(c, t, "迁移同步根目录", a.migration.OldRoot+"  →  "+a.migration.NewRoot)

		if len(a.migration.Conflicts) > 0 {
			for _, conflict := range a.migration.Conflicts {
				ShadAlert(c, t, "迁移冲突", conflict, "danger")
			}
		}

		ui.Row(c).Gap(SpacingS).AlignItems(ui.Center).Children(func() {
			OutlineTag(c, t, fmt.Sprintf("%d 个 Skill", len(a.migration.Skills)))
			OutlineTag(c, t, fmt.Sprintf("%d 个受影响链接", len(a.migration.Links)))
		})

		Panel(c, t).FillWidth().MaxHeight(280).Children(func() {
			ui.Scroll(c).Height(250).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					if len(a.migration.Links) == 0 {
						MutedText(c, t, "无受影响的受管链接。")
					}
					for _, link := range a.migration.Links {
						line := joinNonEmpty(link.SkillID, link.LinkPath, string(link.State))
						if link.Conflict {
							line += " · 冲突：" + link.Message
						}
						ui.Text(c, line).FontSize(FontSizeS).TextColor(t.Text)
					}
				})
			})
		})

		if a.migrateMessage != "" {
			ShadAlert(c, t, "", a.migrateMessage, "warning")
		}

		ui.Row(c).FillWidth().Gap(SpacingS).Children(func() {
			ui.Spacer(c).Grow(1)
			if ShadButton(c, t, "取消", "outline").Clicked() {
				a.migrateOpen = false
			}
			if ShadButton(c, t, "开始迁移", "primary").Clicked() {
				root := a.migrateRoot
				a.startJobLocked("迁移同步根", func() ([]skills.Result, error) {
					return a.svc.Migrate(root), nil
				}, nil)
				a.migrateOpen = false
			}
		})
	})
}

func (a *App) browseIntoLocked(target *string, title string) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, Title: title})
		if err != nil || len(paths) == 0 {
			return
		}
		a.mu.Lock()
		*target = filepath.Clean(paths[0])
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) mergeChecks(checks []skills.CheckResult) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, check := range checks {
		updated := false
		for i := range a.checks {
			if a.checks[i].SkillID == check.SkillID {
				a.checks[i] = check
				updated = true
				break
			}
		}
		if !updated {
			a.checks = append(a.checks, check)
		}
	}
}

func checkResults(checks []skills.CheckResult) []skills.Result {
	var results []skills.Result
	for _, check := range checks {
		status := skills.StatusOK
		if check.Changed {
			status = skills.StatusRetry
		}
		results = append(results, skills.Result{
			Action: "check", SkillID: check.SkillID, SkillName: check.SkillName,
			Status: status, Message: check.Message,
		})
		results = append(results, check.Targets...)
	}
	return results
}

func syncResults(report []skills.SyncResult) []skills.Result {
	var results []skills.Result
	for _, item := range report {
		results = append(results, skills.Result{
			Action: "sync", SkillID: item.SkillID, SkillName: item.SkillName,
			Status: item.Status, Message: item.Message,
		})
		results = append(results, item.Targets...)
	}
	return results
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func sizeText(size int64) string {
	switch {
	case size >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	case size >= 1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func shortMD5(value string) string {
	if len(value) > 12 {
		return value[:12]
	}
	return value
}

func (a *App) scanDirectoriesLocked() {
	directories := a.config.Directories
	a.startJobLocked("扫描目录", func() ([]skills.Result, error) {
		report := agentdirs.Scan(directories)
		a.mu.Lock()
		a.scan = report
		a.scanned = true
		a.mu.Unlock()
		var results []skills.Result
		for _, directory := range report.Directories {
			status := skills.StatusOK
			message := fmt.Sprintf("%d 个 Skill", len(directory.Skills))
			if !directory.Available {
				status = skills.StatusPermissionDenied
				message = directory.Error
			}
			results = append(results, skills.Result{
				Action: "scan", Path: directory.Path, Status: status, Message: message,
			})
		}
		return results, nil
	}, nil)
}
