package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const stateFile = "state.json"

// State is what castle remembers between runs. It never holds device state.
type State struct {
	// LightsLinked is the "Both" button: one set of controls drives both lights.
	LightsLinked bool `json:"lights_linked"`
}

// DefaultState is the state of a first run.
func DefaultState() State { return State{LightsLinked: true} }

// LoadState reads state.json in dir. The state is always usable: a missing or
// unreadable file gives the default, the latter with an error worth logging.
func LoadState(dir string) (State, error) {
	path := filepath.Join(dir, stateFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultState(), nil
	}
	if err != nil {
		return DefaultState(), fmt.Errorf("reading state: %w", err)
	}
	st := DefaultState()
	if err := json.Unmarshal(data, &st); err != nil {
		return DefaultState(), fmt.Errorf("reading state %s: %w", path, err)
	}
	return st, nil
}

// SaveState replaces state.json in dir atomically.
func SaveState(dir string, st State) (err error) {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding state: %w", err)
	}
	if err := ensureDir(dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, stateFile+".*.tmp")
	if err != nil {
		return fmt.Errorf("saving state: %w", err)
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("saving state: %w", errors.Join(err, os.Remove(f.Name())))
		}
	}()
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, stateFile))
}
