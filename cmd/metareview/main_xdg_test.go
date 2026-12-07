package main

import (
	"os"
	"testing"

	"github.com/dsifry/metareview/internal/gitcontext"
)

// TestMain points XDG_DATA_HOME at a throwaway directory for the whole package: `setup --install-hooks` materializes
// the hook scripts under the user's data home (#173), and no test may write into the real one.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "metareview-cli-xdg-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("XDG_DATA_HOME", dir)
	_ = os.Unsetenv(gitcontext.TrunkEnv) // the hooks under test inherit it; a developer's export must not move their base
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
