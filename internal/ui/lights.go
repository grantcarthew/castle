package ui

func lightsPanel(m *Model) {
	devicePanel(m, "Lights", func() {
		for i := range m.config.Peek().Lights {
			deviceEntry(
				func() string { return m.config.Get().Lights[i].Label },
				func() string { return m.config.Get().Lights[i].Address },
			)
		}
	})
}
