package desktop

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"skills-hub/internal/skills"
)

type skillTargetLink struct {
	Directory    skills.AgentDirectory
	ScopeLabel   string
	ChipLabel    string
	Enabled      bool
	Installation *skills.Installation
	Status       string // "healthy", "issue", "pending", "disabled"
	StatusLabel  string
	StatusColor  string
	LinkPath     string
	ErrorDetail  string
}

type skillRelationSummary struct {
	Saved        bool
	Links        []skillTargetLink
	EnabledCount int
	HealthyCount int
	IssueCount   int
	PendingCount int
	LinkedCount  int
}

type directorySkillLink struct {
	Skill        skills.Skill
	Selected     bool
	Installation *skills.Installation
	Status       string // "healthy", "issue", "pending", "unselected"
	StatusLabel  string
	StatusColor  string
	LinkPath     string
	ErrorDetail  string
}

type directoryRelationSummary struct {
	Directory     skills.AgentDirectory
	ScopeLabel    string
	Enabled       bool
	Links         []directorySkillLink
	SelectedCount int
	HealthyCount  int
	IssueCount    int
	PendingCount  int
}

func (a *App) directoryScopeLabelLocked(d skills.AgentDirectory) string {
	if d.Scope == skills.ProjectScope {
		if proj, ok := a.config.ProjectByID(d.ProjectID); ok && strings.TrimSpace(proj.Name) != "" {
			return proj.Name
		}
		return "项目级"
	}
	return "用户级"
}

func (a *App) directoryChipLabelLocked(d skills.AgentDirectory) string {
	if d.Scope == skills.ProjectScope {
		return d.Agent + " · " + a.directoryScopeLabelLocked(d)
	}
	return d.Agent
}

func (a *App) directoryFilterLabelLocked(d skills.AgentDirectory) string {
	label := fmt.Sprintf("%s (%s)", d.Agent, a.directoryScopeLabelLocked(d))
	count := 0
	for _, other := range a.config.Directories {
		if fmt.Sprintf("%s (%s)", other.Agent, a.directoryScopeLabelLocked(other)) == label {
			count++
		}
	}
	if count > 1 {
		label += " · " + filepath.Base(filepath.Clean(d.Path))
	}
	return label
}

func (a *App) findInstallationLocked(skillID, targetID string) *skills.Installation {
	for i := range a.installations {
		if a.installations[i].SkillID == skillID && a.installations[i].TargetID == targetID {
			record := a.installations[i]
			return &record
		}
	}
	return nil
}

func (a *App) recentTargetErrorLocked(skillID, targetID string) string {
	profile := a.svc.Profile()
	var msg string
	for _, result := range append(slices.Clone(profile.LastSourceResults), a.results...) {
		if result.SkillID == skillID && result.TargetID == targetID && !result.Status.Success() {
			msg = statusText(result.Status)
			if result.Message != "" {
				msg += " · " + result.Message
			}
		}
	}
	return msg
}

func (a *App) targetLinkPathLocked(d skills.AgentDirectory, skillName string) string {
	if target, ok := a.targetLocked(d.ID); ok {
		return target.LinkPath(skillName)
	}
	return filepath.Join(d.Path, skillName)
}

func (a *App) skillRelationSummaryLocked(skill skills.Skill, saved bool) skillRelationSummary {
	profile := a.svc.Profile()
	summary := skillRelationSummary{Saved: saved}
	var enabledLinks, disabledLinks []skillTargetLink

	seenDir := map[string]bool{}
	for _, d := range a.config.Directories {
		seenDir[d.ID] = true
		enabled := a.directorySyncEnabledLocked(d, profile)
		inst := a.findInstallationLocked(skill.ID, d.ID)

		link := skillTargetLink{
			Directory:    d,
			ScopeLabel:   a.directoryScopeLabelLocked(d),
			ChipLabel:    a.directoryChipLabelLocked(d),
			Enabled:      enabled,
			Installation: inst,
			LinkPath:     a.targetLinkPathLocked(d, skill.Name),
		}
		if inst != nil {
			link.LinkPath = inst.LinkPath
			summary.LinkedCount++
		}

		if enabled {
			summary.EnabledCount++
			if inst != nil {
				if inst.State == skills.InstallHealthy {
					link.Status = "healthy"
					link.StatusLabel = "健康"
					link.StatusColor = "success"
					summary.HealthyCount++
				} else {
					link.Status = "issue"
					link.StatusLabel = installStateText(inst.State)
					link.StatusColor = installStateColor(inst.State)
					link.ErrorDetail = inst.LastResult
					summary.IssueCount++
				}
			} else if saved {
				errMsg := a.recentTargetErrorLocked(skill.ID, d.ID)
				if errMsg != "" {
					link.Status = "issue"
					link.StatusLabel = "同步失败"
					link.StatusColor = "danger"
					link.ErrorDetail = errMsg
					summary.IssueCount++
				} else {
					link.Status = "pending"
					link.StatusLabel = "待同步"
					link.StatusColor = "info"
					summary.PendingCount++
				}
			} else {
				link.Status = "pending"
				link.StatusLabel = "未同步"
				link.StatusColor = "warning"
			}
			enabledLinks = append(enabledLinks, link)
		} else {
			if inst != nil {
				if inst.State == skills.InstallHealthy {
					link.Status = "healthy"
					link.StatusLabel = "已链接（目录已关闭）"
					link.StatusColor = "warning"
				} else {
					link.Status = "issue"
					link.StatusLabel = installStateText(inst.State)
					link.StatusColor = installStateColor(inst.State)
					link.ErrorDetail = inst.LastResult
					summary.IssueCount++
				}
			} else {
				link.Status = "disabled"
				link.StatusLabel = "未开启"
				link.StatusColor = "default"
			}
			disabledLinks = append(disabledLinks, link)
		}
	}

	// Also surface any orphaned installations whose directory was removed from config.
	for _, record := range a.installationsForLocked(skill.ID) {
		if seenDir[record.TargetID] {
			continue
		}
		rec := record
		d := skills.AgentDirectory{
			ID:    rec.TargetID,
			Agent: rec.Agent,
			Scope: rec.Scope,
			Path:  filepath.Dir(rec.LinkPath),
		}
		link := skillTargetLink{
			Directory:    d,
			ScopeLabel:   scopeText(rec.Scope),
			ChipLabel:    rec.Agent,
			Enabled:      false,
			Installation: &rec,
			LinkPath:     rec.LinkPath,
			Status:       "issue",
			StatusLabel:  installStateText(rec.State),
			StatusColor:  installStateColor(rec.State),
			ErrorDetail:  rec.LastResult,
		}
		if rec.State == skills.InstallHealthy {
			link.Status = "healthy"
		} else {
			summary.IssueCount++
		}
		summary.LinkedCount++
		disabledLinks = append(disabledLinks, link)
	}

	summary.Links = append(enabledLinks, disabledLinks...)
	return summary
}

func (a *App) skillHasContentChangeLocked(skillID string) bool {
	for _, check := range a.checks {
		if check.SkillID == skillID && check.Changed {
			return true
		}
	}
	return false
}

func (a *App) skillSourceMissingLocked(skillID string) bool {
	for _, check := range a.checks {
		if check.SkillID == skillID && check.State == skills.SyncNeedsRecovery {
			return true
		}
	}
	return false
}

// skillSyncStatusLocked returns the badge text, badge color variant, and filter bucket ("已同步" / "异常" / "未同步").
func (a *App) skillSyncStatusLocked(skill skills.Skill, saved bool, summary skillRelationSummary) (string, string, string) {
	if a.skillSourceMissingLocked(skill.ID) {
		return "源缺失", "danger", "异常"
	}
	if summary.IssueCount > 0 {
		if summary.EnabledCount > 1 && summary.HealthyCount > 0 {
			return fmt.Sprintf("异常 %d/%d", summary.HealthyCount, summary.EnabledCount), "danger", "异常"
		}
		return "异常", "danger", "异常"
	}
	if !saved {
		return "未同步", "warning", "未同步"
	}
	if a.skillHasContentChangeLocked(skill.ID) {
		return "待同步", "info", "未同步"
	}
	if summary.EnabledCount == 0 {
		if _, ok := a.svc.Version(skill.ID); ok {
			return "已同步", "success", "已同步"
		}
		return "未同步", "warning", "未同步"
	}
	if summary.HealthyCount == summary.EnabledCount {
		return "已同步", "success", "已同步"
	}
	if summary.HealthyCount > 0 {
		return fmt.Sprintf("部分同步 %d/%d", summary.HealthyCount, summary.EnabledCount), "info", "未同步"
	}
	return "待同步", "info", "未同步"
}

func (a *App) skillSyncBadgeLocked(skill skills.Skill, saved bool) (string, string) {
	summary := a.skillRelationSummaryLocked(skill, saved)
	label, variant, _ := a.skillSyncStatusLocked(skill, saved, summary)
	return label, variant
}

func (a *App) skillMatchesDirFilterLocked(skill skills.Skill, saved bool) bool {
	if a.dirFilter == "" {
		return true
	}
	summary := a.skillRelationSummaryLocked(skill, saved)
	for _, link := range summary.Links {
		if link.Directory.ID != a.dirFilter {
			continue
		}
		return link.Installation != nil || (saved && link.Enabled)
	}
	return false
}

func (a *App) directoryRelationSummaryLocked(d skills.AgentDirectory) directoryRelationSummary {
	profile := a.svc.Profile()
	enabled := a.directorySyncEnabledLocked(d, profile)
	summary := directoryRelationSummary{
		Directory:  d,
		ScopeLabel: a.directoryScopeLabelLocked(d),
		Enabled:    enabled,
	}

	var activeLinks, unselectedLinks []directorySkillLink
	for _, skill := range a.skills {
		selected := slices.Contains(profile.SelectedSkillIDs, skill.ID)
		inst := a.findInstallationLocked(skill.ID, d.ID)
		if selected {
			summary.SelectedCount++
		}

		item := directorySkillLink{
			Skill:        skill,
			Selected:     selected,
			Installation: inst,
			LinkPath:     a.targetLinkPathLocked(d, skill.Name),
		}
		if inst != nil {
			item.LinkPath = inst.LinkPath
			if inst.State == skills.InstallHealthy {
				item.Status = "healthy"
				item.StatusLabel = "健康"
				item.StatusColor = "success"
				summary.HealthyCount++
			} else {
				item.Status = "issue"
				item.StatusLabel = installStateText(inst.State)
				item.StatusColor = installStateColor(inst.State)
				item.ErrorDetail = inst.LastResult
				summary.IssueCount++
			}
			activeLinks = append(activeLinks, item)
		} else if enabled && selected {
			errMsg := a.recentTargetErrorLocked(skill.ID, d.ID)
			if errMsg != "" {
				item.Status = "issue"
				item.StatusLabel = "同步失败"
				item.StatusColor = "danger"
				item.ErrorDetail = errMsg
				summary.IssueCount++
			} else {
				item.Status = "pending"
				item.StatusLabel = "待同步"
				item.StatusColor = "info"
				summary.PendingCount++
			}
			activeLinks = append(activeLinks, item)
		} else {
			item.Status = "unselected"
			if !enabled {
				item.StatusLabel = "目录未开启"
			} else {
				item.StatusLabel = "未加入同步"
			}
			item.StatusColor = "default"
			unselectedLinks = append(unselectedLinks, item)
		}
	}

	summary.Links = append(activeLinks, unselectedLinks...)
	return summary
}

func (a *App) chipDotColor(status string) ui.Color {
	t := a.theme
	switch status {
	case "healthy":
		return t.Success
	case "issue":
		return t.Danger
	case "pending":
		return t.Warning
	default:
		return t.TextSubtle
	}
}

// renderSkillDirectoryChips renders compact directory chips for one skill.
// Clicking the chips opens the skill detail drawer directly on the "同步目录" tab.
func (a *App) renderSkillDirectoryChips(c *ui.Context, skill skills.Skill, summary skillRelationSummary, maxVisible int) {
	t := a.theme
	var relevant []skillTargetLink
	for _, link := range summary.Links {
		if link.Installation != nil || (summary.Saved && link.Enabled) {
			relevant = append(relevant, link)
		}
	}

	btn := ui.ButtonBase(c).
		Cursor(ui.CursorPointer).
		Justify(ui.Start).
		AlignItems(ui.Center).
		Gap(5).
		Radius(RadiusS)

	btn.Children(func() {
		if len(relevant) == 0 {
			SubtleText(c, t, "未关联同步目录")
			return
		}
		shown := len(relevant)
		if maxVisible > 0 && shown > maxVisible {
			shown = maxVisible
		}
		for i := 0; i < shown; i++ {
			link := relevant[i]
			dotColor := a.chipDotColor(link.Status)
			bg := t.Card2
			border := t.Border
			fg := t.TextMuted
			if link.Status == "issue" {
				bg = t.DangerSoft
				border = t.DangerBorder
				fg = t.Danger
			}
			ui.Row(c).
				Background(bg).
				Border(1, border).
				Radius(RadiusS).
				PaddingX(6).
				PaddingY(2).
				Gap(5).
				AlignItems(ui.Center).
				Shrink(0).
				Children(func() {
					ui.Box(c).Size(6, 6).Radius(RadiusFull).Background(dotColor).Shrink(0)
					ui.Text(c, link.ChipLabel).FontSize(FontSizeXS).FontWeight(500).TextColor(fg).MaxLines(1)
				})
		}
		if len(relevant) > shown {
			OutlineTag(c, t, fmt.Sprintf("+%d", len(relevant)-shown))
		}
	})

	if btn.Clicked() && !a.detailOpen {
		a.selectSkillLocked(skill.ID)
		a.detailTab = 2
		a.detailOpen = true
	}
}

func (a *App) renderDirectoryDetailDrawer(c *ui.Context) {
	if !a.dirDetailOpen || a.svc == nil {
		return
	}
	t := a.theme
	var dir skills.AgentDirectory
	found := false
	for _, d := range a.config.Directories {
		if d.ID == a.dirDetailID {
			dir = d
			found = true
			break
		}
	}
	if !found {
		a.dirDetailOpen = false
		return
	}

	summary := a.directoryRelationSummaryLocked(dir)

	drawer(c, &a.dirDetailOpen, t.Overlay, 580, func(panel ui.Element) {
		panel.Background(t.Card).Border(1, t.Border).Children(func() {
			// Header
			ui.Column(c).FillWidth().PaddingX(24).PaddingTop(20).PaddingBottom(16).Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconFolder).Size(18, 18).TextColor(t.Accent).Shrink(0)
					ui.Text(c, dir.Agent).FontSize(20).FontWeight(650).TextColor(t.Text).MaxLines(1)
					OutlineTag(c, t, summary.ScopeLabel)
					if summary.Enabled {
						StatusBadge(c, t, "已开启同步", "success")
					} else {
						StatusBadge(c, t, "未开启同步", "default")
					}
					ui.Spacer(c).Grow(1)
					if ShadButtonSm(c, t, "×", "ghost").Clicked() {
						a.dirDetailOpen = false
					}
				})
				MutedText(c, t, dir.Path).MaxLines(1)
			})
			DividerThemed(c, t)

			// Summary bar
			ui.Row(c).FillWidth().PaddingX(24).Height(44).Gap(8).AlignItems(ui.Center).Background(t.Card2).Children(func() {
				SubtleText(c, t, fmt.Sprintf("关联技能 · 共 %d 项", len(a.skills)))
				ui.Spacer(c).Grow(1)
				StatusBadge(c, t, fmt.Sprintf("健康 %d", summary.HealthyCount), "success")
				if summary.PendingCount > 0 {
					StatusBadge(c, t, fmt.Sprintf("待同步 %d", summary.PendingCount), "info")
				}
				if summary.IssueCount > 0 {
					StatusBadge(c, t, fmt.Sprintf("异常 %d", summary.IssueCount), "danger")
				}
			})
			DividerThemed(c, t)

			// Skill list
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(24).Gap(10).Children(func() {
					if !a.svc.HasStore() {
						EmptyState(c, t, "尚未选择技能库", "请先在技能库或设置中选择本地技能仓库目录。")
						return
					}
					if len(summary.Links) == 0 {
						EmptyState(c, t, "技能库暂无技能", "添加技能并同步后，将在此展示与该目录的关联状态。")
						return
					}
					ui.Column(c).FillWidth().Children(func() {
						for _, item := range summary.Links {
							item := item
							row := ui.Row(c).FillWidth().PaddingX(10).PaddingY(12).Gap(10).AlignItems(ui.Center)
							if row.Hovered() {
								row.Background(t.SurfaceHover)
							}
							row.Children(func() {
								infoBtn := ui.ButtonBase(c).
									Grow(1).
									MinWidth(0).
									Shrink(1).
									Justify(ui.Start).
									AlignItems(ui.Start).
									Cursor(ui.CursorPointer)
								infoBtn.Children(func() {
									ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
										ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
											nameColor := t.Text
											if item.Status == "unselected" {
												nameColor = t.TextMuted
											}
											ui.Text(c, item.Skill.Name).FontSize(FontSizeS).FontWeight(600).TextColor(nameColor).MaxLines(1)
											if item.Installation != nil && item.Installation.VerifiedRevision != nil {
												OutlineTag(c, t, fmt.Sprintf("v%d", *item.Installation.VerifiedRevision))
											}
										})
										if item.Installation != nil || item.Status == "pending" || item.Status == "issue" {
											SubtleText(c, t, item.LinkPath).MaxLines(1)
										} else if item.Skill.Description != "" {
											SubtleText(c, t, item.Skill.Description).MaxLines(1)
										}
										if item.ErrorDetail != "" {
											ui.Text(c, item.ErrorDetail).FontSize(FontSizeXS).TextColor(t.Danger).MaxLines(1)
										}
									})
								})
								if infoBtn.Clicked() {
									a.dirDetailOpen = false
									a.tab = 0
									a.selectSkillLocked(item.Skill.ID)
									a.detailTab = 2
									a.detailOpen = true
								}

								ui.Row(c).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
									StatusBadge(c, t, item.StatusLabel, item.StatusColor)
									if (item.Status == "issue" || item.Status == "pending") && summary.Enabled && item.Selected && !a.busy {
										if ShadButtonSm(c, t, "重试", "outline").Clicked() {
											skillID := item.Skill.ID
											targetID := dir.ID
											a.startJobLocked("重试同步", func() ([]skills.Result, error) {
												return syncResults(a.svc.SyncSelection(skills.SyncOptions{
													SkillIDs:  []string{skillID},
													TargetIDs: []string{targetID},
												})), nil
											}, func() {
												a.checks = a.svc.Check(nil, nil)
											})
										}
									}
								})
							})
							DividerThemed(c, t)
						}
					})
				})
			})
		})
	})
}
