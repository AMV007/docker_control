package store

import (
	"fmt"

	bolt "go.etcd.io/bbolt"

	"github.com/maxim/dockup/internal/model"
)

// SchedulerState returns the persisted scheduler state.
func (s *Store) SchedulerState() (model.SchedulerState, error) {
	var state model.SchedulerState
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketMeta).Get([]byte(MetaSchedulerState))
		if raw == nil {
			return nil
		}
		return decodeJSON(raw, &state)
	})
	return state, err
}

// SaveSchedulerState persists the scheduler state.
func (s *Store) SaveSchedulerState(state model.SchedulerState) error {
	raw, err := encodeJSON(state)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket(bucketMeta).Put([]byte(MetaSchedulerState), raw); err != nil {
			return fmt.Errorf("save scheduler state: %w", err)
		}
		return nil
	})
}
