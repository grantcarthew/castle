package ui

func fanPanel(m *Model) {
	devicePanel(m, "Fan", func() {
		deviceEntry(
			func() string { return "Philips CX3550" },
			func() string { return m.config.Get().Fan.Address },
		)
	})
}
