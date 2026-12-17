// Package config parses and validates the plugin settings delivered by Nginx UI.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	maxExcludeEntries = 100
	maxCacheMinutes   = 1440
	maxRetentionDays  = 3660
	minTimeoutSeconds = 5
	maxTimeoutSeconds = 600
)

// Config is the validated plugin configuration.
type Config struct {
	GoaccessPath   string
	CacheMinutes   int
	TimeoutSeconds int
	LogFormat      string
	// RetentionDays is how long daily statistics are kept; 0 keeps them
	// without limit.
	RetentionDays int
	// ExcludeIPs holds values ready for goaccess --exclude-ip (address or
	// "first-last" range).
	ExcludeIPs     []string
	IgnoreCrawlers bool
	AnonymizeIP    bool
	NoQueryString  bool
}

// FieldError names the setting that failed validation.
type FieldError struct {
	Field string
	Msg   string
}

func (e *FieldError) Error() string { return e.Field + ": " + e.Msg }

var logFormats = map[string]bool{"COMBINED": true, "VCOMBINED": true, "COMMON": true}

// Default returns the configuration used before the user saves anything.
func Default() Config {
	return Config{
		CacheMinutes:   10,
		TimeoutSeconds: 60,
		LogFormat:      "COMBINED",
		RetentionDays:  30,
		NoQueryString:  true,
	}
}

// Parse builds a Config from the settings map. Missing keys keep their default.
func Parse(raw map[string]any) (Config, error) {
	c := Default()

	if v, ok := raw["goaccess_path"]; ok {
		s := strings.TrimSpace(asString(v))
		if s != "" && !filepath.IsAbs(s) && !strings.HasPrefix(s, "/") {
			return c, &FieldError{"goaccess_path", "must be an absolute path"}
		}
		c.GoaccessPath = s
	}
	if v, ok := raw["cache_minutes"]; ok {
		n, err := asInt(v)
		if err != nil || n < 0 || n > maxCacheMinutes {
			return c, &FieldError{"cache_minutes", fmt.Sprintf("must be a number between 0 and %d", maxCacheMinutes)}
		}
		c.CacheMinutes = n
	}
	if v, ok := raw["timeout_seconds"]; ok {
		n, err := asInt(v)
		if err != nil || n < minTimeoutSeconds || n > maxTimeoutSeconds {
			return c, &FieldError{"timeout_seconds", fmt.Sprintf("must be a number between %d and %d", minTimeoutSeconds, maxTimeoutSeconds)}
		}
		c.TimeoutSeconds = n
	}
	if v, ok := raw["retention_days"]; ok {
		n, err := asInt(v)
		if s := strings.TrimSpace(asString(v)); s == "" {
			n, err = Default().RetentionDays, nil
		}
		if err != nil || n < 0 || n > maxRetentionDays {
			return c, &FieldError{"retention_days", fmt.Sprintf("must be a number between 0 and %d (0 keeps everything)", maxRetentionDays)}
		}
		c.RetentionDays = n
	}
	if v, ok := raw["log_format"]; ok {
		s := strings.ToUpper(strings.TrimSpace(asString(v)))
		if s == "" {
			s = "COMBINED"
		}
		if !logFormats[s] {
			return c, &FieldError{"log_format", "must be COMBINED, VCOMBINED or COMMON"}
		}
		c.LogFormat = s
	}
	if v, ok := raw["exclude_ips"]; ok {
		items, err := asStringList(v)
		if err != nil {
			return c, &FieldError{"exclude_ips", "must be a list of strings"}
		}
		ips, err := NormalizeExcludes(items)
		if err != nil {
			return c, &FieldError{"exclude_ips", err.Error()}
		}
		c.ExcludeIPs = ips
	}
	if v, ok := raw["ignore_crawlers"]; ok {
		c.IgnoreCrawlers = asBool(v)
	}
	if v, ok := raw["anonymize_ip"]; ok {
		c.AnonymizeIP = asBool(v)
	}
	if v, ok := raw["no_query_string"]; ok {
		c.NoQueryString = asBool(v)
	}
	return c, nil
}

// NormalizeExcludes validates exclusion entries and converts them to the
// syntax goaccess understands. Accepted: an IP address, a "first-last" range,
// or a CIDR network (converted to a range).
func NormalizeExcludes(items []string) ([]string, error) {
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		var norm string
		switch {
		case strings.Contains(item, "/"):
			p, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("invalid CIDR %q", item)
			}
			p = p.Masked()
			first, last := p.Addr().Unmap(), lastAddr(p).Unmap()
			if first == last {
				norm = first.String()
			} else {
				norm = first.String() + "-" + last.String()
			}
		case strings.Contains(item, "-") && !strings.Contains(item, ":-"):
			parts := strings.Split(item, "-")
			if len(parts) != 2 {
				return nil, fmt.Errorf("invalid range %q", item)
			}
			a, errA := netip.ParseAddr(strings.TrimSpace(parts[0]))
			b, errB := netip.ParseAddr(strings.TrimSpace(parts[1]))
			if errA != nil || errB != nil || a.Is4() != b.Is4() || b.Less(a) {
				return nil, fmt.Errorf("invalid range %q", item)
			}
			norm = a.String() + "-" + b.String()
		default:
			a, err := netip.ParseAddr(item)
			if err != nil {
				return nil, fmt.Errorf("invalid IP address %q", item)
			}
			norm = a.Unmap().String()
		}
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	if len(out) > maxExcludeEntries {
		return nil, fmt.Errorf("at most %d entries are allowed", maxExcludeEntries)
	}
	return out, nil
}

func lastAddr(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 1 << (7 - uint(i%8))
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}

// Hash identifies every option that changes the generated report.
func (c Config) Hash() string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%t|%t|%t|", c.GoaccessPath, c.LogFormat, c.IgnoreCrawlers, c.AnonymizeIP, c.NoQueryString)
	h.Write([]byte(strings.Join(c.ExcludeIPs, ",")))
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func asInt(v any) (int, error) {
	switch n := v.(type) {
	case float64:
		if n != float64(int(n)) {
			return 0, fmt.Errorf("not an integer")
		}
		return int(n), nil
	case int:
		return n, nil
	case int64:
		return int(n), nil
	case json.Number:
		i, err := n.Int64()
		return int(i), err
	case string:
		return strconv.Atoi(strings.TrimSpace(n))
	}
	return 0, fmt.Errorf("not a number")
}

func asBool(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case string:
		ok, _ := strconv.ParseBool(strings.TrimSpace(b))
		return ok
	}
	return false
}

func asStringList(v any) ([]string, error) {
	switch l := v.(type) {
	case nil:
		return nil, nil
	case []string:
		return l, nil
	case []any:
		out := make([]string, 0, len(l))
		for _, e := range l {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("not a string")
			}
			out = append(out, s)
		}
		return out, nil
	case string:
		// A list may also arrive as a JSON-encoded array.
		l = strings.TrimSpace(l)
		if l == "" {
			return nil, nil
		}
		var out []string
		if err := json.Unmarshal([]byte(l), &out); err != nil {
			return nil, err
		}
		return out, nil
	}
	return nil, fmt.Errorf("not a list")
}

// Holder keeps the current configuration. Until Set is called it reads the
// settings lazily through load, so requests served before the first
// plugin.configure still see what the user saved.
type Holder struct {
	mu   sync.RWMutex
	cur  *Config
	load func() map[string]any
}

// NewHolder creates a Holder; load may be nil.
func NewHolder(load func() map[string]any) *Holder { return &Holder{load: load} }

// Set stores a new configuration.
func (h *Holder) Set(c Config) {
	h.mu.Lock()
	h.cur = &c
	h.mu.Unlock()
}

// Get returns the current configuration.
func (h *Holder) Get() Config {
	h.mu.RLock()
	if h.cur != nil {
		c := *h.cur
		h.mu.RUnlock()
		return c
	}
	h.mu.RUnlock()
	if h.load != nil {
		if raw := h.load(); raw != nil {
			if c, err := Parse(raw); err == nil {
				h.Set(c)
				return c
			}
		}
	}
	return Default()
}
