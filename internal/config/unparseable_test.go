package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The package's central promise: a config that exists but does not parse is
// reported as ErrUnparseable by the reader, and no writer replaces it. A
// writer that answered it with defaults would drop the user's projectAliases,
// and the next promote would place an aliased project's memories in global/.
func TestAnUnparseableConfigIsRefusedByEveryPath(t *testing.T) {
	for name, broken := range map[string]string{
		"a syntax error":     `{"theme": "crt",}`,
		"a wrong value type": `{"theme": "crt", "scanRoots": "not-a-list"}`,
		"not an object":      `["crt"]`,
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", home)
			p := filepath.Join(home, "engram", "config.json")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(broken), 0o644); err != nil {
				t.Fatal(err)
			}
			unchanged := func(after string) {
				t.Helper()
				if b, _ := os.ReadFile(p); string(b) != broken {
					t.Errorf("%s rewrote the unparseable file:\n%s", after, b)
				}
			}

			_, err := Read()
			if !errors.Is(err, ErrUnparseable) {
				t.Errorf("Read = %v, want ErrUnparseable", err)
			}
			if err != nil && !strings.Contains(err.Error(), p) {
				t.Errorf("Read's error %q does not name the file", err)
			}

			err = Update(func(c *Config) error { c.Theme = "paperback"; return nil })
			if !errors.Is(err, ErrUnparseable) {
				t.Errorf("Update = %v, want ErrUnparseable", err)
			}
			unchanged("Update")

			if err := Save(Config{Theme: "paperback"}); !errors.Is(err, ErrUnparseable) {
				t.Errorf("Save = %v, want ErrUnparseable", err)
			}
			unchanged("Save")
		})
	}
}

// A mutation that refuses comes back as its own error, with nothing written:
// neither a new file nor a change to an existing one.
func TestUpdateWritesNothingWhenTheMutationRefuses(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	p := filepath.Join(home, "engram", "config.json")
	refused := errors.New("not this alias")

	err := Update(func(c *Config) error { c.Theme = "crt"; return refused })
	if !errors.Is(err, refused) {
		t.Errorf("Update = %v, want the mutation's own error", err)
	}
	if _, statErr := os.Stat(p); !os.IsNotExist(statErr) {
		t.Errorf("a refused mutation created the config (stat: %v)", statErr)
	}

	if err := Update(func(c *Config) error { c.Theme = "crt"; return nil }); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(p)
	if err := Update(func(c *Config) error { c.Theme = "paperback"; return refused }); !errors.Is(err, refused) {
		t.Errorf("Update = %v, want the mutation's own error", err)
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Errorf("a refused mutation changed the config:\n%s", after)
	}
}

// XDG says a relative $XDG_CONFIG_HOME is invalid and must be ignored. Taken as
// it was, the config, the aliases in it and the team store clone all moved with
// whichever directory engram was started from.
func TestDirIgnoresARelativeXDGConfigHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	want := filepath.Join(home, ".config", "engram")
	for _, rel := range []string{".config", "conf/dir", "."} {
		t.Setenv("XDG_CONFIG_HOME", rel)
		got, err := Dir()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("XDG_CONFIG_HOME=%q: Dir() = %q, want the ~/.config fallback %q", rel, got, want)
		}
	}
}

// The file is meant to be opened and edited by hand (/settings): it ends with
// a newline, and "&", "<" and ">" are written as themselves, not as \u0026.
func TestTheConfigIsWrittenForAHumanToRead(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	p := filepath.Join(home, "engram", "config.json")

	check := func(wantParts ...string) {
		t.Helper()
		raw := string(must(os.ReadFile(p)))
		if !strings.HasSuffix(raw, "}\n") || strings.HasSuffix(raw, "\n\n") {
			t.Errorf("the file does not end with exactly one newline: %q", raw)
		}
		if strings.Contains(raw, `\u00`) {
			t.Errorf("the file escapes characters a person would type:\n%s", raw)
		}
		for _, part := range wantParts {
			if !strings.Contains(raw, part) {
				t.Errorf("the file lacks %s:\n%s", part, raw)
			}
		}
	}

	if err := Update(func(c *Config) error {
		c.Editor = "edit <file> & wait"
		c.ScanRoots = []string{"/srv/r&d"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check(`"editor": "edit <file> & wait"`, `"/srv/r&d"`)
	if got := load(); got.Editor != "edit <file> & wait" || got.ScanRoots[0] != "/srv/r&d" {
		t.Errorf("round trip changed a value: %+v", got)
	}

	// The same with a key this version does not know, which takes another path.
	raw := strings.Replace(string(must(os.ReadFile(p))), "{", `{"a&b": "<kept>",`, 1)
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Update(func(c *Config) error { c.Theme = "crt"; return nil }); err != nil {
		t.Fatal(err)
	}
	check(`"a&b": "<kept>"`, `"editor": "edit <file> & wait"`, `"theme": "crt"`)
}
