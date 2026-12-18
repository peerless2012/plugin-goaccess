// Package report runs goaccess per day, stores the daily statistics and
// merges them for the requested range.
package report

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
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

// MaxDays is the longest range a request may ask for.
const MaxDays = 3660

// Request asks for the statistics of one log.
type Request struct {
	Entry logs.Entry
	// Days is the range ending today: 1 is today only, 7 is the last week.
	// For Sync, 0 means the whole retention period.
	Days    int
	Refresh bool
	Config  config.Config
}

// Result is the merged summary of the requested range.
type Result struct {
	Summary   *Summary
	Generated time.Time
}

// Runner executes goaccess. Output goes to the file named by -o, so the
// runner discards stdout and stderr: they can contain log content.
type Runner func(ctx context.Context, bin string, args, env []string) error

// VersionFunc returns the first line of `goaccess --version`.
type VersionFunc func(ctx context.Context, bin string) (string, error)

// File name suffixes in the history directory.
const (
	suffixDay  = ".day.json"    // statistics of one day, kept for the retention period
	suffixRaw  = ".raw.json"    // goaccess output, removed after summarizing
	suffixTmp  = ".tmp"         // day file being written
	suffixPart = ".part.log"    // the log lines of one day, removed after the run
	suffixOld  = ".report.json" // cache of older plugin versions
)

// Generator builds, stores and merges the daily reports.
type Generator struct {
	dir     string
	baseCtx context.Context

	Run      Runner
	Version  VersionFunc
	LookPath func(string) (string, error)
	Now      func() time.Time

	sem chan struct{}
	sf  singleflight.Group

	mu     sync.Mutex
	synced map[string]syncMark
}

type syncMark struct {
	at   time.Time
	from time.Time
}

// NewGenerator creates a Generator storing in dir. baseCtx cancels running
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
		synced:   map[string]syncMark{},
	}
	g.removeLeftovers()
	return g, nil
}

// removeLeftovers deletes files of a killed process and of older versions.
func (g *Generator) removeLeftovers() {
	tmp := func(name string) bool {
		return strings.HasSuffix(name, suffixRaw) || strings.HasSuffix(name, suffixTmp) || strings.HasSuffix(name, suffixPart)
	}
	entries, err := os.ReadDir(g.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		p := filepath.Join(g.dir, e.Name())
		if !e.IsDir() {
			if tmp(e.Name()) || strings.HasSuffix(e.Name(), suffixOld) || strings.HasSuffix(e.Name(), ".html") {
				_ = os.Remove(p)
			}
			continue
		}
		sub, err := os.ReadDir(p)
		if err != nil {
			continue
		}
		for _, s := range sub {
			if !s.IsDir() && tmp(s.Name()) {
				_ = os.Remove(filepath.Join(p, s.Name()))
			}
		}
	}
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
		name := filepath.Base(cfg.GoaccessPath)
		if runtime.GOOS == "windows" {
			if strings.EqualFold(filepath.Ext(name), ".exe") {
				name = name[:len(name)-len(".exe")]
			}
			name = strings.ToLower(name)
		}
		if name != "goaccess" {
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

// Generate brings the stored days of the log up to date and returns the
// merged statistics of the requested range. Concurrent calls share one run,
// and only one goaccess runs at a time.
func (g *Generator) Generate(ctx context.Context, req Request) (Result, error) {
	if req.Days < 1 {
		req.Days = 1
	}
	if req.Days > MaxDays {
		req.Days = MaxDays
	}
	if err := g.Sync(ctx, req); err != nil {
		return Result{}, err
	}
	return g.load(req)
}

// Sync updates the stored days of the log without returning them.
func (g *Generator) Sync(ctx context.Context, req Request) error {
	bin, err := g.locate(req.Config)
	if err != nil {
		return &Error{409, "goaccess_missing", "goaccess is not installed"}
	}
	from := g.rangeStart(req)
	key := syncKey(req)
	if !req.Refresh && g.syncFresh(key, from, req.Config) {
		return nil
	}

	flightKey := key + "|" + from.Format(dayLayout)
	if req.Refresh {
		flightKey += "|refresh"
	}
	ch := g.sf.DoChan(flightKey, func() (any, error) { return nil, g.build(bin, key, from, req) })
	select {
	case <-ctx.Done():
		return ctx.Err()
	case r := <-ch:
		return r.Err
	}
}

func syncKey(req Request) string { return req.Entry.ID + "|" + req.Config.Hash() }

// rangeStart is the first day that must be up to date, limited by retention.
func (g *Generator) rangeStart(req Request) time.Time {
	today := dayStart(g.Now())
	var from time.Time
	if req.Days > 0 {
		from = today.AddDate(0, 0, -(req.Days - 1))
	}
	if r := req.Config.RetentionDays; r > 0 {
		if limit := today.AddDate(0, 0, -(r - 1)); from.Before(limit) {
			from = limit
		}
	}
	return from
}

func (g *Generator) syncFresh(key string, from time.Time, cfg config.Config) bool {
	ttl := time.Duration(cfg.CacheMinutes) * time.Minute
	if ttl <= 0 {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	m, ok := g.synced[key]
	return ok && g.Now().Sub(m.at) < ttl && !m.from.After(from)
}

func (g *Generator) build(bin, key string, from time.Time, req Request) error {
	// Wait for the single goaccess slot; the timeout covers each run only.
	select {
	case g.sem <- struct{}{}:
	case <-g.baseCtx.Done():
		return &Error{503, "canceled", "the plugin is shutting down"}
	}
	defer func() { <-g.sem }()

	// A run that finished while this call waited for the slot is still valid
	// for a plain (non-refresh) request.
	if !req.Refresh && g.syncFresh(key, from, req.Config) {
		return nil
	}

	logDir := g.logDir(req.Entry.ID)
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return &Error{500, "goaccess_failed", "could not store the report"}
	}
	if st, err := os.Stat(req.Entry.Path); err == nil && st.Size() == 0 && len(g.listDays(logDir)) == 0 {
		return &Error{422, "empty_log", "the log file is empty"}
	}

	if err := g.syncDays(bin, logDir, from, req); err != nil {
		return err
	}
	g.prune(logDir, req.Config.RetentionDays)

	g.mu.Lock()
	g.synced[key] = syncMark{at: g.Now(), from: from}
	g.mu.Unlock()
	return nil
}

// syncDays splits the log by day and runs goaccess for every day that is
// missing, still open or computed with other options.
func (g *Generator) syncDays(bin, logDir string, from time.Time, req Request) error {
	hash := req.Config.Hash()
	memo := map[string]bool{}
	want := func(day string) bool {
		if w, ok := memo[day]; ok {
			return w
		}
		w := g.needsRun(logDir, day, from, hash, req.Refresh)
		memo[day] = w
		return w
	}
	days, err := splitByDay(g.baseCtx, req.Entry.Path, logDir, want)
	if err != nil {
		if g.baseCtx.Err() != nil {
			return &Error{503, "canceled", "the plugin is shutting down"}
		}
		return &Error{500, "goaccess_failed", "could not read the log"}
	}
	defer func() {
		for _, d := range days {
			_ = os.Remove(filepath.Join(logDir, d+suffixPart))
		}
	}()
	for _, d := range days {
		if err := g.runDay(bin, logDir, d, hash, req); err != nil {
			return err
		}
	}
	return nil
}

// dayFinalMargin is added to the end of a day before its statistics count as
// complete, which covers a log written in another time zone than the plugin.
const dayFinalMargin = 12 * time.Hour

func (g *Generator) needsRun(logDir, day string, from time.Time, hash string, refresh bool) bool {
	t, err := time.ParseInLocation(dayLayout, day, time.Local)
	if err != nil || t.Before(from) {
		return false
	}
	if refresh {
		return true
	}
	df, err := readDay(filepath.Join(logDir, day+suffixDay))
	if err != nil || df.Hash != hash {
		return true
	}
	return df.Generated.Before(t.AddDate(0, 0, 1).Add(dayFinalMargin))
}

func (g *Generator) runDay(bin, logDir, day, hash string, req Request) error {
	timeout := time.Duration(req.Config.TimeoutSeconds) * time.Second
	ctx, cancel := context.WithTimeout(g.baseCtx, timeout)
	defer cancel()

	// goaccess picks the output format from the extension, so raw ends in .json.
	raw := filepath.Join(logDir, day+suffixRaw)
	_ = os.Remove(raw)
	defer os.Remove(raw)

	part := filepath.Join(logDir, day+suffixPart)
	err := g.Run(ctx, bin, BuildArgs(req.Config, part, raw), childEnv())
	if err != nil {
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return &Error{504, "timeout", fmt.Sprintf("goaccess did not finish within %d seconds", req.Config.TimeoutSeconds)}
		case g.baseCtx.Err() != nil:
			return &Error{503, "canceled", "the plugin is shutting down"}
		}
		// goaccess output can quote log lines, so it is never returned.
		return &Error{500, "goaccess_failed", "goaccess failed; check that the log format setting matches the nginx log format"}
	}

	sum, err := SummarizeFile(raw)
	if err != nil {
		return &Error{500, "goaccess_failed", "goaccess produced no usable report"}
	}
	final := filepath.Join(logDir, day+suffixDay)
	now := g.Now()
	df := &dayFile{Hash: hash, Generated: now, Summary: sum}
	// A log rotated during the day holds only part of it: keep the fuller
	// statistics that were stored before.
	if old, err := readDay(final); err == nil && old.Hash == hash && old.Summary != nil &&
		old.Summary.General.TotalRequests > sum.General.TotalRequests {
		df = &dayFile{Hash: hash, Generated: now, Summary: old.Summary}
	}
	if err := writeJSONAtomic(final, df); err != nil {
		return &Error{500, "goaccess_failed", "could not store the report"}
	}
	return nil
}

// load reads and merges the stored days of the range.
func (g *Generator) load(req Request) (Result, error) {
	logDir := g.logDir(req.Entry.ID)
	today := dayStart(g.Now())
	from := today.AddDate(0, 0, -(req.Days - 1))

	var parts []*Summary
	var latest time.Time
	for _, day := range g.listDays(logDir) {
		t, err := time.ParseInLocation(dayLayout, day, time.Local)
		if err != nil || t.Before(from) {
			continue
		}
		df, err := readDay(filepath.Join(logDir, day+suffixDay))
		if err != nil || df.Summary == nil {
			continue
		}
		parts = append(parts, df.Summary)
		if df.Generated.After(latest) {
			latest = df.Generated
		}
	}
	if latest.IsZero() {
		latest = g.Now()
	}
	sum := mergeSummaries(parts)
	sum.Site = req.Entry.Name
	return Result{Summary: sum, Generated: latest}, nil
}

func (g *Generator) logDir(id string) string {
	// Ids are hex digests of the path; the base name guards against others.
	return filepath.Join(g.dir, filepath.Base(id))
}

// prune drops stored days older than the retention period (0 keeps all).
func (g *Generator) prune(logDir string, retentionDays int) {
	if retentionDays <= 0 {
		return
	}
	limit := dayStart(g.Now()).AddDate(0, 0, -(retentionDays - 1))
	for _, day := range g.listDays(logDir) {
		if t, err := time.ParseInLocation(dayLayout, day, time.Local); err == nil && t.Before(limit) {
			_ = os.Remove(filepath.Join(logDir, day+suffixDay))
		}
	}
}

// Prune applies the retention period to every stored log.
func (g *Generator) Prune(retentionDays int) {
	entries, err := os.ReadDir(g.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			g.prune(filepath.Join(g.dir, e.Name()), retentionDays)
		}
	}
}

// Usage describes the stored days of one log.
type Usage struct {
	ID    string `json:"id"`
	Days  int    `json:"days"`
	Bytes int64  `json:"bytes"`
	First string `json:"first,omitempty"`
	Last  string `json:"last,omitempty"`
}

// Usage lists what is stored for each log.
func (g *Generator) Usage() []Usage {
	out := []Usage{}
	entries, err := os.ReadDir(g.dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(g.dir, e.Name())
		days := g.listDays(dir)
		if len(days) == 0 {
			continue
		}
		u := Usage{ID: e.Name(), Days: len(days), First: days[0], Last: days[len(days)-1]}
		for _, d := range days {
			if st, err := os.Stat(filepath.Join(dir, d+suffixDay)); err == nil {
				u.Bytes += st.Size()
			}
		}
		out = append(out, u)
	}
	return out
}

// Clear removes the stored statistics of one log, or of every log when id is
// empty. It returns the number of days removed. The nginx logs are untouched.
func (g *Generator) Clear(ctx context.Context, id string) (int, error) {
	select {
	case g.sem <- struct{}{}:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	defer func() { <-g.sem }()

	var dirs []string
	if id != "" {
		dirs = []string{g.logDir(id)}
	} else {
		entries, err := os.ReadDir(g.dir)
		if err != nil {
			return 0, err
		}
		for _, e := range entries {
			if e.IsDir() {
				dirs = append(dirs, filepath.Join(g.dir, e.Name()))
			}
		}
	}
	n := 0
	for _, dir := range dirs {
		for _, day := range g.listDays(dir) {
			if err := os.Remove(filepath.Join(dir, day+suffixDay)); err == nil {
				n++
			}
		}
		_ = os.Remove(dir) // only succeeds when empty
	}
	g.mu.Lock()
	if id == "" {
		g.synced = map[string]syncMark{}
	} else {
		for k := range g.synced {
			if strings.HasPrefix(k, id+"|") {
				delete(g.synced, k)
			}
		}
	}
	g.mu.Unlock()
	return n, nil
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
