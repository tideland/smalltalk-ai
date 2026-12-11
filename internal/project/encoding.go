package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/object"
	bolt "go.etcd.io/bbolt"
)

// layout validates the application's bucket layout and schema before reading or writing state.
//
// Implements: J-03@1/AC-08, J-15@1/AC-03.
func layout(tx *bolt.Tx) (*bolt.Bucket, *bolt.Bucket, error) {
	meta, revisions := tx.Bucket([]byte("project")), tx.Bucket([]byte("revisions"))
	if meta == nil || revisions == nil {
		return nil, nil, fmt.Errorf("%w: missing project or revisions bucket", ErrData)
	}
	if string(meta.Get([]byte("format"))) != storageFormat {
		return nil, nil, fmt.Errorf("%w: unsupported database format; expected %s", ErrData, storageFormat)
	}
	schema, err := readNumber(meta, "schema")
	if err != nil {
		return nil, nil, err
	}
	if schema != schemaVersion {
		return nil, nil, fmt.Errorf("%w: found %d, supported %d", ErrSchema, schema, schemaVersion)
	}
	err = tx.ForEach(func(name []byte, bucket *bolt.Bucket) error {
		if string(name) != "project" && string(name) != "revisions" {
			return fmt.Errorf("%w: unknown bucket %q", ErrData, name)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	count := 0
	err = meta.ForEach(func(key, value []byte) error {
		switch string(key) {
		case "format", "schema", "scope", "generation", "snapshot":
			count++
		case "mcp-connections":
		default:
			return fmt.Errorf("%w: unknown metadata field %q", ErrData, key)
		}
		if value == nil {
			return fmt.Errorf("%w: metadata field %q is a bucket", ErrData, key)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if count != 5 {
		return nil, nil, fmt.Errorf("%w: incomplete project metadata", ErrData)
	}
	return meta, revisions, nil
}

// putNumber writes an unsigned metadata number in a fixed, platform-independent encoding.
//
// Implements: J-03@1/AC-08.
func putNumber(bucket *bolt.Bucket, key string, value uint64) error {
	var data [8]byte
	binary.BigEndian.PutUint64(data[:], value)
	return bucket.Put([]byte(key), data[:])
}

// readNumber rejects absent or malformed fixed-width metadata numbers.
//
// Implements: J-03@1/AC-08.
func readNumber(bucket *bolt.Bucket, key string) (uint64, error) {
	data := bucket.Get([]byte(key))
	if len(data) != 8 {
		return 0, fmt.Errorf("%w: invalid %s metadata", ErrData, key)
	}
	return binary.BigEndian.Uint64(data), nil
}

// writeState writes all graph metadata within its caller's atomic transaction.
//
// Implements: J-03@1/AC-03, J-03@1/AC-07.
func writeState(meta *bolt.Bucket, scope string, generation uint64, snapshot []byte) error {
	if err := meta.Put([]byte("snapshot"), snapshot); err != nil {
		return err
	}
	if err := meta.Put([]byte("scope"), []byte(scope)); err != nil {
		return err
	}
	return putNumber(meta, "generation", generation)
}

// revisionStorageKey hashes a uniquely delimited revision identity into a bounded bbolt key.
// The encoded value retains the full identity so collisions cannot silently replace a revision.
//
// Implements: J-03@1/AC-05, J-03@1/AC-08.
func revisionStorageKey(revision Revision) []byte {
	hash := sha256.New()
	kind := revision.Kind
	if kind == "brief" {
		kind = "context" // Keep the established on-disk identity.
	}
	hash.Write([]byte(kind))
	hash.Write([]byte{0})
	var version [8]byte
	binary.BigEndian.PutUint64(version[:], uint64(revision.Version))
	hash.Write(version[:])
	hash.Write([]byte(revision.Identifier))
	return hash.Sum(nil)
}

// readRevision validates encoded text, its identity, and its canonical storage key.
//
// Implements: J-03@1/AC-05, J-03@1/AC-08.
func readRevision(key, data []byte) (Revision, error) {
	var revision Revision
	if data == nil {
		return revision, fmt.Errorf("%w: nested bucket in revisions", ErrData)
	}
	if err := decodeValue(data, &revision); err != nil {
		return revision, err
	}
	if revision.Kind == "context" {
		revision.Kind = "brief"
	}
	if err := validateRevision(revision); err != nil {
		return revision, err
	}
	if !bytes.Equal(key, revisionStorageKey(revision)) {
		return revision, fmt.Errorf("%w: revision storage key differs from its identity", ErrData)
	}
	return revision, nil
}

// encodeValue preserves arbitrary Go string bytes without serializing executable behavior.
//
// Implements: J-03@1/AC-01, J-03@1/AC-05, J-03@1/AC-07.
func encodeValue(value any) ([]byte, error) {
	var buffer bytes.Buffer
	if err := gob.NewEncoder(&buffer).Encode(value); err != nil {
		return nil, fmt.Errorf("encode project data: %w", err)
	}
	return buffer.Bytes(), nil
}

// decodeValue rejects malformed encodings and trailing bytes in a single data record.
//
// Implements: J-03@1/AC-08.
func decodeValue(data []byte, value any) error {
	reader := bytes.NewReader(data)
	if err := gob.NewDecoder(reader).Decode(value); err != nil {
		return fmt.Errorf("%w: decode project data: %w", ErrData, err)
	}
	if reader.Len() != 0 {
		return fmt.Errorf("%w: trailing project data", ErrData)
	}
	return nil
}

// encode preserves a versioned object snapshot as a lossless data-only record.
//
// Implements: J-03@1/AC-01, J-03@1/AC-05, J-03@1/AC-07.
func encode(snapshot object.Snapshot) ([]byte, error) { return encodeValue(snapshot) }

// decode reads one snapshot before structural object validation.
//
// Implements: J-03@1/AC-08.
func decode(data []byte) (object.Snapshot, error) {
	var snapshot object.Snapshot
	err := decodeValue(data, &snapshot)
	return snapshot, err
}
