package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, src string) (dir, path string) {
	t.Helper()
	dir = t.TempDir()
	path = filepath.Join(dir, configFile)
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func TestLoadSeedsMissingFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "castle")
	want := Config{
		Lights: [2]Light{{"Left", "172.30.1.53"}, {"Right", "172.30.1.52"}},
		Fan:    Fan{Address: "172.30.1.228", LocalPort: 25683},
	}
	for _, run := range []string{"first", "second"} {
		got, err := Load(dir)
		if err != nil {
			t.Fatalf("%s load: %v", run, err)
		}
		if got != want {
			t.Errorf("%s load gave %+v, want %+v", run, got, want)
		}
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("directory mode %o, want 700", info.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != configFile {
		t.Errorf("directory holds %v, want only %s", entries, configFile)
	}
}

func TestLoadDoesNotReplaceDanglingLink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configFile)
	if err := os.Symlink(filepath.Join(dir, "gone"), path); err != nil {
		t.Skip(err)
	}
	if _, err := Load(dir); !errors.Is(err, fs.ErrExist) {
		t.Errorf("error %v, want fs.ErrExist", err)
	}
	if _, err := os.Readlink(path); err != nil {
		t.Errorf("the link was replaced: %v", err)
	}
}

// source builds a config file that is valid but for what a test changes.
func source(address, label, port string) string {
	return `lights: [{label: ` + label + `, address: ` + address + `}, {label: "B", address: "b.lan"}]
fan: {address: "192.0.2.3", local_port: ` + port + `}`
}

func TestLoadAddresses(t *testing.T) {
	tests := []struct {
		address string
		valid   bool
	}{
		{"172.30.1.53", true},
		{"::1", true},
		{"light-left", true},
		{"light.example.net", true},
		{"3d-printer.lan", true},
		{"", false},
		{" ", false},
		{"http://172.30.1.53", false},
		{"172.30.1.53:9123", false},
		{"light.lan:9123", false},
		{"light.lan/path", false},
		{"172.30.1.999", false},
		{"-light", false},
	}
	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			dir, _ := writeConfig(t, source(`"`+tt.address+`"`, `"A"`, "25683"))
			cfg, err := Load(dir)
			if !tt.valid {
				assertFields(t, err, "lights.0.address")
				const want = "must be a host name or IP address, with no scheme or port"
				if ce, ok := errors.AsType[*Error](err); ok {
					for _, p := range ce.Problems {
						if p.Message != want {
							t.Errorf("message %q, want %q", p.Message, want)
						}
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Lights[0].Address != tt.address {
				t.Errorf("address %q, want %q", cfg.Lights[0].Address, tt.address)
			}
		})
	}
}

func assertFields(t *testing.T, err error, want ...string) {
	t.Helper()
	ce, ok := errors.AsType[*Error](err)
	if !ok {
		t.Fatalf("error %v (%T), want *Error", err, err)
	}
	var got []string
	for _, p := range ce.Problems {
		got = append(got, p.Field)
		if p.Message == "" {
			t.Errorf("problem with %q has no message", p.Field)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("fields %q, want %q (%v)", got, want, err)
	}
}

func TestLoadInvalid(t *testing.T) {
	const fan = "\nfan: {address: \"f\", local_port: 2000}"
	tests := []struct {
		name   string
		src    string
		fields []string
	}{
		{"malformed", "lights: [", []string{""}},
		{"empty", "", []string{"lights", "fan"}},
		{"one light", `lights: [{label: "A", address: "a"}]` + fan, []string{"lights"}},
		{"three lights", `lights: [for l in ["A", "B", "C"] {label: l, address: l}]` + fan, []string{"lights.2"}},
		{"empty label", source(`"a"`, `""`, "2000"), []string{"lights.0.label"}},
		{"address not a string", source(`[1, 2, 3, 4]`, `"A"`, "2000"), []string{"lights.0.address"}},
		{"low port", source(`"a"`, `"A"`, "1023"), []string{"fan.local_port"}},
		{"high port", source(`"a"`, `"A"`, "65536"), []string{"fan.local_port"}},
		{"fractional port", source(`"a"`, `"A"`, "2000.5"), []string{"fan.local_port"}},
		{"value not given", source(`"a"`, `"A"`, "int"), []string{"fan.local_port"}},
		{"unknown field", source(`"a"`, `"A"`, "2000") + "\ncolour: 1", []string{"colour"}},
		{"unknown nested field", source(`"a"`, `"A"`, "2000") + "\nfan: speed: 1", []string{"fan.speed"}},
		{"missing nested field", `lights: [{label: "A", address: "a"}, {label: "B"}]` + fan, []string{"lights.1.address"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, path := writeConfig(t, tt.src)
			_, err := Load(dir)
			assertFields(t, err, tt.fields...)
			if !strings.Contains(err.Error(), path) {
				t.Errorf("error %q does not name %s", err, path)
			}
			after, readErr := os.ReadFile(path)
			if readErr != nil || string(after) != tt.src {
				t.Errorf("file changed to %q (%v)", after, readErr)
			}
		})
	}
}

func TestLoadPortLimits(t *testing.T) {
	for _, port := range []string{"1024", "65535"} {
		dir, _ := writeConfig(t, source(`"a"`, `"A"`, port))
		if _, err := Load(dir); err != nil {
			t.Errorf("port %s: %v", port, err)
		}
	}
}
