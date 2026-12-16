// Package report runs goaccess and caches the summarized statistics.
package report

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/peerless2012/plugin-goaccess/internal/config"
	"github.com/peerless2012/plugin-goaccess/internal/logs"
)

// Error is a failure with an HTTP status and a stable code for the browser.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Status describes the goaccess installation.
type Status struct {
	Found     bool   `json:"found"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
	Supported bool   `json:"supported"`
}

// Request asks for the statistics of one log.
type Request struct {
	Entry   logs.Entry
	Refresh bool
	Config  config.Config
}

// Result points at the cached summary file.
type Result struct {
	Path      string
	Generated time.Time
}

// Runner executes goaccess. Output goes to the file named by -o, so the
// runner discards stdout and stderr: they can contain log content.
type Runner func(ctx context.Context, bin string, args, env []string) error

// VersionFunc returns the first line of `goaccess --version`.
type VersionFunc func(ctx context.Context, bin string) (string, error)

// File name suffixes in the cache directory.
const (
	suffixReport = ".report.json" // summarized statistics served to the browser
	suffixRaw    = ".raw.json"    // goaccess output, removed after summarizing
	suffixTmp    = ".tmp"         // summary being written
)

// Generator builds and caches reports.
type Generator struct {
	dir     string
	baseCtx context.Context

	Run      Runner
	Version  VersionFunc
	LookPath func(string) (string, error)
	Now      func() time.Time

	sem chan struct{}
	sf  singleflight.Group
	mu  sync.Mutex
}

// NewGenerator creates a Generator caching in dir. baseCtx cancels running
// goaccess processes on shutdown.
func NewGenerator(baseCtx context.Context, dir string) (*Generator, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	g := &Generator{
		dir:      dir,
		baseCtx:  baseCtx,
		Run:      execRunner,
		Version:  execVersion,
		LookPath: exec.LookPath,
		Now:      time.Now,
		sem:      make(chan struct{}, 1),
	}
	// Leftovers of a killed process, and reports of older plugin versions.
	g.removeMatching(func(name string) bool {
		return strings.HasSuffix(name, suffixRaw) || strings.HasSuffix(name, suffixTmp) || strings.HasSuffix(name, ".html")
	})
	return g, nil
}

var versionRe = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

// Status locates goaccess and reads its version.
func (g *Generator) Status(ctx context.Context, cfg config.Config) Status {
	bin, err := g.locate(cfg)
	if err != nil {
		return Status{}
	}
	st := Status{Found: true, Path: bin, Supported: true}
	vctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	line, err := g.Version(vctx, bin)
	if err != nil {
		return st
	}
	if m := versionRe.FindStringSubmatch(line); m != nil {
		st.Version = m[0]
		major, _ := strconv.Atoi(m[1])
		minor, _ := strconv.Atoi(m[2])
		// --no-global-config needs goaccess 1.4.
		st.Supported = major > 1 || (major == 1 && minor >= 4)
	}
	return st
}

// fallbackBins are checked when goaccess is not in the plugin's PATH, which
// is often minimal when Nginx UI runs as a service.
var fallbackBins = []string{
	"/usr/bin/goaccess",
	"/usr/local/bin/goaccess",
	"/bin/goaccess",
	"/usr/sbin/goaccess",
	"/usr/local/sbin/goaccess",
	"/snap/bin/goaccess",
	"/opt/goaccess/bin/goaccess",
	"/opt/homebrew/bin/goaccess",
}

func (g *Generator) locate(cfg config.Config) (string, error) {
	if cfg.GoaccessPath != "" {
		st, err := os.Stat(cfg.GoaccessPath)
		if err != nil || st.IsDir() {
			return "", errors.New("goaccess not found at the configured path")
		}
		if filepath.Base(cfg.GoaccessPath) != "goaccess" {
			return "", errors.New("the configured goaccess path must point to a program named \"goaccess\"")
		}
		return cfg.GoaccessPath, nil
	}
	if p, err := g.LookPath("goaccess"); err == nil {
		return p, nil
	}
	for _, p := range fallbackBins {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("goaccess not found")
}

// Generate returns fresh or cached statistics. Concurrent calls for the same
// log share one goaccess run, and only one goaccess runs at a time.
func (g *Generator) Generate(ctx context.Context, req Request) (Result, error) {
	bin, err := g.locate(req.Config)
	if err != nil {
		return Result{}, &Error{409, "goaccess_missing", "goaccess is not installed"}
	}
	key := cacheKey(req)
	final := filepath.Join(g.dir, key+suffixReport)
	ttl := time.Duration(req.Config.CacheMinutes) * time.Minute

	if !req.Refresh && ttl > 0 {
		if res, ok := g.fresh(final, ttl); ok {
			return res, nil
		}
	}

	flightKey := key
	if req.Refresh {
		flightKey += "|refresh"
	}
	ch := g.sf.DoChan(flightKey, func() (any, error) { return g.build(bin, key, final, req) })
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case r := <-ch:
		if r.Err != nil {
			return Result{}, r.Err
		}
		return r.Val.(Result), nil
	}
}

func (g *Generator) fresh(final string, ttl time.Duration) (Result, bool) {
	st, err := os.Stat(final)
	if err != nil || g.Now().Sub(st.ModTime()) >= ttl {
		return Result{}, false
	}
	return Result{Path: final, Generated: st.ModTime()}, true
}

func (g *Generator) build(bin, key, final string, req Request) (any, error) {
	// Wait for the single goaccess slot; the timeout covers the run only.
	select {
	case g.sem <- struct{}{}:
	case <-g.baseCtx.Done():
		return nil, &Error{503, "canceled", "the plugin is shutting down"}
	}
	defer func() { <-g.sem }()

	// A run that finished while this call waited for the slot is still valid
	// for a plain (non-refresh) request.
	ttl := time.Duration(req.Config.CacheMinutes) * time.Minute
	if !req.Refresh && ttl > 0 {
		if res, ok := g.fresh(final, ttl); ok {
			return res, nil
		}
	}

	if st, err := os.Stat(req.Entry.Path); err == nil && st.Size() == 0 {
		return nil, &Error{422, "empty_log", "the log file is empty"}
	}

	timeout := time.Duration(req.Config.TimeoutSeconds) * time.Second
	ctx, cancel := context.WithTimeout(g.baseCtx, timeout)
	defer cancel()

	// goaccess picks the output format from the extension, so raw ends in .json.
	raw := filepath.Join(g.dir, key+suffixRaw)
	_ = os.Remove(raw)
	defer os.Remove(raw)

	err := g.Run(ctx, bin, BuildArgs(req.Config, req.Entry.Path, raw), childEnv())
	if err != nil {
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return nil, &Error{504, "timeout", fmt.Sprintf("goaccess did not finish within %d seconds", req.Config.TimeoutSeconds)}
		case g.baseCtx.Err() != nil:
			return nil, &Error{503, "canceled", "the plugin is shutting down"}
		}
		// goaccess output can quote log lines, so it is never returned.
		return nil, &Error{500, "goaccess_failed", "goaccess failed; check that the log format setting matches the nginx log format"}
	}

	sum, err := SummarizeFile(raw)
	if err != nil {
		return nil, &Error{500, "goaccess_failed", "goaccess produced no usable report"}
	}
	sum.Site = req.Entry.Name
	if err := writeJSONAtomic(final, sum); err != nil {
		return nil, &Error{500, "goaccess_failed", "could not store the report"}
	}
	g.prune(final, ttl)
	now := g.Now()
	_ = os.Chtimes(final, now, now)
	return Result{Path: final, Generated: now}, nil
}

func writeJSONAtomic(path string, v any) error {
	tmp := path + suffixTmp
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(v); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Purge removes every cached report.
func (g *Generator) Purge() {
	g.removeMatching(func(name string) bool { return strings.HasSuffix(name, suffixReport) })
}

// prune drops reports older than a day, or older than the cache time if longer.
func (g *Generator) prune(keep string, ttl time.Duration) {
	limit := 24 * time.Hour
	if ttl > limit {
		limit = ttl
	}
	entries, err := os.ReadDir(g.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		p := filepath.Join(g.dir, e.Name())
		if p == keep || !strings.HasSuffix(e.Name(), suffixReport) {
			continue
		}
		if info, err := e.Info(); err == nil && g.Now().Sub(info.ModTime()) > limit {
			_ = os.Remove(p)
		}
	}
}

func (g *Generator) removeMatching(match func(name string) bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	entries, err := os.ReadDir(g.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && match(e.Name()) {
			_ = os.Remove(filepath.Join(g.dir, e.Name()))
		}
	}
}

func cacheKey(req Request) string {
	sum := sha256.Sum256([]byte(req.Entry.ID + "|" + req.Config.Hash()))
	return hex.EncodeToString(sum[:])[:20]
}

// BuildArgs returns the goaccess arguments. They are passed to the process
// one by one, never through a shell.
func BuildArgs(cfg config.Config, logPath, out string) []string {
	args := []string{
		logPath,
		"--no-global-config",
		"--log-format=" + cfg.LogFormat,
	}
	if cfg.NoQueryString {
		args = append(args, "--no-query-string")
	}
	if cfg.IgnoreCrawlers {
		args = append(args, "--ignore-crawlers")
	}
	if cfg.AnonymizeIP {
		args = append(args, "--anonymize-ip")
	}
	for _, ip := range cfg.ExcludeIPs {
		args = append(args, "--exclude-ip="+ip)
	}
	return append(args, "-o", out)
}

// childEnv is the whitelist of variables goaccess gets. Nothing else is
// inherited, so no plugin secret can reach the child. The C locale keeps the
// JSON labels in English; the browser translates them.
func childEnv() []string {
	path := os.Getenv("PATH")
	if path == "" {
		path = "/usr/local/bin:/usr/bin:/bin"
	}
	return []string{"PATH=" + path, "LANG=C.UTF-8", "LC_ALL=C.UTF-8"}
}

func execRunner(ctx context.Context, bin string, args, env []string) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("goaccess exited with code %d", ee.ExitCode())
		}
		return err
	}
	return nil
}

func execVersion(ctx context.Context, bin string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, "--version")
	cmd.Env = childEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	line, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(line), nil
}
