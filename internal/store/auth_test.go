package store

import (
	"bytes"
	"testing"
)

func TestAdminPasswordLifecycle(t *testing.T) {
	s, _ := openTemp(t)

	hash, err := s.AdminPasswordHash()
	if err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if hash != nil {
		t.Fatalf("initial hash = %v, want nil", hash)
	}

	created, err := s.CreateAdminPassword([]byte("hash-one"))
	if err != nil || !created {
		t.Fatalf("create = %v, %v", created, err)
	}
	created, err = s.CreateAdminPassword([]byte("hash-two"))
	if err != nil || created {
		t.Fatalf("second create = %v, %v", created, err)
	}
	hash, _ = s.AdminPasswordHash()
	if string(hash) != "hash-one" {
		t.Fatalf("hash = %q", hash)
	}

	epoch, err := s.SessionEpoch()
	if err != nil || epoch != 1 {
		t.Fatalf("epoch = %d, %v", epoch, err)
	}
	if err := s.SetAdminPassword([]byte("hash-three")); err != nil {
		t.Fatalf("set password: %v", err)
	}
	epoch, _ = s.SessionEpoch()
	if epoch != 2 {
		t.Fatalf("epoch = %d, want 2", epoch)
	}
	hash, _ = s.AdminPasswordHash()
	if string(hash) != "hash-three" {
		t.Fatalf("hash = %q", hash)
	}

	epoch, err = s.BumpSessionEpoch()
	if err != nil || epoch != 3 {
		t.Fatalf("bumped epoch = %d, %v", epoch, err)
	}
}

func TestSessionSecretIsStable(t *testing.T) {
	path := t.TempDir() + "/dockup.db"
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	first, err := s.SessionSecret()
	if err != nil {
		t.Fatalf("session secret: %v", err)
	}
	if len(first) != sessionSecretBytes {
		t.Fatalf("secret length = %d", len(first))
	}
	second, err := s.SessionSecret()
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("second secret differs: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	s, err = Open(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer s.Close()
	third, err := s.SessionSecret()
	if err != nil || !bytes.Equal(first, third) {
		t.Fatalf("persisted secret differs: %v", err)
	}
}
