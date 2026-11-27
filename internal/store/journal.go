package store

import (
	"encoding/json"
	"fmt"

	"github.com/maxim/dockup/internal/model"
)

const metaUpdateJournal = "update_journal"

// SaveUpdateJournal stores the current destructive update phase.
func (s *Store) SaveUpdateJournal(journal model.UpdateJournal) error {
	raw, err := json.Marshal(journal)
	if err != nil {
		return fmt.Errorf("encode update journal: %w", err)
	}
	return s.SetMeta(metaUpdateJournal, raw)
}

// UpdateJournal returns the saved journal, or nil when no update is in flight.
func (s *Store) UpdateJournal() (*model.UpdateJournal, error) {
	raw, ok, err := s.Meta(metaUpdateJournal)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	var journal model.UpdateJournal
	if err := json.Unmarshal(raw, &journal); err != nil {
		return nil, fmt.Errorf("decode update journal: %w", err)
	}
	return &journal, nil
}

// ClearUpdateJournal removes the persisted recovery record.
func (s *Store) ClearUpdateJournal() error {
	return s.DeleteMeta(metaUpdateJournal)
}
