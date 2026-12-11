package codexcli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"time"

	"github.com/michaelnkr808/arbor/internal/procgroup"
)

const (
	defaultModelsTimeout = 5 * time.Second
	maxModelsOutput      = 2 << 20
	maxModelNames        = 50
	maxModelNameLength   = 64
)

var (
	ErrModelsTooLarge = errors.New("the model list was larger than 2 MiB")
	ErrNoModels       = errors.New("the model list had no usable entries")
)

type capWriter struct {
	buf  bytes.Buffer
	max  int
	over bool
	stop func()
}

func (w *capWriter) Write(p []byte) (int, error) {
	if w.over {
		return len(p), nil
	}
	if w.buf.Len()+len(p) > w.max {
		w.over = true
		w.stop()
		return len(p), nil
	}
	w.buf.Write(p)
	return len(p), nil
}

var withModelsLimit = context.WithTimeout

func (c *Client) BundledModels(ctx context.Context) ([]string, error) {
	if !c.Available() {
		return nil, ErrNotInstalled
	}
	timeout := c.ModelsTimeout
	if timeout <= 0 {
		timeout = defaultModelsTimeout
	}
	ctx, cancel := withModelsLimit(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, c.Bin, "debug", "models", "--bundled")
	cmd.Env = cleanEnv()
	cmd.WaitDelay = time.Second
	out := &capWriter{max: maxModelsOutput, stop: cancel}
	cmd.Stdout = out
	stderr := &tailBuffer{max: maxOutput}
	cmd.Stderr = stderr
	ownGroup(cmd)
	untrack, err := procgroup.Start(cmd)
	if err != nil {
		return nil, &Error{Op: "debug models", Cause: err}
	}
	err = cmd.Wait()
	untrack()
	if out.over {
		return nil, &Error{Op: "debug models", Cause: ErrModelsTooLarge}
	}
	if err != nil {
		return nil, &Error{
			Op:       "debug models",
			Text:     cleanStderr(stderr.data),
			TimedOut: errors.Is(ctx.Err(), context.DeadlineExceeded),
			Canceled: errors.Is(ctx.Err(), context.Canceled),
			Cause:    err,
		}
	}
	return ParseModels(out.buf.Bytes())
}

func ParseModels(data []byte) ([]string, error) {
	var catalog struct {
		Models []json.RawMessage `json:"models"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		return nil, &Error{Op: "debug models", Cause: err}
	}
	var names []string
	seen := map[string]bool{}
	for _, raw := range catalog.Models {
		var entry struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
		}
		if json.Unmarshal(raw, &entry) != nil || entry.Visibility != "list" || !cleanModelName(entry.Slug) || seen[entry.Slug] {
			continue
		}
		seen[entry.Slug] = true
		names = append(names, entry.Slug)
		if len(names) == maxModelNames {
			break
		}
	}
	if len(names) == 0 {
		return nil, &Error{Op: "debug models", Cause: ErrNoModels}
	}
	return names, nil
}

func cleanModelName(s string) bool {
	if s == "" || len(s) > maxModelNameLength || s[0] == '-' || s[0] == '.' || s[0] == '/' {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.', r == '-', r == '_', r == '/', r == ':':
		default:
			return false
		}
	}
	return true
}
