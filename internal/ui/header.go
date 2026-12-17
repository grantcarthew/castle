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
	// status gives the status line, with none shown while it is empty.
	// canRetry says when to offer retry.
	status   func() string
	canRetry func() bool
	retry    func()
}

func deviceHeader(h header) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Text(h.name).Role(ui.RoleHeading).Level(h.level).Style(s.FontSize(h.size), strong)
		ui.Show(func() bool { return h.status() != "" }, func() {
			ui.Row().Style(tallLine).Children(func() {
				ui.Text(h.status).Role(ui.RoleStatus).Style(muted, stretchy)
				ui.Show(h.canRetry, func() {
					ui.Button("Retry").Label("Retry " + h.name).OnClick(h.retry)
				})
			})
		})
	})
}
