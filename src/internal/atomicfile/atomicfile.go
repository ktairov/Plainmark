// Package atomicfile stages file writes next to their target, so a failed or
// interrupted write never truncates or corrupts the destination.
package atomicfile

import (
	"os"
	"path/filepath"
)

// Write creates path atomically: data is staged in a temporary file inside
// the target's directory, synced, and renamed over the target. perm is
// applied to the staged file before writing.
func Write(path string, data []byte, perm os.FileMode) error {
	staged, err := Stage(path, perm)
	if err != nil {
		return err
	}
	if err := staged.Write(data); err != nil {
		staged.Abort()
		return err
	}
	if err := staged.Sync(); err != nil {
		staged.Abort()
		return err
	}
	return staged.Commit()
}

// Staged is a temporary file that Commit turns into the target. Callers that
// need to re-check state between staging and replacing may pause there.
type Staged struct {
	file   *os.File
	target string
}

// Stage creates a hidden temporary file next to target.
func Stage(target string, perm os.FileMode) (*Staged, error) {
	// Keep the temporary name short even if the target uses the full name limit.
	f, err := os.CreateTemp(filepath.Dir(target), ".plainmark-*")
	if err != nil {
		return nil, err
	}
	if perm != 0 {
		if err := f.Chmod(perm); err != nil {
			f.Close()
			os.Remove(f.Name())
			return nil, err
		}
	}
	return &Staged{file: f, target: target}, nil
}

// Write stores data in the staged file.
func (s *Staged) Write(data []byte) error {
	_, err := s.file.Write(data)
	return err
}

// Sync flushes the staged file to disk.
func (s *Staged) Sync() error { return s.file.Sync() }

// Commit closes the staged file and renames it over the target.
func (s *Staged) Commit() error {
	if err := s.file.Close(); err != nil {
		os.Remove(s.file.Name())
		return err
	}
	if err := os.Rename(s.file.Name(), s.target); err != nil {
		os.Remove(s.file.Name())
		return err
	}
	return nil
}

// Abort discards the staged file.
func (s *Staged) Abort() {
	s.file.Close()
	os.Remove(s.file.Name())
}
