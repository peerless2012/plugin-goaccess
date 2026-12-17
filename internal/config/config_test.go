package config

import (
	"reflect"
	"testing"
)

func TestParseRetentionDays(t *testing.T) {
	for raw, want := range map[any]int{"7": 7, "0": 0, "365": 365, float64(90): 90, "": 30} {
		c, err := Parse(map[string]any{"retention_days": raw})
		if err != nil || c.RetentionDays != want {
			t.Errorf("%v: got %d, %v; want %d", raw, c.RetentionDays, err, want)
		}
	}
	for _, bad := range []any{"-1", "abc", "99999", 1.5} {
		if _, err := Parse(map[string]any{"retention_days": bad}); err == nil {
			t.Errorf("%v must be rejected", bad)
		}
	}
}

func TestParseDefaultsAndValues(t *testing.T) {
	c, err := Parse(map[string]any{})
	if err != nil || !reflect.DeepEqual(c, Default()) {
		t.Fatalf("empty settings must give defaults, got %+v %v", c, err)
	}
	c, err = Parse(map[string]any{
		"goaccess_path":   "/usr/bin/goaccess",
		"cache_minutes":   float64(0),
		"timeout_seconds": float64(30),
		"log_format":      "common",
		"exclude_ips":     []any{"192.0.2.1", " 192.168.1.0/30 ", "2001:db8::/126", "192.0.2.1"},
		"ignore_crawlers": true,
		"no_query_string": false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.CacheMinutes != 0 || c.TimeoutSeconds != 30 || c.LogFormat != "COMMON" || !c.IgnoreCrawlers || c.NoQueryString {
		t.Fatalf("unexpected %+v", c)
	}
	want := []string{"192.0.2.1", "192.168.1.0-192.168.1.3", "2001:db8::-2001:db8::3"}
	if !reflect.DeepEqual(c.ExcludeIPs, want) {
		t.Fatalf("excludes = %v, want %v", c.ExcludeIPs, want)
	}
}

func TestParseRejectsInvalid(t *testing.T) {
	cases := map[string]map[string]any{
		"exclude_ips":     {"exclude_ips": []any{"192.0.2.4; reboot"}},
		"exclude_ips2":    {"exclude_ips": []any{"$(id)"}},
		"cache_minutes":   {"cache_minutes": float64(-1)},
		"timeout_seconds": {"timeout_seconds": float64(1)},
		"log_format":      {"log_format": "evil"},
		"goaccess_path":   {"goaccess_path": "goaccess"},
	}
	for name, raw := range cases {
		if _, err := Parse(raw); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestHashChangesWithOptions(t *testing.T) {
	a := Default()
	b := Default()
	b.AnonymizeIP = true
	if a.Hash() == b.Hash() {
		t.Fatal("hash must change with options")
	}
}
