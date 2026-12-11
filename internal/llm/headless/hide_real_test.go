//go:build !live

package headless

import (
	"os"
	"testing"

	"github.com/michaelnkr808/arbor/internal/testkit"
)

func TestMain(m *testing.M) {
	unhide := testkit.HideFromPath("claude", "codex", "opencode")
	code := m.Run()
	unhide()
	os.Exit(code)
}
