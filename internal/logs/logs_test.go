package logs

import "testing"

func TestDisplayName(t *testing.T) {
	cases := map[string]string{
		"/var/log/nginx/example.com.access.log":     "example.com",
		"/var/log/nginx/www.example.com.access.log": "www.example.com",
		"/var/log/nginx/access.log":                 "default",
		"/var/log/nginx/site-access.log":            "site",
		"/var/log/nginx/other.log":                  "other",
	}
	for path, want := range cases {
		if got := DisplayName(path); got != want {
			t.Errorf("DisplayName(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestIDIsStableAndShort(t *testing.T) {
	a := ID("/var/log/nginx/access.log")
	if a != ID("/var/log/nginx/access.log") || len(a) != 12 {
		t.Fatalf("unstable or wrong length id %q", a)
	}
	if a == ID("/var/log/nginx/other.log") {
		t.Fatal("ids must differ per path")
	}
}
