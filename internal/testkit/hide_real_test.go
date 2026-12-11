package testkit

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	unhide := HideFromPath("claude", "codex", "opencode")
	code := m.Run()
	unhide()
	os.Exit(code)
}
