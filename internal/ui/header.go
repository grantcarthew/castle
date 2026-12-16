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
	// unreachable says when to offer reconnect. All three are nil for a device
	// that has no status.
	status      func() string
	unreachable func() bool
	reconnect   func()
}

func deviceHeader(h header) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Text(h.name).Role(ui.RoleHeading).Level(h.level).Style(s.FontSize(h.size), strong)
		if h.status == nil {
			return
		}
		ui.Show(func() bool { return h.status() != "" }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(h.status).Role(ui.RoleStatus).Style(muted, s.Grow(1), s.Basis(0), s.MinWidth(0))
				ui.Show(h.unreachable, func() {
					ui.Button("Retry").Label("Retry " + h.name).OnClick(h.reconnect)
				})
			})
		})
	})
}
