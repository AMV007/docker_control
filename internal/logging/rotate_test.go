package logging

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatingWriterKeepsConfiguredBackups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dockup.log")
	writer, err := NewRotatingWriter(path, 10, 2)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}
	t.Cleanup(func() { _ = writer.Close() })

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat log: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("log mode = %o, want 600", mode)
	}

	if _, err := writer.Write([]byte("first-1234")); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := writer.Write([]byte("second-123")); err != nil {
		t.Fatalf("second write: %v", err)
	}
	if _, err := writer.Write([]byte("third-12")); err != nil {
		t.Fatalf("third write: %v", err)
	}

	current := readFile(t, path)
	if current != "third-12" {
		t.Fatalf("current log = %q", current)
	}
	if backup := readFile(t, path+".1"); backup != "second-123" {
		t.Fatalf("backup 1 = %q", backup)
	}
	if backup := readFile(t, path+".2"); backup != "first-1234" {
		t.Fatalf("backup 2 = %q", backup)
	}
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Fatalf("unexpected third backup: %v", err)
	}
}

func TestRotatingWriterRejectsInvalidConfig(t *testing.T) {
	if _, err := NewRotatingWriter("", 10, 1); err == nil {
		t.Fatal("expected empty path error")
	}
	if _, err := NewRotatingWriter(filepath.Join(t.TempDir(), "log"), 0, 1); err == nil {
		t.Fatal("expected max size error")
	}
	if _, err := NewRotatingWriter(filepath.Join(t.TempDir(), "log"), 10, 0); err == nil {
		t.Fatal("expected backups error")
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(path), err)
	}
	return strings.TrimSpace(string(raw))
}

func TestRotatingWriterRecoversAfterReopenFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dockup.log")
	writer, err := NewRotatingWriter(path, 5, 2)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}
	t.Cleanup(func() { _ = writer.Close() })

	if _, err := writer.Write([]byte("123456")); err != nil {
		t.Fatalf("first write: %v", err)
	}
	writer.open = func(string) (*os.File, error) {
		return nil, errors.New("reopen failed")
	}
	if _, err := writer.Write([]byte("x")); err == nil {
		t.Fatal("expected rotation reopen failure")
	}
	writer.open = openAppend
	if _, err := writer.Write([]byte("ok")); err != nil {
		t.Fatalf("write after reopen failure: %v", err)
	}
	if current := readFile(t, path); current != "ok" {
		t.Fatalf("current log = %q", current)
	}
	if backup := readFile(t, path+".1"); backup != "123456" {
		t.Fatalf("backup = %q", backup)
	}
}
