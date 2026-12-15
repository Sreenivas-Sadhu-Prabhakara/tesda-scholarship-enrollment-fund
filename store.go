package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/tesda-scholarship-enrollment-fund/internal/scholarship"
)

// Store keeps the register in memory and on disk in one plain JSON file.
//
// There is no database and no server. The file sits wherever the operator
// points -data at, so it can live in a folder that is already backed up.
// Writes go to a temporary file in the same directory and are renamed over
// the old one, so a crash or a full disk leaves the previous good file intact
// rather than half of a new one.
//
// The file holds scholars' names, addresses and whatever identifier the
// provider records for them. It is written with owner-only permissions and it
// is the operator's to protect: see the README for who can read it.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *scholarship.Register
}

// OpenStore loads the data file, or starts an empty register if there is not
// one yet.
//
// It REFUSES to open a file whose hash chain is broken or whose ledger does
// not replay, and says which entry is at fault. The tool cannot write such a
// file, so one means the file was changed by something other than this tool —
// an editor, a merge, a half-finished copy. Carrying on would mean showing
// balances worked out from a ledger nobody can stand behind, which is worse
// than not opening at all.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: scholarship.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	loaded := scholarship.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON, so it will not be opened: %w", absolute, err)
	}
	loaded.Normalise()

	if status := loaded.Verify(); !status.Intact {
		return nil, fmt.Errorf(
			"the ledger in %s has been changed by something other than this tool: %s.\n"+
				"This tool will not open it. Restore the file from your backup, or keep a copy of it as "+
				"evidence and start a new one — but do not carry on with balances worked out from a ledger "+
				"nobody can vouch for",
			absolute, status.Detail)
	}
	if _, err := loaded.View(); err != nil {
		return nil, fmt.Errorf(
			"the ledger in %s does not hold together: %w.\nThis tool will not open it, because every total "+
				"it showed you would be read off a ledger that breaks its own rules",
			absolute, err)
	}

	s.register = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the operator always knows which file they are working in.
func (s *Store) Path() string { return s.path }

// Read runs fn against the register under a read lock. fn must not keep the
// pointer or change anything behind it.
func (s *Store) Read(fn func(r *scholarship.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn against the register under a write lock and saves the file if
// fn succeeds. If the save fails, the change is taken back out of memory, so
// the tool never shows a ledger entry that is not on disk — an entry the
// operator can see but that will be gone after a restart is the worst of both.
func (s *Store) Write(fn func(r *scholarship.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entriesBefore := len(s.register.Entries)
	providerBefore := s.register.Provider
	paramsBefore := s.register.Params

	if err := fn(s.register); err != nil {
		return err
	}
	if err := s.save(); err != nil {
		s.register.Entries = s.register.Entries[:entriesBefore]
		s.register.Provider = providerBefore
		s.register.Params = paramsBefore
		return err
	}
	return nil
}

// save writes the data file atomically: a temporary file in the same
// directory, flushed to disk, then renamed over the target.
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// The register holds scholars' names, addresses and identifiers. It is
	// readable by its owner and nobody else.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
