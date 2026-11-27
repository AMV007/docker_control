package store

import (
	"fmt"

	bolt "go.etcd.io/bbolt"

	"github.com/maxim/dockup/internal/model"
)

// SaveCheck stores the latest registry check for a container.
func (s *Store) SaveCheck(name string, result model.CheckResult) error {
	if name == "" {
		return fmt.Errorf("check name is required")
	}
	raw, err := encodeJSON(result)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket(bucketChecks).Put([]byte(name), raw); err != nil {
			return fmt.Errorf("save check: %w", err)
		}
		return nil
	})
}

// Check returns the latest registry check for a container.
func (s *Store) Check(name string) (model.CheckResult, bool, error) {
	var (
		result model.CheckResult
		found  bool
	)
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketChecks).Get([]byte(name))
		if raw == nil {
			return nil
		}
		found = true
		return decodeJSON(raw, &result)
	})
	return result, found, err
}

// Checks returns all stored registry checks.
func (s *Store) Checks() (map[string]model.CheckResult, error) {
	out := make(map[string]model.CheckResult)
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketChecks).ForEach(func(k, v []byte) error {
			var result model.CheckResult
			if err := decodeJSON(v, &result); err != nil {
				return err
			}
			out[string(k)] = result
			return nil
		})
	})
	return out, err
}

// DeleteCheck removes a stored check.
func (s *Store) DeleteCheck(name string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketChecks).Delete([]byte(name))
	})
}
