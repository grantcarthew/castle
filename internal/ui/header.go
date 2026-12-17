package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// header names a device and says whether it answers.
type header struct {
	name  string
	level int
	size  float32
	// tile is tileSize wide.
	tile     tile
	tileSize float32
	// health is shown with the status.
	health func() health
	// status gives the status line, with none shown while it is empty.
	// canRetry says when to offer retry, on a button called retryLabel. A
	// spinner shows beside it while busy, unless that is nil.
	status     func() string
	canRetry   func() bool
	busy       func() bool
	retry      func()
	retryLabel string
	// extra makes more controls at the end of the line, where retry does not
	// move them, unless it is nil.
	extra func()
}

func deviceHeader(h header) {
	ui.Row().Style(wide, s.Gap(14), s.Align(s.Center)).Children(func() {
		h.tile.show(h.tileSize)
		ui.Column().Style(stretchy, s.Gap(2)).Children(func() {
			ui.Row().Style(tallLine).Children(func() {
				ui.Text(h.name).Role(ui.RoleHeading).Level(h.level).Style(s.FontSize(h.size), strong, stretchy)
				if h.busy != nil {
					spinnerBox(h.busy, h.name+" state")
				}
				ui.Show(h.canRetry, func() {
					ui.Button(h.retryLabel).Label(h.retryLabel + " " + h.name).
						OnClick(h.retry)
				})
				if h.extra != nil {
					h.extra()
				}
			})
			ui.Show(func() bool { return h.status() != "" }, func() {
				ui.Row().Style(line).Children(func() {
					healthDot(h.health)
					ui.Text(h.status).Role(ui.RoleStatus).Style(muted, stretchy)
				})
			})
		})
	})
}
