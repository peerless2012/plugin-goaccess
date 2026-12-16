package report

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/peerless2012/plugin-goaccess/internal/config"
	"github.com/peerless2012/plugin-goaccess/internal/logs"
)

// sampleJSON is a trimmed goaccess JSON report.
const sampleJSON = `{
 "general": {"start_date":"16/Dec/2026","end_date":"16/Dec/2026","date_time":"2026-12-16 13:30:40 +0800",
   "total_requests":396,"valid_requests":396,"failed_requests":0,"generation_time":1,"unique_visitors":231,
   "unique_files":108,"excluded_hits":0,"unique_referrers":7,"unique_not_found":0,"unique_static_files":13,
   "log_size":70133,"bandwidth":68259,"log_path":["/var/log/nginx/a.log"]},
 "visitors": {"metadata":{"data":{"unique":2}},"data":[
   {"hits":{"count":300,"percent":75.0},"visitors":{"count":200,"percent":80.0},"bytes":{"count":1000,"percent":60.0},"data":"20261216"},
   {"hits":{"count":96,"percent":25.0},"visitors":{"count":31,"percent":20.0},"bytes":{"count":500,"percent":40.0},"data":"20261215"}]},
 "requests": {"metadata":{"data":{"unique":108}},"data":[
   {"hits":{"count":102,"percent":25.76},"visitors":{"count":96,"percent":41.58},"bytes":{"count":17700,"percent":26.6},"method":"GET","protocol":"HTTP/1.1","data":"/"}]},
 "hosts": {"metadata":{"data":{"unique":1}},"data":[
   {"hits":{"count":5,"percent":1},"visitors":{"count":1,"percent":1},"bytes":{"count":1,"percent":1},"data":"192.0.2.4","items":["country"]}]},
 "status_codes": {"metadata":{"data":{"unique":1}},"data":[
   {"hits":{"count":396,"percent":100},"visitors":{"count":231,"percent":100},"bytes":{"count":1,"percent":100},"data":"2xx Success",
    "items":[{"hits":{"count":396,"percent":100},"visitors":{"count":231,"percent":100},"bytes":{"count":1,"percent":100},"data":"200 - OK"}]}]}
}`

func newTestGen(t *testing.T, run Runner) *Generator {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	g, err := NewGenerator(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g.LookPath = func(string) (string, error) { return "/fake/goaccess", nil }
	g.Run = run
	return g
}

func outputOf(args []string) string { return args[len(args)-1] }

func testReq(t *testing.T) Request {
	t.Helper()
	p := filepath.Join(t.TempDir(), "a.access.log")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return Request{
		Entry:  logs.Entry{ID: "abc", Name: "a", Path: p, Size: 1},
		Config: config.Default(),
	}
}

func writeOut(args []string) error {
	return os.WriteFile(outputOf(args), []byte(sampleJSON), 0o600)
}

func TestSummarize(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.raw.json")
	if err := os.WriteFile(p, []byte(sampleJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := SummarizeFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if s.General.TotalRequests != 396 || s.General.UniqueVisitors != 231 || s.General.Bandwidth != 68259 {
		t.Fatalf("general %+v", s.General)
	}
	v := s.Panels["visitors"]
	if v == nil || len(v.Items) != 2 || v.Items[0].Data != "20261215" {
		t.Fatalf("visitors must be sorted by date: %+v", v)
	}
	r := s.Panels["requests"]
	if r.Total != 108 || r.Items[0].Method != "GET" || r.Items[0].Hits != 102 {
		t.Fatalf("requests %+v", r)
	}
	if h := s.Panels["hosts"]; len(h.Items) != 1 || len(h.Items[0].Children) != 0 {
		t.Fatalf("host string items must be skipped: %+v", h)
	}
	sc := s.Panels["status_codes"]
	if len(sc.Items[0].Children) != 1 || sc.Items[0].Children[0].Data != "200 - OK" {
		t.Fatalf("status children %+v", sc)
	}
}

// goaccess 1.9 writes percentages as strings and has a richer metadata block.
const sampleJSONStrings = `{
 "general": {"start_date":"16/Dec/2026","end_date":"16/Dec/2026","total_requests":396},
 "requests": {
   "metadata": {"hits": {"count": 396, "max": 102, "min": 1}, "data": {"unique": 108}},
   "data": [{"hits":{"count":102,"percent":"25.76"},"visitors":{"count":96,"percent":"41.58"},
     "bytes":{"count":17700,"percent":"26.60"},"method":"GET","protocol":"HTTP/1.1","data":"/"}]},
 "visit_time": {"metadata": {"data": {"unique": 1}},
   "data": [{"hits":{"count":5,"percent":"100.00"},"visitors":{"count":1,"percent":"100.00"},"bytes":{"count":1,"percent":"100.00"},"data":13}]}
}`

func TestSummarizeStringPercents(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.raw.json")
	if err := os.WriteFile(p, []byte(sampleJSONStrings), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := SummarizeFile(p)
	if err != nil {
		t.Fatal(err)
	}
	r := s.Panels["requests"]
	if r == nil || r.Total != 108 || len(r.Items) != 1 || r.Items[0].HitsPercent != 25.76 || r.Items[0].Hits != 102 {
		t.Fatalf("requests %+v", r)
	}
	vt := s.Panels["visit_time"]
	if vt == nil || len(vt.Items) != 1 || vt.Items[0].Data != "13" {
		t.Fatalf("numeric data must become a string: %+v", vt)
	}
}

func TestSummarizeRejectsGarbage(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.raw.json")
	_ = os.WriteFile(p, []byte("<html>"), 0o600)
	if _, err := SummarizeFile(p); err == nil {
		t.Fatal("expected an error")
	}
}

func TestGenerateWritesSummaryAndRemovesRaw(t *testing.T) {
	g := newTestGen(t, func(_ context.Context, _ string, args, _ []string) error {
		if !strings.HasSuffix(outputOf(args), ".json") {
			t.Errorf("output must end in .json so goaccess writes JSON: %v", args)
		}
		return writeOut(args)
	})
	res, err := g.Generate(context.Background(), testReq(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(res.Path)
	if err != nil || !strings.Contains(string(b), `"site":"a"`) || strings.Contains(string(b), "log_path") {
		t.Fatalf("unexpected summary %s %v", b, err)
	}
	entries, _ := os.ReadDir(g.dir)
	if len(entries) != 1 {
		t.Fatalf("only the summary must remain: %v", entries)
	}
}

func TestConcurrentRequestsRunOnce(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	g := newTestGen(t, func(ctx context.Context, _ string, args, _ []string) error {
		calls.Add(1)
		<-release
		return writeOut(args)
	})
	req := testReq(t)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := g.Generate(context.Background(), req); err != nil {
				t.Error(err)
			}
		}()
	}
	time.Sleep(100 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("goaccess ran %d times, want 1", n)
	}
}

func TestCacheHitAndRefresh(t *testing.T) {
	var calls atomic.Int32
	g := newTestGen(t, func(_ context.Context, _ string, args, _ []string) error {
		calls.Add(1)
		return writeOut(args)
	})
	req := testReq(t)
	for i := 0; i < 3; i++ {
		if _, err := g.Generate(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("cache miss: %d runs", calls.Load())
	}
	req.Refresh = true
	if _, err := g.Generate(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("refresh did not rerun: %d runs", calls.Load())
	}
}

func TestCacheExpires(t *testing.T) {
	var calls atomic.Int32
	g := newTestGen(t, func(_ context.Context, _ string, args, _ []string) error {
		calls.Add(1)
		return writeOut(args)
	})
	req := testReq(t)
	if _, err := g.Generate(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	g.Now = func() time.Time { return time.Now().Add(time.Hour) }
	if _, err := g.Generate(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expired cache was served: %d runs", calls.Load())
	}
}

func TestCacheKeyChangesWithConfig(t *testing.T) {
	req := testReq(t)
	other := req
	other.Config.AnonymizeIP = true
	if cacheKey(other) == cacheKey(req) {
		t.Fatal("config must change the key")
	}
}

func TestTimeoutReturns504AndKillsRun(t *testing.T) {
	killed := make(chan struct{})
	g := newTestGen(t, func(ctx context.Context, _ string, _, _ []string) error {
		<-ctx.Done()
		close(killed)
		return ctx.Err()
	})
	req := testReq(t)
	req.Config.TimeoutSeconds = 1
	_, err := g.Generate(context.Background(), req)
	var re *Error
	if !errors.As(err, &re) || re.Status != 504 {
		t.Fatalf("want 504, got %v", err)
	}
	select {
	case <-killed:
	case <-time.After(time.Second):
		t.Fatal("run was not cancelled")
	}
	if entries, _ := os.ReadDir(g.dir); len(entries) != 0 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestGoaccessFailureHidesOutput(t *testing.T) {
	g := newTestGen(t, func(context.Context, string, []string, []string) error {
		return errors.New("Token '10.0.0.1 secret-url' doesn't match")
	})
	_, err := g.Generate(context.Background(), testReq(t))
	var re *Error
	if !errors.As(err, &re) || re.Status != 500 {
		t.Fatalf("want 500, got %v", err)
	}
	if strings.Contains(re.Message, "10.0.0.1") || strings.Contains(re.Message, "secret-url") {
		t.Fatalf("message leaks log content: %q", re.Message)
	}
}

func TestMissingGoaccess(t *testing.T) {
	if hasFallback() {
		t.Skip("goaccess is installed in a fallback location")
	}
	g := newTestGen(t, nil)
	g.LookPath = func(string) (string, error) { return "", errors.New("nope") }
	if st := g.Status(context.Background(), config.Default()); st.Found {
		t.Fatal("status must report missing goaccess")
	}
	_, err := g.Generate(context.Background(), testReq(t))
	var re *Error
	if !errors.As(err, &re) || re.Status != 409 || re.Code != "goaccess_missing" {
		t.Fatalf("want 409 goaccess_missing, got %v", err)
	}
}

func TestLocateChecksConfiguredBasename(t *testing.T) {
	g := newTestGen(t, nil)
	dir := t.TempDir()

	good := filepath.Join(dir, "goaccess")
	if err := os.WriteFile(good, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.GoaccessPath = good
	if bin, err := g.locate(cfg); err != nil || bin != good {
		t.Fatalf("a path named goaccess must be accepted: %q %v", bin, err)
	}

	bad := filepath.Join(dir, "notgoaccess")
	if err := os.WriteFile(bad, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.GoaccessPath = bad
	if _, err := g.locate(cfg); err == nil {
		t.Fatal("a path not named goaccess must be rejected")
	}
}

func hasFallback() bool {
	for _, p := range fallbackBins {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func TestStatusParsesVersion(t *testing.T) {
	g := newTestGen(t, nil)
	g.Version = func(context.Context, string) (string, error) { return "GoAccess - 1.9.3.", nil }
	st := g.Status(context.Background(), config.Default())
	if !st.Found || st.Version != "1.9.3" || !st.Supported {
		t.Fatalf("unexpected status %+v", st)
	}
	g.Version = func(context.Context, string) (string, error) { return "GoAccess - 1.3.", nil }
	if g.Status(context.Background(), config.Default()).Supported {
		t.Fatal("1.3 must be reported as unsupported")
	}
}

func TestBuildArgs(t *testing.T) {
	cfg := config.Default()
	cfg.IgnoreCrawlers = true
	cfg.AnonymizeIP = true
	cfg.ExcludeIPs = []string{"192.0.2.4", "10.0.0.0-10.0.0.255"}
	args := BuildArgs(cfg, "/var/log/nginx/a.access.log", "/tmp/out.raw.json")
	if args[0] != "/var/log/nginx/a.access.log" {
		t.Fatalf("log path must come first: %v", args)
	}
	want := map[string]bool{
		"--no-global-config":               false,
		"--log-format=COMBINED":            false,
		"--no-query-string":                false,
		"--ignore-crawlers":                false,
		"--anonymize-ip":                   false,
		"--exclude-ip=192.0.2.4":           false,
		"--exclude-ip=10.0.0.0-10.0.0.255": false,
	}
	for _, a := range args {
		if _, ok := want[a]; ok {
			want[a] = true
		}
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("missing argument %q in %v", k, args)
		}
	}
	if args[len(args)-2] != "-o" || args[len(args)-1] != "/tmp/out.raw.json" {
		t.Fatalf("output must be last: %v", args)
	}
}

func TestChildEnvIsWhitelisted(t *testing.T) {
	t.Setenv("NGINX_UI_PLUGIN_HTTP_SECRET", "s3cret")
	for _, e := range childEnv() {
		if strings.Contains(e, "s3cret") || strings.Contains(e, "NGINX_UI") {
			t.Fatalf("child env leaks %q", e)
		}
	}
}
