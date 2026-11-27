package store

import (
	"crypto/rand"
	"fmt"
	"strconv"

	bolt "go.etcd.io/bbolt"
)

const sessionSecretBytes = 32

// AdminPasswordHash returns the stored bcrypt hash, or nil when no password
// has been set.
func (s *Store) AdminPasswordHash() ([]byte, error) {
	var hash []byte
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketMeta).Get([]byte(MetaPasswordHash))
		hash = append([]byte(nil), raw...)
		return nil
	})
	return hash, err
}

// CreateAdminPassword stores the first admin password and initializes the
// session epoch. It returns false when a password already exists.
func (s *Store) CreateAdminPassword(hash []byte) (bool, error) {
	created := false
	err := s.db.Update(func(tx *bolt.Tx) error {
		meta := tx.Bucket(bucketMeta)
		if meta.Get([]byte(MetaPasswordHash)) != nil {
			return nil
		}
		if err := meta.Put([]byte(MetaPasswordHash), hash); err != nil {
			return fmt.Errorf("store password hash: %w", err)
		}
		if err := meta.Put([]byte(MetaSessionEpoch), []byte("1")); err != nil {
			return fmt.Errorf("store session epoch: %w", err)
		}
		created = true
		return nil
	})
	return created, err
}

// SetAdminPassword replaces the password hash and invalidates every existing
// session by advancing the epoch.
func (s *Store) SetAdminPassword(hash []byte) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		meta := tx.Bucket(bucketMeta)
		if err := meta.Put([]byte(MetaPasswordHash), hash); err != nil {
			return fmt.Errorf("store password hash: %w", err)
		}
		epoch, err := readEpoch(meta)
		if err != nil {
			return err
		}
		return writeEpoch(meta, epoch+1)
	})
}

// SessionEpoch returns the current session epoch.
func (s *Store) SessionEpoch() (int64, error) {
	var epoch int64
	err := s.db.View(func(tx *bolt.Tx) error {
		var err error
		epoch, err = readEpoch(tx.Bucket(bucketMeta))
		return err
	})
	return epoch, err
}

// BumpSessionEpoch invalidates all sessions and returns the new epoch.
func (s *Store) BumpSessionEpoch() (int64, error) {
	var epoch int64
	err := s.db.Update(func(tx *bolt.Tx) error {
		meta := tx.Bucket(bucketMeta)
		var err error
		epoch, err = readEpoch(meta)
		if err != nil {
			return err
		}
		epoch++
		return writeEpoch(meta, epoch)
	})
	return epoch, err
}

// SessionSecret returns the HMAC key, creating it on first use.
func (s *Store) SessionSecret() ([]byte, error) {
	var secret []byte
	err := s.db.View(func(tx *bolt.Tx) error {
		secret = append([]byte(nil), tx.Bucket(bucketMeta).Get([]byte(MetaSessionSecret))...)
		return nil
	})
	if err != nil || len(secret) > 0 {
		return secret, err
	}

	candidate := make([]byte, sessionSecretBytes)
	if _, err := rand.Read(candidate); err != nil {
		return nil, fmt.Errorf("generate session secret: %w", err)
	}
	err = s.db.Update(func(tx *bolt.Tx) error {
		meta := tx.Bucket(bucketMeta)
		if existing := meta.Get([]byte(MetaSessionSecret)); existing != nil {
			secret = append([]byte(nil), existing...)
			return nil
		}
		if err := meta.Put([]byte(MetaSessionSecret), candidate); err != nil {
			return fmt.Errorf("store session secret: %w", err)
		}
		secret = candidate
		return nil
	})
	if err != nil {
		return nil, err
	}
	return secret, nil
}

func readEpoch(meta *bolt.Bucket) (int64, error) {
	raw := meta.Get([]byte(MetaSessionEpoch))
	if raw == nil {
		return 0, nil
	}
	epoch, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse session epoch: %w", err)
	}
	return epoch, nil
}

func writeEpoch(meta *bolt.Bucket, epoch int64) error {
	if err := meta.Put([]byte(MetaSessionEpoch), []byte(strconv.FormatInt(epoch, 10))); err != nil {
		return fmt.Errorf("store session epoch: %w", err)
	}
	return nil
}
