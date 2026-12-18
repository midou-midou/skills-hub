package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"skills-hub/internal/skills"
)

func (a *App) pickSource() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, Title: "选择 Skills 源"})
		if err != nil || len(paths) == 0 {
			return
		}
		a.mu.Lock()
		a.startTaskLocked("切换源", func() error {
			if err := a.svc.SetRepoSource(paths[0]); err != nil {
				return err
			}
			return a.svc.SyncDefaultEligibility()
		}, func() {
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
			if a.config.RepoSource != "" && a.svc.StoreError() != nil {
				EmptyState(c, t, "技能仓库目录不可用", "原路径："+a.config.RepoSource)
				ShadAlert(c, t, "无法读取已配置的技能仓库", a.svc.StoreError().Error(), "danger")
				if ShadButton(c, t, "重新选择目录", "primary").Clicked() {
					a.pickSource()
				}
			} else {
				EmptyState(c, t, "尚未选择技能库", "")
				if ShadButton(c, t, "选择本地文件夹", "primary").Clicked() {
					a.pickSource()
				}
			}
		})
		return
	}
	profile := a.svc.Profile()
	saved := profile.SelectedSkillIDs

	// Build directory filter options.
	dirOptions := []string{"全部目录"}
	dirOptionToID := map[string]string{"全部目录": ""}
	dirSelectedLabel := "全部目录"
	for _, d := range a.config.Directories {
		label := a.directoryFilterLabelLocked(d)
		dirOptions = append(dirOptions, label)
		dirOptionToID[label] = d.ID
		if a.dirFilter == d.ID {
			dirSelectedLabel = label
		}
	}
	if a.dirFilter != "" && dirSelectedLabel == "全部目录" {
		a.dirFilter = ""
	}

	var visible []skills.Skill
	counts := map[string]int{}
	for _, skill := range a.skills {
		isSaved := slices.Contains(saved, skill.ID)
		if !strings.Contains(strings.ToLower(skill.Name+" "+skill.Description), strings.ToLower(strings.TrimSpace(a.query))) {
			continue
		}
		if !a.skillMatchesDirFilterLocked(skill, isSaved) {
			continue
		}
		summary := a.skillRelationSummaryLocked(skill, isSaved)
		_, _, bucket := a.skillSyncStatusLocked(skill, isSaved, summary)
		counts["全部"]++
		counts[bucket]++
	}

	filterOrder := []string{"全部", "已同步", "未同步"}
	if counts["异常"] > 0 {
		filterOrder = []string{"全部", "已同步", "异常", "未同步"}
	}
	activeFilter := a.stateFilter
	if !slices.Contains(filterOrder, activeFilter) {
		activeFilter = "全部"
	}

	for _, skill := range a.skills {
		isSaved := slices.Contains(saved, skill.ID)
		if !strings.Contains(strings.ToLower(skill.Name+" "+skill.Description), strings.ToLower(strings.TrimSpace(a.query))) {
			continue
		}
		if !a.skillMatchesDirFilterLocked(skill, isSaved) {
			continue
		}
		summary := a.skillRelationSummaryLocked(skill, isSaved)
		_, _, bucket := a.skillSyncStatusLocked(skill, isSaved, summary)
		if activeFilter == "全部" || bucket == activeFilter {
			visible = append(visible, skill)
		}
	}
	ui.Row(c).FillWidth().Height(46).AlignItems(ui.Center).Gap(12).Children(func() {
		v4Title(c, t, "技能库")
		ui.Spacer(c).Grow(1)
		a.renderLibraryViewToggle(c)
		if ShadButtonIcon(c, t, iconPlus, "新建技能", "primary").Clicked() && !a.busy {
			a.beginCreateLocked()
			a.detailOpen = true
		}
	})
	if a.config.RepoSource != "" {
		if info, err := os.Stat(a.config.RepoSource); err != nil || !info.IsDir() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ShadAlert(c, t, "源仓库目录不可用", "目录已被删除或无法访问："+a.config.RepoSource+"。请恢复原目录或重新选择。", "danger")
				})
				if ShadButton(c, t, "重新选择目录", "outline").Clicked() && !a.busy {
					a.pickSource()
				}
			})
		}
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.SearchField(c, &a.query).Width(250).Placeholder("搜索名称或描述")
		if len(dirOptions) > 1 {
			ui.Select(c, &dirSelectedLabel, dirOptions).Width(190)
			a.dirFilter = dirOptionToID[dirSelectedLabel]
		}
		ui.Spacer(c).Grow(1)
		for _, filter := range filterOrder {
			style := "ghost"
			if filter == activeFilter {
				style = "secondary"
			}
			if ShadButtonSm(c, t, fmt.Sprintf("%s  %d", filter, counts[filter]), style).Clicked() {
				a.stateFilter = filter
			}
		}
	})
	if a.libraryView == 1 {
		a.renderLibraryListView(c, visible, saved)
	} else {
		a.renderLibraryCardView(c, visible, saved)
	}
	ui.Row(c).FillWidth().Height(58).AlignItems(ui.Center).Gap(12).Children(func() {
		MutedText(c, t, fmt.Sprintf("共 %d 项技能", len(a.skills)))
		if ShadButtonSm(c, t, fmt.Sprintf("同步到 %d 个目录 ›", len(profile.EligibleTargetIDs)), "ghost").Clicked() {
			a.tab = 3
		}
		ui.Spacer(c).Grow(1)
		if ShadButtonIcon(c, t, iconSync, "一键同步技能", "sync").Clicked() && !a.busy && len(a.skills) > 0 {
			ids := make([]string, 0, len(a.skills))
			for _, skill := range a.skills {
				ids = append(ids, skill.ID)
			}
			a.startJobLocked("一键同步技能", func() ([]skills.Result, error) {
				a.svc.Check(nil, nil)
				results, err := a.svc.SetSyncSelection(ids)
				if err != nil {
					return results, err
				}
				syncRes := syncResults(a.svc.SyncSelection(skills.SyncOptions{}))
				return append(results, syncRes...), nil
			}, func() { a.checks = a.svc.Check(nil, nil) })
		}
	})
}

var v4ColumnWidths = []float32{210, 112, 112}

func (a *App) renderLibraryViewToggle(c *ui.Context) {
	t := a.theme
	options := []struct {
		mode  int
		icon  *ui.SVG
		label string
	}{
		{0, iconGrid, "卡片"},
		{1, iconList, "列表"},
	}
	ui.Row(c).
		Background(t.Muted).
		Radius(RadiusM).
		Padding(3).
		Gap(2).
		AlignItems(ui.Center).
		Children(func() {
			for _, opt := range options {
				active := a.libraryView == opt.mode
				btn := ui.ButtonBase(c).
					Cursor(ui.CursorPointer).
					Height(30).
					PaddingX(10).
					Gap(6).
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
				buttonMotion(btn).Children(func() {
					ui.Icon(c, opt.icon).Size(13, 13).TextColor(fg)
					ui.Text(c, opt.label).FontSize(FontSizeS).FontWeight(500).TextColor(fg)
				})
				if btn.Clicked() {
					a.libraryView = opt.mode
				}
			}
		})
}

func (a *App) skillLastSyncedLocked(skill skills.Skill) string {
	if version, ok := a.svc.Version(skill.ID); ok && !version.SyncedAt.IsZero() {
		return version.SyncedAt.Local().Format("01-02 15:04")
	}
	return "—"
}

func (a *App) renderLibraryEmpty(c *ui.Context) {
	title := "没有匹配的技能"
	if len(a.skills) == 0 {
		title = "源文件夹为空"
	}
	EmptyState(c, a.theme, title, "")
}

func (a *App) renderLibraryListView(c *ui.Context, visible []skills.Skill, saved []string) {
	t := a.theme
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Height(40).PaddingX(12).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "技能名称").Grow(1).MinWidth(0).TextColor(t.TextMuted).FontSize(12).FontWeight(500)
			for i, label := range []string{"同步目录", "同步状态", "最近同步"} {
				ui.Text(c, label).Width(v4ColumnWidths[i]).Shrink(0).TextColor(t.TextMuted).FontSize(12).FontWeight(500)
			}
			ui.Box(c).Width(32).Shrink(0)
		})
		DividerThemed(c, t)
		if len(visible) == 0 {
			a.renderLibraryEmpty(c)
			return
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for _, skill := range visible {
					a.renderV4Skill(c, skill, slices.Contains(saved, skill.ID))
				}
			})
		})
	})
}

func (a *App) renderV4Skill(c *ui.Context, skill skills.Skill, saved bool) {
	t := a.theme
	summary := a.skillRelationSummaryLocked(skill, saved)
	state, variant, _ := a.skillSyncStatusLocked(skill, saved, summary)
	last := a.skillLastSyncedLocked(skill)

	rowContainer := ui.Row(c).FillWidth().PaddingX(12).PaddingY(14).Gap(16).AlignItems(ui.Center)
	if rowContainer.Hovered() {
		rowContainer.Background(t.SurfaceHover)
	}
	rowContainer.Children(func() {
		row := ui.ButtonBase(c).
			Grow(1).
			MinWidth(0).
			Shrink(1).
			Justify(ui.Start).
			AlignItems(ui.Start).
			Cursor(ui.CursorPointer)
		row.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, skill.Name).
					FontSize(14).
					FontWeight(600).
					TextColor(t.Text).
					MaxLines(1)
				if skill.Description != "" {
					MutedText(c, t, skill.Description).
						MaxLines(2).
						LineHeight(1.45)
				}
			})
		})
		ui.Row(c).Width(v4ColumnWidths[0]).Shrink(0).AlignItems(ui.Center).Clip().Children(func() {
			a.renderSkillDirectoryChips(c, skill, summary, 2)
		})
		ui.Row(c).Width(v4ColumnWidths[1]).Shrink(0).AlignItems(ui.Center).Children(func() {
			StatusBadge(c, t, state, variant)
		})
		MutedText(c, t, last).Width(v4ColumnWidths[2]).Shrink(0)
		ui.Row(c).Width(32).Shrink(0).Center().Children(func() {
			more := ShadButtonSm(c, t, "⋯", "ghost")
			if !a.detailOpen && more.Clicked() {
				a.selectSkillLocked(skill.ID)
				a.detailTab = 0
				a.detailOpen = true
			}
		})
		if !a.detailOpen && row.Clicked() {
			a.selectSkillLocked(skill.ID)
			a.detailTab = 0
			a.detailOpen = true
		}
	})
	DividerThemed(c, t)
}

func (a *App) renderLibraryCardView(c *ui.Context, visible []skills.Skill, saved []string) {
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		if len(visible) == 0 {
			a.renderLibraryEmpty(c)
			return
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(14).PaddingBottom(8).Children(func() {
				for i := 0; i < len(visible); i += 2 {
					ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
						a.renderV4SkillCard(c, visible[i], slices.Contains(saved, visible[i].ID))
						if i+1 < len(visible) {
							a.renderV4SkillCard(c, visible[i+1], slices.Contains(saved, visible[i+1].ID))
						} else {
							ui.Box(c).Grow(1).MinWidth(0)
						}
					})
				}
			})
		})
	})
}

func (a *App) renderV4SkillCard(c *ui.Context, skill skills.Skill, saved bool) {
	t := a.theme
	summary := a.skillRelationSummaryLocked(skill, saved)
	state, variant, _ := a.skillSyncStatusLocked(skill, saved, summary)
	last := a.skillLastSyncedLocked(skill)

	card := ui.Column(c).
		Grow(1).
		MinWidth(0).
		Shrink(1).
		Background(t.Card).
		Border(1, t.Border).
		Radius(RadiusL).
		Padding(18).
		Gap(12).
		Shadow(0, 1, 2, 0, t.ShadowColor)
	if card.Hovered() {
		card.Background(t.Card2)
	}

	openDetail := false
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			titleBtn := ui.ButtonBase(c).
				Grow(1).
				MinWidth(0).
				Shrink(1).
				Justify(ui.Start).
				AlignItems(ui.Center).
				Cursor(ui.CursorPointer)
			titleBtn.Children(func() {
				ui.Text(c, skill.Name).
					FontSize(15).
					FontWeight(600).
					TextColor(t.Text).
					MaxLines(1)
			})
			if titleBtn.Clicked() {
				openDetail = true
			}
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Children(func() {
				StatusBadge(c, t, state, variant)
			})
			more := ShadButtonSm(c, t, "⋯", "ghost")
			more.Shrink(0)
			if more.Clicked() {
				openDetail = true
			}
		})

		bodyBtn := ui.ButtonBase(c).
			FillWidth().
			Grow(1).
			Justify(ui.Start).
			AlignItems(ui.Start).
			Cursor(ui.CursorPointer)
		bodyBtn.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				if skill.Description != "" {
					MutedText(c, t, skill.Description).
						MaxLines(3).
						LineHeight(1.5)
				} else {
					SubtleText(c, t, "暂无描述")
				}
			})
		})
		if bodyBtn.Clicked() {
			openDetail = true
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Clip().Children(func() {
			a.renderSkillDirectoryChips(c, skill, summary, 3)
		})

		DividerThemed(c, t)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			SubtleText(c, t, "最近同步")
			ui.Spacer(c).Grow(1)
			SubtleText(c, t, last)
		})
	})

	if openDetail && !a.detailOpen {
		a.selectSkillLocked(skill.ID)
		a.detailTab = 0
		a.detailOpen = true
	}
}

func (a *App) markdownOptionsLocked(skillDir string) *markdown.Options {
	t := a.theme
	if !a.mdInit {
		a.mdOpts.Extensions = parser.Default | parser.ExtFrontmatter
		a.mdOpts.WrapCode = true
		a.mdInit = true
	}
	a.mdOpts.Theme = &markdown.Theme{
		FontSize:            14,
		LineHeight:          1.65,
		CodeLineHeight:      1.45,
		Text:                t.Text,
		Muted:               t.TextMuted,
		Strong:              t.Text,
		StrongWeight:        600,
		Link:                t.Accent,
		Code:                t.Accent,
		CodeBackground:      t.Muted,
		CodeBlockBackground: t.Card2,
		CodeBlockBorder:     t.Border,
		CodeBlockRadius:     RadiusM,
		QuoteBar:            t.AccentBorder,
		QuoteText:           t.TextMuted,
		Rule:                t.Line,
		TableBorder:         t.Border,
		TableHeader:         t.Card2,
		Checkbox:            t.Accent,
	}
	if skillDir != "" && a.mdSkillDir != skillDir {
		a.mdOpts.LoadImage = markdown.FileImages(skillDir)
		a.mdSkillDir = skillDir
	}
	return &a.mdOpts
}

func markdownSource(path, text string) string {
	lower := strings.ToLower(strings.TrimSpace(path))
	if lower == "" || strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown") {
		return text
	}
	lang := strings.TrimPrefix(strings.ToLower(filepath.Ext(lower)), ".")
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fence + lang + "\n" + text + "\n" + fence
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

	attachments := 0
	for _, file := range a.files {
		if file.Path != skills.SkillFileName {
			attachments++
		}
	}
	isSaved := slices.Contains(a.svc.Profile().SelectedSkillIDs, skill.ID)
	summary := a.skillRelationSummaryLocked(skill, isSaved)
	syncTabLabel := fmt.Sprintf("同步目录 · %d", summary.LinkedCount)
	if summary.EnabledCount > 0 {
		syncTabLabel = fmt.Sprintf("同步目录 · %d/%d", summary.HealthyCount, summary.EnabledCount)
	}

	tabs := []struct {
		id    int
		label string
	}{
		{0, "内容"},
		{1, fmt.Sprintf("附属文件 · %d", attachments)},
		{2, syncTabLabel},
	}

	ui.Row(c).FillWidth().PaddingX(24).Height(44).Gap(6).AlignItems(ui.Center).Background(t.Card2).Children(func() {
		for _, tab := range tabs {
			active := a.detailTab == tab.id
			btn := ui.ButtonBase(c).
				Cursor(ui.CursorPointer).
				Height(30).
				PaddingX(12).
				Radius(RadiusM).
				AlignItems(ui.Center)
			fg := t.TextMuted
			if active {
				btn = btn.Background(t.Card).Border(1, t.Border).Shadow(0, 1, 2, 0, t.ShadowColor)
				fg = t.Text
			} else if btn.Hovered() {
				btn = btn.Background(t.SurfaceHover)
				fg = t.Text
			}
			btn.Children(func() {
				ui.Text(c, tab.label).FontSize(FontSizeS).FontWeight(500).TextColor(fg)
			})
			if btn.Clicked() {
				a.detailTab = tab.id
			}
		}
		ui.Spacer(c).Grow(1)
		SubtleText(c, t, "最近同步 "+a.skillLastSyncedLocked(skill))
	})
	DividerThemed(c, t)

	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(24).Gap(16).Children(func() {
			switch a.detailTab {
			case 1:
				a.renderDetailFiles(c, skill)
			case 2:
				a.renderDetailSyncTargets(c, skill)
			default:
				a.renderDetailMarkdown(c, skill)
			}
		})
	})
}

func (a *App) renderDetailMarkdown(c *ui.Context, skill skills.Skill) {
	t := a.theme
	if len(a.files) > 1 {
		ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
			for _, file := range a.files {
				if file.Binary {
					continue
				}
				active := file.Path == a.detailPath
				style := "ghost"
				if active {
					style = "secondary"
				}
				if ShadButtonSm(c, t, file.Path, style).Clicked() && !active {
					text, digest, err := a.svc.ReadSkillText(skill.ID, file.Path)
					if err == nil {
						a.detailPath, a.detailText, a.detailMD5 = file.Path, text, digest
					} else {
						a.pushNoticeLocked(NoticeError, "读取文件失败", err.Error(), nil)
					}
				}
			}
		})
	} else {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			SubtleText(c, t, skill.Name+"/"+valueOr(a.detailPath, skills.SkillFileName))
		})
	}

	if strings.TrimSpace(a.detailText) == "" {
		EmptyState(c, t, "文件内容为空", "")
		return
	}

	skillDir := a.svc.SkillDir(skill)
	src := markdownSource(a.detailPath, a.detailText)
	ui.Column(c).FillWidth().Children(func() {
		markdown.View(c, src, a.markdownOptionsLocked(skillDir)).FillWidth()
	})
}

func (a *App) renderDetailFiles(c *ui.Context, skill skills.Skill) {
	t := a.theme
	var attachments []skills.FileEntry
	for _, file := range a.files {
		if file.Path != skills.SkillFileName {
			attachments = append(attachments, file)
		}
	}
	if len(attachments) == 0 {
		EmptyState(c, t, "暂无附属文件", "点击顶部「导入文件」可为该 Skill 添加附属脚本或参考文档。")
		return
	}
	ui.Column(c).FillWidth().Children(func() {
		for _, file := range attachments {
			row := ui.Row(c).FillWidth().PaddingX(10).PaddingY(12).Gap(10).AlignItems(ui.Center)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			row.Children(func() {
				ui.Icon(c, iconFile).Size(15, 15).TextColor(t.TextMuted).Shrink(0)
				ui.Text(c, file.Path).Grow(1).MinWidth(0).TextColor(t.Text).FontSize(FontSizeS).MaxLines(1)
				MutedText(c, t, sizeText(file.Size)).Shrink(0)
				if !file.Binary && ShadButtonSm(c, t, "预览", "outline").Clicked() {
					text, digest, err := a.svc.ReadSkillText(skill.ID, file.Path)
					if err == nil {
						a.detailPath, a.detailText, a.detailMD5 = file.Path, text, digest
						a.detailTab = 0
					} else {
						a.pushNoticeLocked(NoticeError, "读取文件失败", err.Error(), nil)
					}
				}
				if ShadButtonSm(c, t, "删除", "danger").Clicked() && !a.busy {
					a.startTaskLocked("删除附件", func() error { return a.svc.RemoveAttachment(skill.ID, file.Path) }, nil)
				}
			})
			DividerThemed(c, t)
		}
	})
}

func (a *App) renderDetailSyncTargets(c *ui.Context, skill skills.Skill) {
	t := a.theme
	profile := a.svc.Profile()
	isSaved := slices.Contains(profile.SelectedSkillIDs, skill.ID)
	summary := a.skillRelationSummaryLocked(skill, isSaved)

	var enabledLinks, disabledLinks []skillTargetLink
	for _, link := range summary.Links {
		if link.Enabled {
			enabledLinks = append(enabledLinks, link)
		} else {
			disabledLinks = append(disabledLinks, link)
		}
	}

	if len(summary.Links) == 0 {
		EmptyState(c, t, "尚未配置同步目录", "前往「同步目录」添加并开启 Agent 目录后，将在此展示关联状态。")
		return
	}

	renderLinkRow := func(link skillTargetLink, muted bool) {
		ui.Row(c).FillWidth().PaddingX(10).PaddingY(12).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					nameColor := t.Text
					if muted {
						nameColor = t.TextMuted
					}
					ui.Text(c, link.Directory.Agent).FontSize(FontSizeS).FontWeight(600).TextColor(nameColor)
					OutlineTag(c, t, link.ScopeLabel)
					if link.Installation != nil && link.Installation.VerifiedRevision != nil {
						OutlineTag(c, t, fmt.Sprintf("v%d", *link.Installation.VerifiedRevision))
					}
				})
				SubtleText(c, t, link.LinkPath).MaxLines(1)
				if link.ErrorDetail != "" {
					ui.Text(c, link.ErrorDetail).FontSize(FontSizeXS).TextColor(t.Danger).MaxLines(2)
				}
			})
			ui.Row(c).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
				StatusBadge(c, t, link.StatusLabel, link.StatusColor)
				if (link.Status == "issue" || link.Status == "pending") && isSaved && link.Enabled && !a.busy {
					targetID := link.Directory.ID
					if ShadButtonSm(c, t, "重试", "outline").Clicked() {
						a.startJobLocked("重试同步", func() ([]skills.Result, error) {
							return syncResults(a.svc.SyncSelection(skills.SyncOptions{
								SkillIDs:  []string{skill.ID},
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

	ui.Column(c).FillWidth().Gap(16).Children(func() {
		if len(enabledLinks) > 0 {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("已启用同步目录 (%d)", len(enabledLinks))).FontSize(FontSizeS).FontWeight(600).TextColor(t.Text)
					ui.Spacer(c).Grow(1)
					if ShadButtonSm(c, t, "管理目录 ›", "ghost").Clicked() {
						a.detailOpen = false
						a.tab = 3
					}
				})
				DividerThemed(c, t)
				for _, link := range enabledLinks {
					renderLinkRow(link, false)
				}
			})
		} else {
			ShadAlert(c, t, "当前没有已开启同步的目录", "前往「同步目录」开启至少一个目录的同步开关即可自动关联。", "info")
		}

		if len(disabledLinks) > 0 {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				SubtleText(c, t, fmt.Sprintf("未开启同步的目录 (%d)", len(disabledLinks)))
				DividerThemed(c, t)
				for _, link := range disabledLinks {
					renderLinkRow(link, true)
				}
			})
		}
	})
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
					if a.svc.HasStore() && ShadButtonSm(c, t, "立即同步", "sync").Clicked() {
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
