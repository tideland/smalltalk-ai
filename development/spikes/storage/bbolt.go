//go:build bbolt

package main

import (
	"bytes"
	"fmt"
	"time"

	bolt "go.etcd.io/bbolt"
)

const engineName = "bbolt"

// boltStore owns one bbolt handle using default synchronous commits.
//
// Implements: J-03@1/AC-09.
type boltStore struct{ db *bolt.DB }

// openStorage opens the pinned candidate without adding it to the production module.
//
// Implements: J-03@1/AC-09.
func openStorage(path string, create bool) (storage, error) {
	if err := preparePath(path, create); err != nil {
		return nil, err
	}
	db, err := bolt.Open(path, 0600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return nil, err
	}
	s := &boltStore{db}
	if create {
		err = db.Update(func(tx *bolt.Tx) error {
			metadata, err := tx.CreateBucket([]byte("project"))
			if err != nil {
				return err
			}
			if err := metadata.Put([]byte("schema"), []byte{1}); err != nil {
				return err
			}
			_, err = tx.CreateBucket([]byte("revisions"))
			return err
		})
	} else {
		err = db.View(func(tx *bolt.Tx) error {
			bucket := tx.Bucket([]byte("project"))
			if bucket == nil || !bytes.Equal(bucket.Get([]byte("schema")), []byte{1}) || tx.Bucket([]byte("revisions")) == nil {
				return fmt.Errorf("unsupported bbolt experiment schema")
			}
			return nil
		})
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Save writes the graph and immutable revisions in one rollback-capable transaction.
//
// Implements: J-03@1/AC-09.
func (s *boltStore) Save(value record, fail bool) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket([]byte("project")).Put([]byte("snapshot"), value.Snapshot); err != nil {
			return err
		}
		if fail {
			return errInjected
		}
		bucket := tx.Bucket([]byte("revisions"))
		for _, revision := range value.Revisions {
			key := encode(struct {
				Kind, Identifier string
				Version          int
			}{revision.Kind, revision.Identifier, revision.Version})
			existing := bucket.Get(key)
			if existing != nil {
				if !bytes.Equal(existing, []byte(revision.Text)) {
					return fmt.Errorf("immutable revision conflict")
				}
				continue
			}
			if err := bucket.Put(key, []byte(revision.Text)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Load copies transaction-owned bytes before releasing the read transaction.
//
// Implements: J-03@1/AC-09.
func (s *boltStore) Load() (record, error) {
	var value record
	err := s.db.View(func(tx *bolt.Tx) error {
		value.Snapshot = bytes.Clone(tx.Bucket([]byte("project")).Get([]byte("snapshot")))
		if len(value.Snapshot) == 0 {
			return fmt.Errorf("missing snapshot")
		}
		return tx.Bucket([]byte("revisions")).ForEach(func(key, content []byte) error {
			var identity struct {
				Kind, Identifier string
				Version          int
			}
			if err := decode(key, &identity); err != nil {
				return err
			}
			value.Revisions = append(value.Revisions, revision{identity.Kind, identity.Identifier, identity.Version, string(content)})
			return nil
		})
	})
	sortRevisions(value.Revisions)
	return value, err
}

// Close releases the bbolt database and its file lock.
//
// Implements: J-03@1/AC-09.
func (s *boltStore) Close() error { return s.db.Close() }

// Settings reports the candidate's actual synchronization flags.
//
// Implements: J-03@1/AC-09.
func (s *boltStore) Settings() string {
	return fmt.Sprintf("bbolt NoSync=%t NoGrowSync=%t", s.db.NoSync, s.db.NoGrowSync)
}
