package desktop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"skills-hub/internal/agentdirs"
	"skills-hub/internal/skills"
	"skills-hub/internal/vcs"
)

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
				a.tab = 1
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
	a.editConflict = false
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
	a.editOriginal = text
	a.editConflict = false
	a.editExpected = digest
	a.editMessage = ""
}

func (a *App) renderEditor(c *ui.Context) {
	t := a.theme
	title := "编辑文件 · " + a.editFile
	desc := ""
	if a.editMode == 1 {
		title = "新建 Skill"

	}
	Card(c, t).FillWidth().Children(func() {
		if a.editMode != 3 {
			SectionTitleWithDesc(c, t, title, desc)
			DividerThemed(c, t)
		}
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
			if a.editMode != 3 {
				ui.Text(c, "内容").FontSize(FontSizeS).FontWeight(500).TextColor(t.Text)
			}
			ui.TextArea(c, &a.editBody).FillWidth().Lines(10, 26)
		})
		if a.editMessage != "" {
			ShadAlert(c, t, "", a.editMessage, "warning")
		}
		if a.editConflict {
			ui.Row(c).Gap(SpacingS).Children(func() {
				if ShadButtonSm(c, t, "载入外部版本", "ghost").Clicked() && !a.busy {
					a.beginEditFileLocked(a.selected, a.editFile)
				}
				if ShadButtonSm(c, t, "保留我的内容", "secondary").Clicked() && !a.busy {
					_, digest, err := a.svc.ReadSkillText(a.selected, a.editFile)
					if err != nil {
						a.editMessage = err.Error()
					} else {
						a.editExpected = digest
						a.saveEditorLocked(false)
					}
				}
			})
		}
		ui.Row(c).FillWidth().Gap(SpacingS).Children(func() {
			ui.Spacer(c).Grow(1)
			if a.editMode != 3 && ShadButton(c, t, "取消", "ghost").Clicked() {
				a.editMode = 0
				a.editMessage = ""
			}
			if !a.editConflict && a.editMode != 1 && slices.Contains(a.svc.Profile().SelectedSkillIDs, a.selected) && ShadButton(c, t, "保存并同步", "primary").Clicked() {
				a.saveEditorLocked(true)
			}
			label := "保存"
			if a.editMode == 1 {
				label = "创建 Skill"
			}
			if !a.editConflict && ShadButton(c, t, label, "primary").Clicked() {
				a.saveEditorLocked(false)
			}
		})
	})
}

func (a *App) saveEditorLocked(sync bool) {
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
			created, err := a.svc.CreateSkill(name, desc, body)
			a.mu.Lock()
			defer a.mu.Unlock()
			if err != nil {
				a.editMessage = err.Error()
			} else {
				a.selected = created.ID
				a.editMode = 0
				a.detailTab = 0
			}
			return err
		}, nil)
	case 2, 3:
		a.startJobLocked("保存 "+file, func() ([]skills.Result, error) {
			_, err := a.svc.SaveSkillText(selected, file, body, expected)
			if err != nil {
				a.mu.Lock()
				a.editMessage = err.Error()
				a.editConflict = errors.Is(err, skills.ErrVersionConflict)
				a.mu.Unlock()
				return nil, err
			}
			var results []skills.Result
			if sync {
				results = syncResults(a.svc.SyncSelection(skills.SyncOptions{SkillIDs: []string{selected}}))
			}
			a.mergeChecks(a.svc.Check([]string{selected}, nil))
			return results, nil
		}, func() {
			if a.editMessage == "" {
				a.editMode = 0
			}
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

// renderDirectories renders Tab 3: Skills Repository Source, Projects, and Agent Directories.
func (a *App) renderDirectories(c *ui.Context) {
	t := a.theme
	if a.svc == nil {
		ShadAlert(c, t, "配置无法读取", "无法管理目录配置。", "danger")
		return
	}

	ui.Column(c).Grow(1).FillHeight().Gap(SpacingL).Children(func() {
		PageHeader(c, t, "同步目录", "", nil)

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(SpacingL).Children(func() {
				// Card 2: Projects
				Card(c, t).FillWidth().Children(func() {
					SectionHeader(c, t, "项目")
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
										known := a.svc.Config()
										eligible := a.svc.Profile().EligibleTargetIDs
										for _, directory := range known.Directories {
											if directory.ProjectID == id && slices.Contains(eligible, directory.ID) {
												if _, err := a.svc.SetTargetEligibility(directory.ID, false); err != nil {
													return err
												}
											}
										}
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
						SectionHeader(c, t, "目录资格")
						ui.Spacer(c).Grow(1)
						if ShadButtonSm(c, t, "自动发现目录", "outline").Clicked() {
							a.startTaskLocked("自动发现目录", func() error {
								return a.svc.UpdateConfig(func(config *skills.Config) error {
									agentdirs.EnsureDefaults(config, config.Projects, agentdirs.CurrentEnv())
									return nil
								})
							}, nil)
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
							if !a.busy && a.svc.HasStore() && ShadButton(c, t, "添加并同步", "primary").Clicked() {
								agent, path, scope, projectName := a.customAgent, a.customPath, a.customScope, a.customProject
								a.startJobLocked("添加目录", func() ([]skills.Result, error) {
									config := a.svc.Config()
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
											return nil, errors.New("请选择项目")
										}
									} else {
										directory.Scope = skills.UserScope
									}
									return a.svc.RegisterSyncDirectory(directory, "")
								}, nil)
							}
						})
					})

					DividerThemed(c, t)
					if len(a.config.Directories) == 0 {
						MutedText(c, t, "尚未登记 Agent 目录，可点击右上角“自动发现目录”自动识别。")
					}
					directories := slices.Clone(a.config.Directories)
					slices.SortStableFunc(directories, func(left, right skills.AgentDirectory) int {
						if left.Scope == right.Scope {
							return 0
						}
						if left.Scope == skills.UserScope {
							return -1
						}
						return 1
					})
					var currentScope skills.Scope
					profile := a.svc.Profile()
					for _, directory := range directories {
						if directory.Scope != currentScope {
							currentScope = directory.Scope
							SectionHeader(c, t, scopeText(currentScope))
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
								eligible := slices.Contains(profile.EligibleTargetIDs, directory.ID)
								if eligible {
									healthy := 0
									for _, record := range a.installations {
										if record.TargetID == directory.ID && record.State == skills.InstallHealthy {
											healthy++
										}
									}
									total := len(profile.SelectedSkillIDs)
									variant := "success"
									if healthy < total {
										variant = "warning"
									}
									StatusBadge(c, t, fmt.Sprintf("已同步 %d/%d", healthy, total), variant)
								} else {
									SubtleText(c, t, "未开启")
								}
								enabled := eligible
								ui.Switch(c, &enabled)
								if !a.busy && a.svc.HasStore() && enabled != eligible {
									a.startJobLocked("更改同步资格", func() ([]skills.Result, error) {
										return a.svc.SetTargetEligibility(directory.ID, enabled)
									}, nil)
								}
								if ShadButtonSm(c, t, "更换", "ghost").Clicked() {
									a.replaceDirectoryID = directory.ID
									a.replaceDirectoryPath = ""
									a.browseIntoLocked(&a.replaceDirectoryPath, "选择新的同步目录")
								}

								if ShadButtonSm(c, t, "移除", "ghost").Clicked() {
									id := directory.ID
									a.startTaskLocked("移除目录", func() error {
										if eligible {
											if _, err := a.svc.SetTargetEligibility(id, false); err != nil {
												return err
											}
										}
										return a.svc.UpdateConfig(func(config *skills.Config) error {
											config.RemoveDirectory(id)
											return nil
										})
									}, nil)
								}
							})
						if a.replaceDirectoryID == directory.ID && a.replaceDirectoryPath != "" {
							ui.Row(c).FillWidth().Gap(SpacingS).AlignItems(ui.Center).Children(func() {
								path := a.replaceDirectoryPath
								MutedText(c, t, directory.Path+" → "+path).Grow(1)
								if ShadButtonSm(c, t, "取消", "ghost").Clicked() {
									a.replaceDirectoryID = ""
								}
								if ShadButtonSm(c, t, "更换并同步", "primary").Clicked() && !a.busy {
									replacement := directory
									replacement.ID = ""
									replacement.Path = path
									a.startJobLocked("更换目录", func() ([]skills.Result, error) {
										return a.svc.RegisterSyncDirectory(replacement, directory.ID)
									}, func() { a.replaceDirectoryID = "" })
								}
							})
						}

					}
				})
			})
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

func (a *App) renderRemote(c *ui.Context, theme Theme) {
	profile := a.svc.Profile()
	if profile.RepoType == "" {
		return
	}
	SubtleText(c, theme, "仓库类型 "+string(profile.RepoType))
	if profile.RepoType == vcs.Plain {
		return
	}
	status := profile.RemoteStatus
	if status.State == skills.RemoteUpdatesAvailable {
		StatusBadge(c, theme, "↑ 远端有更新", "accent")
	}
	if !status.CheckedAt.IsZero() {
		SubtleText(c, theme, "最近检查 "+status.CheckedAt.Local().Format("2006-01-02 15:04"))
	}
	if status.Message != "" {
		ShadAlert(c, theme, "远端操作失败", status.Message, "warning")
	}
	if a.remoteIntervalSource != a.config.RepoSource {
		a.remoteIntervalSource = a.config.RepoSource
		a.remoteIntervalInput = strconv.Itoa(profile.RemoteCheckIntervalMinutes)
	}
	ui.Row(c).Gap(SpacingS).AlignItems(ui.Center).Children(func() {
		inputField := ui.TextInput(c, &a.remoteIntervalInput).Width(105).Placeholder("分钟")
		focused := inputField.Focused()
		save := inputField.Submitted() || (a.remoteIntervalFocused && !focused)
		a.remoteIntervalFocused = focused
		SubtleText(c, theme, "分钟")
		if save && !a.busy && a.remoteIntervalInput != strconv.Itoa(profile.RemoteCheckIntervalMinutes) {
			input := a.remoteIntervalInput
			a.startTaskLocked("保存远端检查间隔", func() error {
				minutes, err := strconv.Atoi(strings.TrimSpace(input))
				if err != nil {
					return errors.New("远端检查间隔必须是正整数分钟")
				}
				return a.svc.SetRemoteCheckInterval(minutes)
			}, nil)
		}
		if ShadButton(c, theme, "立即检查", "outline").Clicked() {
			a.startTaskLocked("检查远端", func() error { return a.svc.CheckRemote(context.Background()) }, nil)
		}
		if ShadButton(c, theme, "更新", "primary").Clicked() {
			a.updateRemoteLocked()
		}
	})
}
