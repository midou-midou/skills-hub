package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

var pageTransition = ui.ElementTransition{
	Duration: 185 * time.Millisecond, Colors: true,
	Enter: &ui.Motion{Y: 9},
}

func buttonMotion(btn ui.Element) ui.Element {
	target := float32(1)
	if btn.Pressed() {
		target = .965
	}
	scale := btn.Animate("press", target, 95*time.Millisecond)
	return btn.Scale(scale, scale).Transition(ui.ElementTransition{Colors: true, Duration: 125 * time.Millisecond})
}

// Keep the scrim stationary while the dialog slides. Only overlay roots
// survive removal long enough to play their exit transition.
func drawer(c *ui.Context, open *bool, tint ui.Color, width float32, content func(ui.Element)) {
	if !*open {
		return
	}
	const enter = 245 * time.Millisecond
	const leave = 175 * time.Millisecond
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().Background(tint).
			Transition(ui.ElementTransition{Colors: true, Duration: enter, ExitDuration: leave, Enter: &ui.Motion{}, Exit: &ui.Motion{}})
	})
	ui.DialogBase(c, open, func(back, panel ui.Element) {
		offscreen := &ui.Motion{X: width, Opacity: 1}
		back.Transition(ui.ElementTransition{Colors: true, Duration: enter, ExitDuration: leave, Enter: offscreen, Exit: offscreen})
		content(panel.Absolute().Top(0).Right(0).Bottom(0).Width(width))
	})
}

func syncSwitch(c *ui.Context, t Theme, enabled *bool, busy bool, label string) {
	sw := ui.SwitchBase(c, enabled).Label(label).Disabled(busy).Cursor(ui.CursorPointer).Size(40, 22).Radius(11)
	sw.Changed()
	target := float32(0)
	if *enabled {
		target = 1
	}
	pos := sw.Animate("position", target, 180*time.Millisecond)
	press := float32(0)
	if sw.Pressed() {
		press = 1
	}
	stretch := sw.Animate("press", press, 90*time.Millisecond) * 3
	sw.Background(ui.RGB(142, 155, 178).Mix(t.Success, pos)).Children(func() {
		ui.Box(c).Absolute().Top(3).Left(3+(18-stretch)*pos).Size(16+stretch, 16).Radius(8).
			Background(ui.RGB(255, 255, 255)).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, .2))
	})
}

func statusLight(c *ui.Context, t Theme, busy bool) {
	color, period := t.Success, 3200*time.Millisecond
	if busy {
		color, period = t.Accent, 1400*time.Millisecond
	}
	animate := !c.Instant() && !c.Preferences().ReduceMotion && c.WindowActive() && !c.WindowHidden()
	ui.Box(c).Size(8, 8).Draw(func(p *ui.Painter, r ui.Rect) {
		pulse := float32(.35)
		if animate {
			phase := float64(p.Now().UnixNano()%int64(period)) / float64(period)
			pulse = float32(.5 - .5*math.Cos(2*math.Pi*phase))
			p.After(50 * time.Millisecond)
		}
		p.Shadow(r, 4, 0, 0, 2, 2+3*pulse, color.Alpha(.1+.14*pulse))
		p.Fill(r, color, 4)
	})
}
