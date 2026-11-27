package store

import (
	"fmt"

	bolt "go.etcd.io/bbolt"

	"github.com/maxim/dockup/internal/model"
)

var keyCurrentSettings = []byte("current")

// Settings returns the stored settings or defaults when none were saved.
func (s *Store) Settings() (model.Settings, error) {
	settings := model.DefaultSettings()

	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketSettings).Get(keyCurrentSettings)
		if raw == nil {
			return nil
		}
		return decodeJSON(raw, &settings)
	})
	if err != nil {
		return model.Settings{}, err
	}
	if settings.Registries == nil {
		settings.Registries = []model.RegistryCredential{}
	}
	return settings, nil
}

// SaveSettings validates and stores settings.
func (s *Store) SaveSettings(settings model.Settings) error {
	if errs := settings.Validate(); errs != nil {
		return errs
	}
	if settings.Registries == nil {
		settings.Registries = []model.RegistryCredential{}
	}
	raw, err := encodeJSON(settings)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket(bucketSettings).Put(keyCurrentSettings, raw); err != nil {
			return fmt.Errorf("save settings: %w", err)
		}
		return nil
	})
}
