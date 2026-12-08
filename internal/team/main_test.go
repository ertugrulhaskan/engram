package team

import (
	"os"
	"testing"

	"github.com/ertugrulhaskan/engram/internal/testenv"
)

// TestMain keeps every test in this package off the developer's real config
// directory, which is also where the real team store is cloned (see
// testenv.Run). A test that needs a store sets its own XDG_CONFIG_HOME.
func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}
