package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const appDir = "castle"

// Paths are the directories castle keeps its files in.
type Paths struct {
	Config string
	State  string
}

// ResolvePaths returns castle's directories on the operating system goos,
// given its environment. It creates nothing.
func ResolvePaths(goos string, getenv func(string) string) (Paths, error) {
	config, err := resolveDir(goos, getenv, "XDG_CONFIG_HOME", ".config", "config")
	if err != nil {
		return Paths{}, fmt.Errorf("finding the config directory: %w", err)
	}
	state, err := resolveDir(goos, getenv, "XDG_STATE_HOME", filepath.Join(".local", "state"), "state")
	if err != nil {
		return Paths{}, fmt.Errorf("finding the state directory: %w", err)
	}
	return Paths{Config: config, State: state}, nil
}

func resolveDir(goos string, getenv func(string) string, xdgVar, homeDir, leaf string) (string, error) {
	// The XDG specification has relative paths ignored.
	if dir := getenv(xdgVar); filepath.IsAbs(dir) {
		return filepath.Join(dir, appDir), nil
	}
	if goos == "windows" {
		appData := getenv("AppData")
		if appData == "" {
			return "", errors.New("%AppData% is not set")
		}
		return filepath.Join(appData, appDir, leaf), nil
	}
	home := getenv("HOME")
	if home == "" {
		return "", errors.New("$HOME is not set")
	}
	if goos == "darwin" {
		return filepath.Join(home, "Library", "Application Support", appDir, leaf), nil
	}
	return filepath.Join(home, homeDir, appDir), nil
}

// EnsureState creates the state directory.
func (p Paths) EnsureState() error { return ensureDir(p.State) }

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating directory: %w", err)
	}
	return nil
}
