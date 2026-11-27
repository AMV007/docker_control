package httpapi

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTimeZoneName(t *testing.T) {
	if got := timeZoneName(time.UTC); got != "UTC" {
		t.Fatalf("UTC name = %q", got)
	}
	location := time.FixedZone("Test/Zone", 3*60*60)
	if got := timeZoneName(location); got != "Test/Zone" {
		t.Fatalf("fixed zone name = %q", got)
	}
}

func TestTimeZoneFromPath(t *testing.T) {
	for input, want := range map[string]string{
		"Europe/Moscow":                     "Europe/Moscow",
		":Europe/Moscow":                    "Europe/Moscow",
		"/usr/share/zoneinfo/Europe/Berlin": "Europe/Berlin",
		"../usr/share/zoneinfo/Etc/UTC":     "Etc/UTC",
		"":                                  "",
		"Not/AZone":                         "",
	} {
		if got := timeZoneFromPath(input); got != want {
			t.Errorf("timeZoneFromPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTimeZoneFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "timezone")
	if err := os.WriteFile(path, []byte("Europe/Paris\n"), 0o600); err != nil {
		t.Fatalf("write timezone: %v", err)
	}
	if got := timeZoneFromFile(path); got != "Europe/Paris" {
		t.Fatalf("timeZoneFromFile = %q", got)
	}
	if got := timeZoneFromFile(filepath.Join(t.TempDir(), "missing")); got != "" {
		t.Fatalf("missing timeZoneFromFile = %q", got)
	}
}
