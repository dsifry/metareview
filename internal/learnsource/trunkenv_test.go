package learnsource

import (
	"os"
	"testing"

	"github.com/dsifry/metareview/internal/gitcontext"
)

// TestMain clears METAREVIEW_TRUNK: a developer who exports it would otherwise move every default base these tests
// resolve (or fail them with an unusable trunk). Tests that exercise it set it themselves.
func TestMain(m *testing.M) {
	_ = os.Unsetenv(gitcontext.TrunkEnv)
	os.Exit(m.Run())
}
