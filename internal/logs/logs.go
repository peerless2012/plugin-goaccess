// Package logs maps the access logs reported by Nginx UI to stable ids, so
// that HTTP clients never name a file path.
package logs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nginxui/plugin-sdk-go/protocol"
)

// Source lists the log files the host allows the plugin to read.
type Source interface {
	LogsList(ctx context.Context) ([]protocol.HostLogFile, error)
}

// Entry is one access log offered to the user.
type Entry struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Path   string    `json:"path"`
	Size   int64     `json:"size"`
	MTime  time.Time `json:"mtime"`
	Source string    `json:"source"`
}

// Resolver turns host log files into Entries.
type Resolver struct{ src Source }

// NewResolver creates a Resolver.
func NewResolver(src Source) *Resolver { return &Resolver{src: src} }

// ID returns the stable identifier of a log path.
func ID(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:])[:12]
}

// DisplayName derives a site name from a log file name:
// "example.com.access.log" becomes "example.com", "access.log" becomes "default".
func DisplayName(path string) string {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, ".log")
	for _, suffix := range []string{".access", "-access", "_access"} {
		if strings.HasSuffix(base, suffix) {
			return strings.TrimSuffix(base, suffix)
		}
	}
	if base == "access" {
		return "default"
	}
	return base
}

// List returns the access logs, sorted by name.
func (r *Resolver) List(ctx context.Context) ([]Entry, error) {
	files, err := r.src.LogsList(ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]Entry, 0, len(files))
	for _, f := range files {
		if f.Type != protocol.LogTypeAccess || f.Path == "" || seen[f.Path] {
			continue
		}
		seen[f.Path] = true
		e := Entry{ID: ID(f.Path), Name: DisplayName(f.Path), Path: f.Path, Source: f.Source}
		if st, err := os.Stat(f.Path); err == nil {
			e.Size = st.Size()
			e.MTime = st.ModTime()
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// Find looks an id up in the current host list. Unknown ids are never mapped
// to a path.
func (r *Resolver) Find(ctx context.Context, id string) (Entry, bool, error) {
	entries, err := r.List(ctx)
	if err != nil {
		return Entry{}, false, err
	}
	for _, e := range entries {
		if e.ID == id {
			return e, true, nil
		}
	}
	return Entry{}, false, nil
}
