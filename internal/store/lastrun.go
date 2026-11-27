package store

import (
	"fmt"

	bolt "go.etcd.io/bbolt"

	"github.com/maxim/dockup/internal/model"
)

// LastRun returns the most recent completed run.
func (s *Store) LastRun() (*model.LastRun, error) {
	var lastRun *model.LastRun
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketMeta).Get([]byte(MetaLastRun))
		if raw == nil {
			return nil
		}
		var value model.LastRun
		if err := decodeJSON(raw, &value); err != nil {
			return err
		}
		lastRun = &value
		return nil
	})
	return lastRun, err
}

// SaveLastRun persists the most recent completed run.
func (s *Store) SaveLastRun(lastRun model.LastRun) error {
	raw, err := encodeJSON(lastRun)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket(bucketMeta).Put([]byte(MetaLastRun), raw); err != nil {
			return fmt.Errorf("save last run: %w", err)
		}
		return nil
	})
}
