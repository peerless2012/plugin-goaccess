package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nginxui/plugin-sdk-go/protocol"

	"github.com/peerless2012/plugin-goaccess/internal/config"
	"github.com/peerless2012/plugin-goaccess/internal/logs"
	"github.com/peerless2012/plugin-goaccess/internal/report"
)

type fakeSource struct{ files []protocol.HostLogFile }

func (f fakeSource) LogsList(context.Context) ([]protocol.HostLogFile, error) { return f.files, nil }

type fakeReporter struct {
	calls   int
	days    int
	cleared string
}

func (f *fakeReporter) Usage() []report.Usage { return nil }

func (f *fakeReporter) Clear(_ context.Context, id string) (int, error) {
	f.cleared = id
	return 1, nil
}

func (f *fakeReporter) Status(context.Context, config.Config) report.Status {
	return report.Status{Found: true, Supported: true}
}

func (f *fakeReporter) Generate(_ context.Context, req report.Request) (report.Result, error) {
	f.calls++
	f.days = req.Days
	return report.Result{
		Summary:   &report.Summary{Site: "example.com"},
		Generated: time.Unix(1700000000, 0).UTC(),
	}, nil
}

func setup(t *testing.T) (http.Handler, *fakeReporter, string) {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "example.com.access.log")
	if err := os.WriteFile(logPath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep := &fakeReporter{}
	s := &Server{
		Logs: logs.NewResolver(fakeSource{files: []protocol.HostLogFile{
			{Path: logPath, Type: "access", Source: "config"},
			{Path: filepath.Join(dir, "example.com.error.log"), Type: "error", Source: "config"},
		}}),
		Report: rep,
		Config: config.Default,
	}
	return s.Handler(), rep, logPath
}

func get(h http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestLogsListsOnlyAccessLogs(t *testing.T) {
	h, _, logPath := setup(t)
	rec := get(h, "/logs")
	var body struct{ Logs []logs.Entry }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Logs) != 1 || body.Logs[0].Name != "example.com" || body.Logs[0].ID != logs.ID(logPath) {
		t.Fatalf("unexpected logs: %+v", body.Logs)
	}
}

func TestReportRejectsUnknownAndPathLikeIDs(t *testing.T) {
	h, rep, logPath := setup(t)
	for _, id := range []string{"", "nope", "../../etc/passwd", "/etc/passwd", logPath, "..%2f..%2fetc%2fpasswd"} {
		rec := get(h, "/report?log="+url.QueryEscape(id))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("id %q: status %d, want 400", id, rec.Code)
		}
	}
	if rep.calls != 0 {
		t.Fatalf("goaccess must not run for invalid ids, ran %d times", rep.calls)
	}
}

func TestReportServesJSON(t *testing.T) {
	h, _, logPath := setup(t)
	rec := get(h, "/report?log="+logs.ID(logPath))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content type %q", ct)
	}
	if rec.Header().Get("X-Report-Generated-At") != "2023-11-14T22:13:20Z" {
		t.Fatalf("generated header %q", rec.Header().Get("X-Report-Generated-At"))
	}
	var sum report.Summary
	if err := json.Unmarshal(rec.Body.Bytes(), &sum); err != nil || sum.Site != "example.com" {
		t.Fatalf("body %q", rec.Body.String())
	}
}

func TestReportDays(t *testing.T) {
	h, rep, logPath := setup(t)
	if rec := get(h, "/report?log="+logs.ID(logPath)+"&days=30"); rec.Code != http.StatusOK || rep.days != 30 {
		t.Fatalf("status %d, days %d", rec.Code, rep.days)
	}
	if rec := get(h, "/report?log="+logs.ID(logPath)); rec.Code != http.StatusOK || rep.days != 7 {
		t.Fatalf("default days %d", rep.days)
	}
	for _, d := range []string{"0", "-1", "x", "99999"} {
		if rec := get(h, "/report?log="+logs.ID(logPath)+"&days="+d); rec.Code != http.StatusBadRequest {
			t.Errorf("days %q: status %d, want 400", d, rec.Code)
		}
	}
}

func TestClear(t *testing.T) {
	h, rep, _ := setup(t)
	post := func(target string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, target, nil))
		return rec.Code
	}
	for _, bad := range []string{"/data/clear", "/data/clear?scope=log", "/data/clear?scope=log&log=../x", "/data/clear?scope=x"} {
		if c := post(bad); c != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", bad, c)
		}
	}
	if rep.cleared != "" {
		t.Fatal("nothing must be cleared for bad requests")
	}
	if c := post("/data/clear?scope=log&log=0123456789ab"); c != http.StatusOK || rep.cleared != "0123456789ab" {
		t.Fatalf("status %d, cleared %q", c, rep.cleared)
	}
	if rec := get(h, "/data/clear?scope=all"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET must not clear: %d", rec.Code)
	}
}

func TestStatus(t *testing.T) {
	h, _, _ := setup(t)
	rec := get(h, "/status")
	var body struct {
		Goaccess report.Status `json:"goaccess"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || !body.Goaccess.Found {
		t.Fatalf("bad status response: %s", rec.Body.String())
	}
}
