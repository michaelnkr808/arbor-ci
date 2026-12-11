package modellist

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/michaelnkr808/arbor/internal/programs"
)

const (
	DefaultTimeout = 3 * time.Second
	CacheFor       = 60 * time.Second
	MaxStderrLine  = 200
	killGrace      = time.Second
	maxStderrRead  = 64 << 10
	standaloneFlag = "--standalone"
)

var (
	ErrNoCommand    = errors.New("Arbor does not ask this program for its models")
	ErrNotInstalled = errors.New("the program is not installed (not on your PATH)")
	ErrTimedOut     = errors.New("the program did not answer in time")
	ErrNoModels     = errors.New("the program listed no models")
	ErrUnsafeArgs   = errors.New("the models command would start a background service, so it was not run")
)

type ExitError struct {
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	if e.Stderr == "" {
		return fmt.Sprintf("the program failed (exit %d)", e.Code)
	}
	return fmt.Sprintf("the program failed (exit %d): %s", e.Code, e.Stderr)
}

type Result struct {
	Names   []string
	Refused int
	At      time.Time
}

func List(ctx context.Context, kind programs.Kind) (names []string, at time.Time, err error) {
	res, err := Get(ctx, kind)
	if err != nil {
		return nil, time.Time{}, err
	}
	return res.Names, res.At, nil
}

func Get(ctx context.Context, kind programs.Kind) (Result, error) {
	return shared.get(ctx, kind)
}

var shared = newLister()

type lister struct {
	lookPath func(string) (string, error)
	runCmd   func(ctx context.Context, path string, args, env []string) (string, error)
	timer    func(d time.Duration) (<-chan time.Time, func() bool)
	timeout  time.Duration
	ttl      time.Duration
	now      func() time.Time

	mu      sync.Mutex
	entries map[string]*entry
}

type entry struct {
	res     Result
	expires time.Time
	flight  *flight
	dying   *flight
}

type flight struct {
	done    chan struct{}
	cancel  context.CancelCauseFunc
	waiters int
	res     Result
	err     error
}

func newLister() *lister {
	return &lister{
		lookPath: exec.LookPath,
		runCmd:   runModels,
		timer: func(d time.Duration) (<-chan time.Time, func() bool) {
			t := time.NewTimer(d)
			return t.C, t.Stop
		},
		timeout: DefaultTimeout,
		ttl:     CacheFor,
		now:     time.Now,
		entries: map[string]*entry{},
	}
}

func (l *lister) get(ctx context.Context, kind programs.Kind) (Result, error) {
	args := kind.ModelsArgs()
	if !kind.Known() || args == nil {
		return Result{}, ErrNoCommand
	}
	if ctx.Err() != nil {
		return Result{}, ctxError(ctx)
	}
	var f *flight
	var e *entry
	for f == nil {
		l.mu.Lock()
		e = l.entries[kind.ID]
		if e == nil {
			e = &entry{}
			l.entries[kind.ID] = e
		}
		if !e.expires.IsZero() && l.now().Before(e.expires) {
			res := copyResult(e.res)
			l.mu.Unlock()
			return res, nil
		}
		if d := e.dying; d != nil {
			l.mu.Unlock()
			select {
			case <-d.done:
			case <-ctx.Done():
				return Result{}, ctxError(ctx)
			}
			continue
		}
		f = e.flight
		if f == nil {
			timeout := l.timeout
			if dl, ok := ctx.Deadline(); ok {
				timeout = min(timeout, time.Until(dl))
			}
			fctx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
			f = &flight{done: make(chan struct{}), cancel: cancel}
			e.flight = f
			go l.run(fctx, timeout, kind, args, e, f)
		}
		f.waiters++
		l.mu.Unlock()
	}

	select {
	case <-f.done:
		return copyResult(f.res), f.err
	case <-ctx.Done():
		l.mu.Lock()
		f.waiters--
		detached := f.waiters == 0 && e.flight == f
		if detached {
			f.cancel(nil)
			e.flight = nil
			e.dying = f
		}
		l.mu.Unlock()
		if detached {
			<-f.done
		}
		return Result{}, ctxError(ctx)
	}
}

func (l *lister) waiting(id string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := l.entries[id]; e != nil && e.flight != nil {
		return e.flight.waiters
	}
	return 0
}

func copyResult(r Result) Result {
	r.Names = slices.Clone(r.Names)
	return r
}

func ctxError(ctx context.Context) error {
	if errors.Is(context.Cause(ctx), ErrTimedOut) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrTimedOut
	}
	return ctx.Err()
}

func (l *lister) run(ctx context.Context, timeout time.Duration, kind programs.Kind, args []string, e *entry, f *flight) {
	fire, stop := l.timer(timeout)
	go func() {
		select {
		case <-fire:
			f.cancel(ErrTimedOut)
		case <-ctx.Done():
		}
	}()
	res, err := l.fetch(ctx, kind, args)
	stop()
	f.cancel(nil)
	l.mu.Lock()
	f.res, f.err = res, err
	if e.flight == f {
		if err == nil {
			e.res = res
			e.expires = res.At.Add(l.ttl)
		}
		e.flight = nil
	}
	if e.dying == f {
		e.dying = nil
	}
	l.mu.Unlock()
	close(f.done)
}

func (l *lister) fetch(ctx context.Context, kind programs.Kind, args []string) (Result, error) {
	path, err := l.lookPath(kind.Program)
	if err != nil {
		return Result{}, ErrNotInstalled
	}
	out, err := l.runCmd(ctx, path, args, cleanEnv(kind))
	if err != nil {
		return Result{}, err
	}
	names, refused := kind.ParseModels(out)
	if len(names) == 0 {
		return Result{Refused: refused}, ErrNoModels
	}
	return Result{Names: names, Refused: refused, At: l.now()}, nil
}

var passedEnv = []string{
	"PATH", "HOME", "USER", "LOGNAME", "LANG", "LC_ALL", "LC_CTYPE", "TMPDIR",
	"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY",
	"http_proxy", "https_proxy", "no_proxy", "all_proxy",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS",
}

const defaultPath = "/usr/bin:/bin"

var secretSuffixes = []string{"_API_KEY", "_TOKEN", "_KEY", "_SECRET", "_PASSWORD"}

func isSecretName(name string) bool {
	upper := strings.ToUpper(name)
	for _, s := range secretSuffixes {
		if strings.HasSuffix(upper, s) {
			return true
		}
	}
	return false
}

func cleanEnv(kind programs.Kind) []string {
	env := []string{}
	havePath := false
	for _, k := range passedEnv {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
			havePath = havePath || k == "PATH"
		}
	}
	if !havePath {
		env = append(env, "PATH="+defaultPath)
	}
	if kind.ID == programs.IDOpenCode {
		for _, kv := range os.Environ() {
			name, _, _ := strings.Cut(kv, "=")
			if strings.HasPrefix(name, "OPENCODE_") && !isSecretName(name) {
				env = append(env, kv)
			}
		}
	}
	return env
}

func runModels(ctx context.Context, path string, args, env []string) (string, error) {
	if !slices.Contains(args, standaloneFlag) {
		return "", ErrUnsafeArgs
	}
	if !filepath.IsAbs(path) {
		return "", ErrNotInstalled
	}
	dir, err := os.MkdirTemp("", "arbor-models-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	cmd.Env = append([]string{}, env...)
	cmd.Stdin = nil
	var stdout capped
	stdout.max = programs.MaxModelsOutput + 1
	var stderr capped
	stderr.max = maxStderrRead
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGroup(cmd) }
	cmd.WaitDelay = killGrace

	if err := cmd.Start(); err != nil {
		return "", err
	}
	werr := cmd.Wait()
	_ = killGroup(cmd)
	if errors.Is(werr, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		werr = nil
	}

	if ctx.Err() != nil {
		return "", ctxError(ctx)
	}
	if werr != nil {
		var ee *exec.ExitError
		if errors.As(werr, &ee) {
			return "", &ExitError{Code: ee.ExitCode(), Stderr: firstLine(stderr.buf.String())}
		}
		return "", werr
	}
	return stdout.buf.String(), nil
}

func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

type capped struct {
	buf bytes.Buffer
	max int
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - c.buf.Len(); room > 0 {
		c.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

var ansiCode = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b\n]*(\x07|\x1b\\)?)`)

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		clean := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
				return ' '
			}
			return r
		}, ansiCode.ReplaceAllString(line, ""))), " ")
		if clean == "" {
			continue
		}
		if r := []rune(clean); len(r) > MaxStderrLine {
			clean = string(r[:MaxStderrLine])
		}
		return clean
	}
	return ""
}
