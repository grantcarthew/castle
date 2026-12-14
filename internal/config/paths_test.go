package config

import (
	"path/filepath"
	"testing"
)

func TestResolvePaths(t *testing.T) {
	// Absolute on the system running the test, whatever that is.
	home, xdgConfig, xdgState := t.TempDir(), t.TempDir(), t.TempDir()
	xdg := map[string]string{"HOME": home, "XDG_CONFIG_HOME": xdgConfig, "XDG_STATE_HOME": xdgState}
	support := filepath.Join(home, "Library", "Application Support", "castle")
	tests := []struct {
		name    string
		goos    string
		env     map[string]string
		want    Paths
		wantErr bool
	}{
		{"linux defaults", "linux", map[string]string{"HOME": home},
			Paths{filepath.Join(home, ".config", "castle"), filepath.Join(home, ".local", "state", "castle")}, false},
		{"linux xdg", "linux", xdg,
			Paths{filepath.Join(xdgConfig, "castle"), filepath.Join(xdgState, "castle")}, false},
		{"relative xdg ignored", "linux", map[string]string{"HOME": home, "XDG_CONFIG_HOME": "conf", "XDG_STATE_HOME": "state"},
			Paths{filepath.Join(home, ".config", "castle"), filepath.Join(home, ".local", "state", "castle")}, false},
		{"macos defaults", "darwin", map[string]string{"HOME": home},
			Paths{filepath.Join(support, "config"), filepath.Join(support, "state")}, false},
		{"macos xdg", "darwin", xdg,
			Paths{filepath.Join(xdgConfig, "castle"), filepath.Join(xdgState, "castle")}, false},
		{"windows", "windows", map[string]string{"AppData": home},
			Paths{filepath.Join(home, "castle", "config"), filepath.Join(home, "castle", "state")}, false},
		{"no home", "linux", nil, Paths{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolvePaths(tt.goos, func(name string) string { return tt.env[name] })
			if (err != nil) != tt.wantErr {
				t.Fatalf("error %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
