// Package config loads castle's configuration and remembered state, and knows
// where both are kept.
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
)

const configFile = "config.cue"

//go:embed schema.cue
var schemaSource string

//go:embed default.cue
var defaultSource string

// Config is the content of config.cue.
type Config struct {
	// Lights are in panel order.
	Lights [2]Light `json:"lights"`
	Fan    Fan      `json:"fan"`
}

// Light is one Elgato light.
type Light struct {
	Label   string `json:"label"`
	Address string `json:"address"`
}

// Fan is the Philips fan.
type Fan struct {
	Address string `json:"address"`
	// LocalPort is the UDP port castle sends from.
	LocalPort int `json:"local_port"`
}

// Error reports a config file that could not be used.
type Error struct {
	Path     string
	Problems []Problem
	cause    error
}

// Problem is one thing wrong with a config file.
type Problem struct {
	// Field is the path of the offending field, such as lights.0.address, or
	// empty when the problem is not in one field.
	Field   string
	Message string
}

func (p Problem) String() string {
	if p.Field == "" {
		return p.Message
	}
	return p.Field + ": " + p.Message
}

func (e *Error) Error() string {
	return "config " + e.Path + ": " + strings.ReplaceAll(e.Summary(), "\n", "; ")
}

// Summary lists the problems, one to a line, without the path.
func (e *Error) Summary() string {
	problems := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		problems[i] = p.String()
	}
	return strings.Join(problems, "\n")
}

func (e *Error) Unwrap() error { return e.cause }

// Load reads config.cue in dir, first writing the default one if there is
// none. A file that cannot be used is left unchanged and gives an *Error.
func Load(dir string) (Config, error) {
	path := filepath.Join(dir, configFile)
	src, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		src = []byte(defaultSource)
		err = seed(path, src)
	}
	if err != nil {
		return Config{}, &Error{Path: path, Problems: []Problem{{Message: err.Error()}}, cause: err}
	}
	return parse(path, src)
}

// seed writes a new file, and fails if path exists in any form.
func seed(path string, src []byte) error {
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("creating the default config: %w", err)
	}
	_, err = f.Write(src)
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("writing the default config: %w", errors.Join(err, os.Remove(path)))
	}
	return nil
}

func parse(path string, src []byte) (Config, error) {
	ctx := cuecontext.New()
	schema := ctx.CompileString(schemaSource, cue.Filename("schema.cue")).LookupPath(cue.ParsePath("#Config"))
	if err := schema.Err(); err != nil {
		return Config{}, fmt.Errorf("compiling the config schema: %w", err)
	}
	file := ctx.CompileBytes(src, cue.Filename(path))
	if err := file.Err(); err != nil {
		return Config{}, invalid(path, err)
	}
	v := schema.Unify(file)
	if err := v.Validate(cue.Concrete(true)); err != nil {
		return Config{}, invalid(path, err)
	}
	var cfg Config
	if err := v.Decode(&cfg); err != nil {
		return Config{}, invalid(path, err)
	}
	return cfg, nil
}

func invalid(path string, err error) *Error {
	e := &Error{Path: path, cause: err}
	for _, ce := range cueerrors.Errors(err) {
		format, args := ce.Msg()
		p := Problem{
			Field:   strings.TrimPrefix(strings.Join(ce.Path(), "."), "#Config."),
			Message: fmt.Sprintf(format, args...),
		}
		if pos := ce.Position(); p.Field == "" && pos.Filename() == path {
			p.Message = fmt.Sprintf("line %d: %s", pos.Line(), p.Message)
		}
		// CUE follows a field's error with every alternative that failed too.
		repeated := func(q Problem) bool { return q.Field == p.Field && (p.Field != "" || q == p) }
		if !slices.ContainsFunc(e.Problems, repeated) {
			e.Problems = append(e.Problems, p)
		}
	}
	return e
}
