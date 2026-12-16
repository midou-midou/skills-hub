package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDrawerMotion(t *testing.T) {
	open := false
	view := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255))
		drawer(c, &open, ui.RGBA(0, 0, 0, .25), 140, func(panel ui.Element) {
			panel.Background(ui.RGB(0, 0, 0))
		})
	}, 320, 180)
	open = true
	view.Frame()
	if view.Image().RGBAAt(200, 90).R < 100 {
		t.Fatal("drawer appeared without sliding")
	}
	view.Advance(300 * time.Millisecond)
	if view.Image().RGBAAt(200, 90).R > 10 {
		t.Fatal("drawer did not open")
	}
	view.Key(0, ui.KeyEscape)
	view.Advance(30 * time.Millisecond)
	if open || view.Image().RGBAAt(310, 90).R > 100 {
		t.Fatal("expected closing drawer after Escape")
	}
	view.Advance(200 * time.Millisecond)
	if view.Image().RGBAAt(310, 90).R < 250 {
		t.Fatal("drawer still visible")
	}
	view.SetPreferences(ui.Preferences{ReduceMotion: true})
	open = true
	view.Frame()
	if view.Image().RGBAAt(200, 90).R > 10 {
		t.Fatal("reduced motion delayed drawer")
	}
}

func TestSyncSwitchMotion(t *testing.T) {
	on := false
	view := ui.NewTester(func(c *ui.Context) {
		enabled := on
		syncSwitch(c, v4Theme(), &enabled, false, "sync")
		on = enabled
	}, 80, 48)
	view.ClickAt(10, 10)
	if !on {
		t.Fatal("switch did not activate")
	}
	view.Advance(220 * time.Millisecond)
	if view.Image().RGBAAt(29, 11).R < 230 {
		t.Fatal("thumb did not move")
	}
}

func TestRapidPageChanges(t *testing.T) {
	tab := 0
	view := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255)).Children(func() {
			ui.Box(c).Key(tab).Fill().Transition(pageTransition).Background(ui.RGB(0, 0, 0))
		})
	}, 160, 100)
	for _, next := range []int{3, 5, 0} {
		tab = next
		view.Frame()
		view.Advance(45 * time.Millisecond)
		if view.Image().RGBAAt(80, 50).R == 0 {
			t.Fatal("expected a page transition")
		}
	}
	view.Advance(250 * time.Millisecond)
	if view.Image().RGBAAt(80, 50).R != 0 {
		t.Fatal("page did not settle")
	}
}
