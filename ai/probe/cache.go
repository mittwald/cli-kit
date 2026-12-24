package probe

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mittwald/cli-kit/fsx"
)

// Entry stores a result for a single endpoint and settings fingerprint.
type Entry[T any] struct {
	BaseURL string `json:"base_url"`
	// Settings is a fingerprint of the request settings the probe ran with
	// (model + sampling params + extra_body + reasoning_effort). It is part of
	// the cache identity: changing any probed setting yields a different entry
	// instead of a stale hit. Empty on legacy entries written before settings
	// awareness, which therefore never match a non-empty fingerprint.
	Settings   string    `json:"settings"`
	DetectedAt time.Time `json:"detected_at"`
	Capability T         `json:"capability"`
}

type file[T any] struct {
	Entries []Entry[T] `json:"entries"`
}

// Cache stores application-defined capability records. Model identifies the model in a record.
// Share one cache instance among concurrent writers.
type Cache[T any] struct {
	Path  string
	Model func(T) string
	// ReplaceCorrupt lets Store atomically rebuild a cache that fails to
	// decode. Lookup still reports the error. File I/O failures are never
	// treated as corrupt data.
	ReplaceCorrupt bool
	mu             sync.Mutex
}

func normalized(s string) string { return strings.TrimRight(strings.TrimSpace(s), "/") }
func (c *Cache[T]) matches(e Entry[T], url, model, settings string) bool {
	return normalized(e.BaseURL) == normalized(url) && strings.TrimSpace(c.Model(e.Capability)) == strings.TrimSpace(model) && e.Settings == settings
}

// Lookup fetches the last saved value. A missing file returns os.ErrNotExist.
func (c *Cache[T]) Lookup(url, model, settings string) (T, bool, error) {
	var zero T
	f, err := readCacheFile[T](c.Path, false)
	if err != nil {
		return zero, false, err
	}
	for _, e := range f.Entries {
		if c.matches(e, url, model, settings) {
			return e.Capability, true, nil
		}
	}
	return zero, false, nil
}

// Store atomically replaces a matching entry or appends a new one.
func (c *Cache[T]) Store(e Entry[T]) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Path == "" {
		return errors.New("ai: empty cache path")
	}
	f, err := readCacheFile[T](c.Path, c.ReplaceCorrupt)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	e.BaseURL = normalized(e.BaseURL)
	e.DetectedAt = e.DetectedAt.UTC()
	for i, old := range f.Entries {
		if c.matches(old, e.BaseURL, c.Model(e.Capability), e.Settings) {
			f.Entries[i] = e
			return writeCacheFile(c.Path, f)
		}
	}
	f.Entries = append(f.Entries, e)
	return writeCacheFile(c.Path, f)
}

func readCacheFile[T any](path string, replaceCorrupt bool) (file[T], error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the cache file selected by the caller
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return file[T]{}, os.ErrNotExist
		}
		return file[T]{}, fmt.Errorf("modelcheck cache: reading %s: %w", path, err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return file[T]{}, nil
	}
	var result file[T]
	if err := json.Unmarshal(data, &result); err != nil {
		if replaceCorrupt {
			return file[T]{}, nil
		}
		return file[T]{}, fmt.Errorf("modelcheck cache: parsing %s: %w", path, err)
	}
	return result, nil
}

func writeCacheFile[T any](path string, file file[T]) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("modelcheck cache: creating directory: %w", err)
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("modelcheck cache: encoding: %w", err)
	}
	data = append(data, '\n')
	// fsx.WriteFile keeps the 0600 mode the cache has always had and syncs the
	// data before renaming it into place.
	if err := fsx.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("modelcheck cache: %w", err)
	}
	return nil
}
