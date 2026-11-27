package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Bucket names.
var (
	bucketMeta     = []byte("meta")
	bucketSettings = []byte("settings")
	bucketPolicies = []byte("policies")
	bucketChecks   = []byte("checkcache")
	bucketHistory  = []byte("history")
)

// Meta keys.
const (
	MetaSchemaVersion  = "schema_version"
	MetaPasswordHash   = "password_hash"
	MetaSessionSecret  = "session_secret"
	MetaSessionEpoch   = "session_epoch"
	MetaSchedulerState = "scheduler_state"
	MetaLastRun        = "last_run"
	MetaLastRunSummary = "last_run_summary"
	metaHistorySeq     = "history_seq"
)

const schemaVersion = "1"

// Store persists settings, policies, check results and history in bbolt.
type Store struct {
	db *bolt.DB
}

// Open opens or creates the database.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: 2 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	s := &Store{db: db}
	if err := s.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("set database permissions: %w", err)
	}
	return s, nil
}

func (s *Store) init() error {
	return s.db.Update(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{bucketMeta, bucketSettings, bucketPolicies, bucketChecks, bucketHistory} {
			if _, err := tx.CreateBucketIfNotExists(name); err != nil {
				return fmt.Errorf("create bucket %s: %w", name, err)
			}
		}
		meta := tx.Bucket(bucketMeta)
		if meta.Get([]byte(MetaSchemaVersion)) == nil {
			if err := meta.Put([]byte(MetaSchemaVersion), []byte(schemaVersion)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Meta returns a raw metadata value.
func (s *Store) Meta(key string) ([]byte, bool, error) {
	var (
		value []byte
		found bool
	)
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketMeta).Get([]byte(key))
		if raw != nil {
			value = append([]byte(nil), raw...)
			found = true
		}
		return nil
	})
	return value, found, err
}

// SetMeta stores a raw metadata value.
func (s *Store) SetMeta(key string, value []byte) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketMeta).Put([]byte(key), value)
	})
}

// DeleteMeta removes a metadata value.
func (s *Store) DeleteMeta(key string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketMeta).Delete([]byte(key))
	})
}

// SchemaVersion returns the stored schema version.
func (s *Store) SchemaVersion() (string, error) {
	raw, ok, err := s.Meta(MetaSchemaVersion)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	return string(raw), nil
}

func decodeJSON(raw []byte, target any) error {
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("decode stored value: %w", err)
	}
	return nil
}

func encodeJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode value: %w", err)
	}
	return raw, nil
}
