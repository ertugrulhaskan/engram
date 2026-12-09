package tui

import (
	"os"
	"testing"

	"github.com/ertugrulhaskan/engram/internal/testenv"
)

// TestMain keeps every test in this package off the developer's real config
// directory (see testenv.Run). A test that writes settings or aliases sets its
// own XDG_CONFIG_HOME.
func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}
