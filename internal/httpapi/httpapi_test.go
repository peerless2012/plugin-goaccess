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
	path  string
	calls int
}

func (f *fakeReporter) Status(context.Context, config.Config) report.Status {
	return report.Status{Found: true, Supported: true}
}

func (f *fakeReporter) Generate(context.Context, report.Request) (report.Result, error) {
	f.calls++
	return report.Result{Path: f.path, Generated: time.Unix(1700000000, 0).UTC()}, nil
}

func setup(t *testing.T) (http.Handler, *fakeReporter, string) {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "example.com.access.log")
	if err := os.WriteFile(logPath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	html := filepath.Join(dir, "r.report.json")
	if err := os.WriteFile(html, []byte(`{"site":"example.com"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rep := &fakeReporter{path: html}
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
	if rec.Body.String() != `{"site":"example.com"}` {
		t.Fatalf("body %q", rec.Body.String())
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
