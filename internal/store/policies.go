package store

import (
	"fmt"

	bolt "go.etcd.io/bbolt"

	"github.com/maxim/dockup/internal/model"
)

// SavePolicy stores an auto-update policy for a container.
func (s *Store) SavePolicy(name string, policy model.Policy) error {
	if name == "" {
		return fmt.Errorf("policy name is required")
	}
	raw, err := encodeJSON(policy)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket(bucketPolicies).Put([]byte(name), raw); err != nil {
			return fmt.Errorf("save policy: %w", err)
		}
		return nil
	})
}

// Policy returns a container policy.
func (s *Store) Policy(name string) (model.Policy, bool, error) {
	var (
		policy model.Policy
		found  bool
	)
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(bucketPolicies).Get([]byte(name))
		if raw == nil {
			return nil
		}
		found = true
		return decodeJSON(raw, &policy)
	})
	return policy, found, err
}

// Policies returns all stored policies.
func (s *Store) Policies() (map[string]model.Policy, error) {
	out := make(map[string]model.Policy)
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketPolicies).ForEach(func(k, v []byte) error {
			var policy model.Policy
			if err := decodeJSON(v, &policy); err != nil {
				return err
			}
			out[string(k)] = policy
			return nil
		})
	})
	return out, err
}

// DeletePolicy removes a container policy.
func (s *Store) DeletePolicy(name string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(bucketPolicies).Delete([]byte(name))
	})
}
