package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadState(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    State
		wantErr bool
	}{
		{"off", `{"lights_linked": false}`, State{LightsLinked: false}, false},
		{"field missing", `{}`, DefaultState(), false},
		{"damaged", `{"lights_linked": fal`, DefaultState(), true},
		{"wrong type", `{"lights_linked": "no"}`, DefaultState(), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, stateFile), []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := LoadState(dir)
			if (err != nil) != tt.wantErr {
				t.Errorf("error %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadStateMissing(t *testing.T) {
	got, err := LoadState(t.TempDir())
	if err != nil || got != DefaultState() || !got.LightsLinked {
		t.Errorf("got %+v, %v, want the lights linked and no error", got, err)
	}
}

func TestSaveState(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	for _, want := range []State{{LightsLinked: false}, {LightsLinked: true}} {
		if err := SaveState(dir, want); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadState(dir); err != nil || got != want {
			t.Errorf("got %+v, %v, want %+v", got, err, want)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

func TestSaveStateFailureLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	// A directory in the file's place makes the rename fail.
	if err := os.MkdirAll(filepath.Join(dir, stateFile, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := SaveState(dir, DefaultState()); err == nil {
		t.Fatal("no error")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}
