package config

import (
	"os"
	"testing"

	"github.com/ertugrulhaskan/engram/internal/testenv"
)

// TestMain keeps every test in this package off the developer's real config
// file (see testenv.Run). A test that writes one sets its own XDG_CONFIG_HOME.
func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}
