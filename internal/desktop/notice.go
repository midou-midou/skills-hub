package desktop

import (
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"skills-hub/internal/skills"
)

// NoticeLevel classifies bottom Liquid Glass notifications by severity.
type NoticeLevel string

const (
	NoticeInfo    NoticeLevel = "info"    // 灰：普通提示 / 进行中 / 无变更
	NoticeSuccess NoticeLevel = "success" // 绿：成功
	NoticeWarning NoticeLevel = "warning" // 橘黄：警告 / 部分异常 / 冲突
	NoticeError   NoticeLevel = "error"   // 红：错误 / 失败
)

// Notice is one unified notification rendered in the bottom Liquid Glass dock.
type Notice struct {
	ID      uint64
	Level   NoticeLevel
	Title   string
	Message string
	Results []skills.Result
}

type glassNoticePalette struct {
	tint    ui.Color
	border  ui.Color
	accent  ui.Color
	titleFg ui.Color
	bodyFg  ui.Color
	btnBg   ui.Color
}

func noticePalette(level NoticeLevel) glassNoticePalette {
	switch level {
	case NoticeSuccess:
		return glassNoticePalette{
			tint:    ui.RGBA(22, 163, 74, 0.16),
			border:  ui.RGBA(34, 197, 94, 0.42),
			accent:  ui.RGB(21, 128, 61),
			titleFg: ui.RGB(18, 74, 42),
			bodyFg:  ui.RGB(30, 96, 58),
			btnBg:   ui.RGBA(22, 163, 74, 0.14),
		}
	case NoticeWarning:
		return glassNoticePalette{
			tint:    ui.RGBA(245, 158, 11, 0.19),
			border:  ui.RGBA(245, 158, 11, 0.48),
			accent:  ui.RGB(217, 119, 6),
			titleFg: ui.RGB(130, 62, 10),
			bodyFg:  ui.RGB(154, 78, 18),
			btnBg:   ui.RGBA(245, 158, 11, 0.16),
		}
	case NoticeError:
		return glassNoticePalette{
			tint:    ui.RGBA(239, 68, 68, 0.17),
			border:  ui.RGBA(239, 68, 68, 0.46),
			accent:  ui.RGB(220, 38, 38),
			titleFg: ui.RGB(138, 28, 28),
			bodyFg:  ui.RGB(158, 42, 42),
			btnBg:   ui.RGBA(239, 68, 68, 0.15),
		}
	default: // NoticeInfo (gray)
		return glassNoticePalette{
			tint:    ui.RGBA(115, 125, 134, 0.15),
			border:  ui.RGBA(125, 136, 146, 0.34),
			accent:  ui.RGB(100, 110, 120),
			titleFg: ui.RGB(36, 42, 48),
			bodyFg:  ui.RGB(72, 82, 90),
			btnBg:   ui.RGBA(115, 125, 134, 0.14),
		}
	}
}

// pushNoticeLocked appends a notification to the bottom Liquid Glass dock.
// Caller must hold a.mu.
func (a *App) pushNoticeLocked(level NoticeLevel, title, message string, results []skills.Result) {
	title = strings.TrimSpace(title)
	message = strings.TrimSpace(message)
	if title == "" && message == "" {
		return
	}
	a.nextNoticeID++
	id := a.nextNoticeID
	notice := Notice{
		ID:      id,
		Level:   level,
		Title:   title,
		Message: message,
		Results: results,
	}
	a.notices = append(a.notices, notice)
	if len(a.notices) > 3 {
		a.notices = a.notices[len(a.notices)-3:]
	}

	var ttl time.Duration
	switch level {
	case NoticeInfo:
		ttl = 3500 * time.Millisecond
	case NoticeSuccess:
		ttl = 4 * time.Second
	case NoticeWarning:
		if len(results) == 0 {
			ttl = 6 * time.Second
		}
	case NoticeError:
		// Errors stay visible until dismissed.
		ttl = 0
	}
	if ttl > 0 {
		time.AfterFunc(ttl, func() {
			a.mu.Lock()
			if a.expandedNotice == id {
				a.mu.Unlock()
				return
			}
			removed := a.dismissNoticeLocked(id)
			a.mu.Unlock()
			if removed {
				a.invalidate()
			}
		})
	}
}

func (a *App) dismissNoticeLocked(id uint64) bool {
	for i, n := range a.notices {
		if n.ID == id {
			a.notices = append(a.notices[:i], a.notices[i+1:]...)
			if a.expandedNotice == id {
				a.expandedNotice = 0
			}
			return true
		}
	}
	return false
}

func classifyJobResults(results []skills.Result, err error) NoticeLevel {
	if err != nil {
		return NoticeError
	}
	if len(results) == 0 {
		return NoticeSuccess
	}
	var okCount, warnCount, errCount, unchangedCount int
	for _, r := range results {
		switch r.Status {
		case skills.StatusOK:
			okCount++
		case skills.StatusUnchanged:
			unchangedCount++
		case skills.StatusConflict, skills.StatusBrokenLink, skills.StatusRetry:
			warnCount++
		default:
			errCount++
		}
	}
	switch {
	case errCount > 0 && okCount == 0 && unchangedCount == 0 && warnCount == 0:
		return NoticeError
	case errCount > 0 || warnCount > 0:
		return NoticeWarning
	case okCount > 0:
		return NoticeSuccess
	default:
		return NoticeInfo
	}
}

func (a *App) pushJobNoticeLocked(title string, results []skills.Result, err error) {
	if err != nil {
		a.pushNoticeLocked(NoticeError, title+"失败", err.Error(), results)
		return
	}
	if title == "启动检查" && len(results) == 0 {
		return
	}
	level := classifyJobResults(results, nil)
	summary := summarize(results)
	if len(results) == 0 {
		summary = ""
	}
	a.pushNoticeLocked(level, title+"完成", summary, results)
}

func glassActionPill(c *ui.Context, label string, pal glassNoticePalette) ui.Element {
	btn := ui.ButtonBase(c).
		Cursor(ui.CursorPointer).
		Radius(RadiusFull).
		PaddingX(9).
		PaddingY(3).
		AlignItems(ui.Center).
		Shrink(0)
	if btn.Hovered() {
		btn = btn.Background(pal.btnBg)
	}
	return btn.Children(func() {
		ui.Text(c, label).FontSize(FontSizeXS).FontWeight(600).TextColor(pal.titleFg)
	})
}

func (a *App) renderGlassNoticeBar(c *ui.Context, level NoticeLevel, title, message string, busy bool, actionLabel string, onAction func(), dismissible bool, onDismiss func(), extra func()) {
	pal := noticePalette(level)
	ui.Column(c).
		Material(glass.Glass{
			Style:   glass.Regular,
			Tint:    pal.tint,
			Clarity: 0.35,
		}).
		Border(1, pal.border).
		Radius(18).
		PaddingX(16).
		PaddingY(10).
		Gap(8).
		MinWidth(260).
		MaxWidth(580).
		Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.12)).
		Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if busy {
					ui.Spinner(c)
				} else {
					ui.Box(c).Size(8, 8).Radius(4).Background(pal.accent).Shrink(0)
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					if title != "" && message != "" {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, title).FontSize(FontSizeS).FontWeight(600).TextColor(pal.titleFg).Shrink(0)
							ui.Text(c, message).Grow(1).MinWidth(0).FontSize(FontSizeS).TextColor(pal.bodyFg).MaxLines(2)
						})
					} else if title != "" {
						ui.Text(c, title).FontSize(FontSizeS).FontWeight(600).TextColor(pal.titleFg).MaxLines(2)
					} else {
						ui.Text(c, message).FontSize(FontSizeS).FontWeight(500).TextColor(pal.titleFg).MaxLines(2)
					}
				})
				if actionLabel != "" && onAction != nil {
					if glassActionPill(c, actionLabel, pal).Clicked() {
						onAction()
					}
				}
				if dismissible && onDismiss != nil {
					if glassActionPill(c, "×", pal).Clicked() {
						onDismiss()
					}
				}
			})
			if extra != nil {
				extra()
			}
		})
}

func (a *App) renderBottomNotices(c *ui.Context) {
	// Forward any legacy formMessage into the unified bottom notice queue.
	if a.formMessage != "" {
		a.pushNoticeLocked(NoticeWarning, a.formMessage, "", nil)
		a.formMessage = ""
	}

	var storeErr error
	var remoteStatus skills.RemoteRepoStatus
	if a.svc != nil {
		storeErr = a.svc.StoreError()
		remoteStatus = a.svc.Profile().RemoteStatus
	}
	showRemote := (remoteStatus.State == skills.RemoteUpdatesAvailable || remoteStatus.State == skills.RemoteError) &&
		(remoteStatus.CheckedAt.IsZero() || !remoteStatus.CheckedAt.Equal(a.dismissedRemote))

	hasAny := a.openErr != nil || storeErr != nil || showRemote || a.busy || len(a.notices) > 0
	if !hasAny {
		return
	}

	ui.Column(c).
		Absolute().
		Transition(ui.ElementTransition{Enter: &ui.Motion{Y: 12}, Exit: &ui.Motion{Y: 8}}).Left(264).
		Right(24).
		Bottom(20).
		AlignItems(ui.Center).
		Gap(8).
		PassThrough().
		Children(func() {
			if a.openErr != nil {
				a.renderGlassNoticeBar(c, NoticeError, "配置读取失败", a.openErr.Error(), false, "", nil, false, nil, nil)
			}
			if storeErr != nil {
				a.renderGlassNoticeBar(c, NoticeError, "仓库源不可用", storeErr.Error(), false, "", nil, false, nil, nil)
			}
			if showRemote {
				checkedAt := remoteStatus.CheckedAt
				if remoteStatus.State == skills.RemoteError {
					a.renderGlassNoticeBar(c, NoticeError, "远端检查失败", remoteStatus.Message, false, "查看", func() {
						a.tab = 5
					}, true, func() {
						a.dismissedRemote = checkedAt
					}, nil)
				} else {
					a.renderGlassNoticeBar(c, NoticeWarning, "远端有更新", "源仓库存在可拉取的新版本", false, "查看", func() {
						a.tab = 5
					}, true, func() {
						a.dismissedRemote = checkedAt
					}, nil)
				}
			}

			// Snapshot notices slice because dismiss clicks may mutate a.notices.
			snapshot := append([]Notice(nil), a.notices...)
			for _, notice := range snapshot {
				n := notice
				actionLabel := ""
				var onAction func()
				var extra func()
				if len(n.Results) > 0 {
					expanded := a.expandedNotice == n.ID
					actionLabel = "详情"
					if expanded {
						actionLabel = "收起"
					}
					onAction = func() {
						if a.expandedNotice == n.ID {
							a.expandedNotice = 0
						} else {
							a.expandedNotice = n.ID
						}
					}
					if expanded {
						extra = func() {
							ui.Box(c).Height(1).FillWidth().Background(noticePalette(n.Level).border)
							ui.Column(c).FillWidth().MaxHeight(150).Children(func() {
								ui.Scroll(c).FillWidth().Children(func() {
									ui.Column(c).FillWidth().Gap(5).Children(func() {
										for _, res := range n.Results {
											a.renderGlassResultRow(c, res)
										}
									})
								})
							})
						}
					}
				}
				a.renderGlassNoticeBar(c, n.Level, n.Title, n.Message, false, actionLabel, onAction, true, func() {
					a.dismissNoticeLocked(n.ID)
				}, extra)
			}

			if a.busy {
				a.renderGlassNoticeBar(c, NoticeInfo, a.progress.Text(), "", true, "", nil, false, nil, nil)
			}
		})
}

func (a *App) renderGlassResultRow(c *ui.Context, res skills.Result) {
	level := NoticeInfo
	switch res.Status {
	case skills.StatusOK:
		level = NoticeSuccess
	case skills.StatusUnchanged:
		level = NoticeInfo
	case skills.StatusConflict, skills.StatusBrokenLink, skills.StatusRetry:
		level = NoticeWarning
	default:
		level = NoticeError
	}
	pal := noticePalette(level)
	label := strings.TrimSpace(res.SkillName)
	if res.TargetPath != "" {
		if label != "" {
			label += " → "
		}
		label += res.TargetPath
	}
	if label == "" {
		label = res.Action
	}
	msg := res.Message
	if msg == "" {
		msg = statusText(res.Status)
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(pal.accent).Shrink(0)
		ui.Text(c, label).Grow(1).MinWidth(0).FontSize(FontSizeXS).FontWeight(500).TextColor(pal.titleFg).MaxLines(1)
		ui.Text(c, msg).FontSize(FontSizeXS).TextColor(pal.bodyFg).MaxLines(1).Shrink(0)
	})
}
