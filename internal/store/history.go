package store

import (
	"encoding/binary"
	"fmt"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/maxim/dockup/internal/model"
)

const defaultPageSize = 50
const maxPageSize = 200

// AddHistory stores an update attempt, assigns its ID and prunes old entries.
func (s *Store) AddHistory(entry model.HistoryEntry) (model.HistoryEntry, error) {
	if entry.Container == "" {
		return model.HistoryEntry{}, fmt.Errorf("history container is required")
	}

	err := s.db.Update(func(tx *bolt.Tx) error {
		meta := tx.Bucket(bucketMeta)
		seq := uint64(0)
		if raw := meta.Get([]byte(metaHistorySeq)); raw != nil {
			if len(raw) != 8 {
				return fmt.Errorf("invalid history sequence")
			}
			seq = binary.BigEndian.Uint64(raw)
		}
		seq++
		entry.ID = seq

		raw, err := encodeJSON(entry)
		if err != nil {
			return err
		}
		history := tx.Bucket(bucketHistory)
		key := make([]byte, 8)
		binary.BigEndian.PutUint64(key, seq)
		if err := history.Put(key, raw); err != nil {
			return fmt.Errorf("save history: %w", err)
		}

		seqRaw := make([]byte, 8)
		binary.BigEndian.PutUint64(seqRaw, seq)
		if err := meta.Put([]byte(metaHistorySeq), seqRaw); err != nil {
			return fmt.Errorf("save history sequence: %w", err)
		}

		count := 0
		cursor := history.Cursor()
		for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
			count++
		}
		for count > model.DefaultHistoryLimit {
			oldest, _ := cursor.First()
			if oldest == nil {
				break
			}
			if err := history.Delete(oldest); err != nil {
				return fmt.Errorf("prune history: %w", err)
			}
			count--
		}
		return nil
	})
	if err != nil {
		return model.HistoryEntry{}, err
	}
	return entry, nil
}

// History returns entries newest-first and the total number matching the filter.
func (s *Store) History(filter model.HistoryFilter) ([]model.HistoryEntry, int, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	entries := make([]model.HistoryEntry, 0, limit)
	total := 0

	err := s.db.View(func(tx *bolt.Tx) error {
		cursor := tx.Bucket(bucketHistory).Cursor()
		for k, v := cursor.Last(); k != nil; k, v = cursor.Prev() {
			var entry model.HistoryEntry
			if err := decodeJSON(v, &entry); err != nil {
				return err
			}
			if filter.Container != "" && entry.Container != filter.Container {
				continue
			}
			if filter.Status != "" && string(entry.Status) != filter.Status {
				continue
			}
			total++
			if total <= offset || len(entries) >= limit {
				continue
			}
			entries = append(entries, entry)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return entries, total, nil
}

// HistoryFor returns the latest entries for one container.
func (s *Store) HistoryFor(container string, limit int) ([]model.HistoryEntry, error) {
	entries, _, err := s.History(model.HistoryFilter{Container: container, Limit: limit})
	return entries, err
}

// HistoryEntry returns one history entry by ID.
func (s *Store) HistoryEntry(id uint64) (model.HistoryEntry, bool, error) {
	var (
		entry model.HistoryEntry
		found bool
	)
	key := make([]byte, 8)
	binary.BigEndian.PutUint64(key, id)

	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketHistory).Get(key)
		if raw == nil {
			return nil
		}
		found = true
		return decodeJSON(raw, &entry)
	})
	return entry, found, err
}

// LatestHistoryByContainer returns the finish time of the newest entry for
// every container.
func (s *Store) LatestHistoryByContainer() (map[string]time.Time, error) {
	out := make(map[string]time.Time)
	err := s.db.View(func(tx *bolt.Tx) error {
		cursor := tx.Bucket(bucketHistory).Cursor()
		for k, v := cursor.Last(); k != nil; k, v = cursor.Prev() {
			var entry model.HistoryEntry
			if err := decodeJSON(v, &entry); err != nil {
				return err
			}
			if _, seen := out[entry.Container]; !seen {
				out[entry.Container] = entry.FinishedAt
			}
		}
		return nil
	})
	return out, err
}
