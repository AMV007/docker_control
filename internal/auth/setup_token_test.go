package auth

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureSetupTokenCreatesAndClears(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.token")
	token, err := EnsureSetupToken(path, false)
	if err != nil {
		t.Fatalf("ensure setup token: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat setup token: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read setup token: %v", err)
	}
	value := string(raw[:len(raw)-1])
	if !token.Verify(value) {
		t.Fatal("generated token did not verify")
	}
	if token.Verify("wrong") {
		t.Fatal("wrong token verified")
	}
	if err := token.Clear(); err != nil {
		t.Fatalf("clear setup token: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("token still exists: %v", err)
	}
	if token.Verify(value) {
		t.Fatal("cleared token still verifies")
	}
}

func TestEnsureSetupTokenRemovesStaleTokenWhenPasswordExists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.token")
	if err := os.WriteFile(path, []byte("stale\n"), 0o600); err != nil {
		t.Fatalf("write stale token: %v", err)
	}
	token, err := EnsureSetupToken(path, true)
	if err != nil {
		t.Fatalf("ensure setup token: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stale token still exists: %v", err)
	}
	if token.Verify("stale") {
		t.Fatal("stale token verifies")
	}
}
