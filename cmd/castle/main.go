// Castle controls home devices on the local network.
package main

import (
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/grantcarthew/castle/internal/config"
	"github.com/grantcarthew/castle/internal/elgato"
	"github.com/grantcarthew/castle/internal/philips"
	"github.com/grantcarthew/castle/internal/ui"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}

	if err := preferCPURenderer(); err != nil {
		log.Printf("drawing with MyGo's default renderer: %v", err)
	}

	paths, pathsErr := config.ResolvePaths(runtime.GOOS, os.Getenv)
	// MyGo is always given a directory: its default is one of its own beside
	// castle's config. Nothing can be written under the null device.
	mygoDir := os.DevNull
	if pathsErr == nil {
		mygoDir = paths.State
		if err := paths.EnsureState(); err != nil {
			log.Printf("window state will not be remembered: %v", err)
		}
	}
	mygo.App.SetPath(mygo.PathUserData, mygoDir)
	mygo.App.SetPath(mygo.PathLogs, mygoDir)

	mygo.App.WhenReady(func() {
		model := ui.NewModel(func(address string) ui.LightClient { return elgato.New(address) }, openFan)
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Castle",
			Width:     ui.Width,
			Height:    ui.Height,
			MinWidth:  ui.MinWidth,
			MinHeight: ui.MinHeight,
			StateKey:  "main",
			Content:   mygoui.View(ui.View(model, mygo.App.Quit)),
		})
		mygo.App.OnSecondInstance(func([]string, string) {
			win.Restore()
			win.Focus()
		})
		win.OnFocus(func() { win.Update(func() { model.SetFocused(true) }) })
		win.OnBlur(func() { win.Update(func() { model.SetFocused(false) }) })
		// Fires once the first frame is drawn, so loading cannot delay it.
		win.OnReadyToShow(func() {
			if pathsErr != nil {
				log.Print(pathsErr)
				win.Update(func() { model.Failed(pathsErr) })
				return
			}
			go model.Load(paths, win.Update)
		})
	})
	return mygo.App.Run()
}

func openFan(address string, localPort int, pushed func(philips.Reading, error)) (ui.FanClient, error) {
	client, err := philips.Open(address, localPort, pushed)
	if err != nil {
		// Not client: a nil *philips.Client in the interface would not be nil.
		return nil, err
	}
	return client, nil
}

// preferCPURenderer has MyGo draw without the GPU, whose set-up takes longer
// than the rest of start-up. A MYGO_GPU the user set is kept.
func preferCPURenderer() error {
	const name = "MYGO_GPU"
	if _, set := os.LookupEnv(name); set {
		return nil
	}
	return os.Setenv(name, "0")
}
