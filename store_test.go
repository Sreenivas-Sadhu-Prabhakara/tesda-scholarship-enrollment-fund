package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/tesda-scholarship-enrollment-fund/internal/scholarship"
)

func tempFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "register.json")
}

func TestOpenStoreWithNoFileStartsEmptyAndWritesNothing(t *testing.T) {
	path := tempFile(t)
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(r *scholarship.Register) {
		if len(r.Entries) != 0 {
			t.Fatalf("%d entries in a new register", len(r.Entries))
		}
		if len(r.Params.Bands) == 0 {
			t.Fatal("a new register has no attendance bands")
		}
	})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening the tool created a file before anything was saved")
	}
}

func TestStoreRoundTrip(t *testing.T) {
	path := tempFile(t)
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(r *scholarship.Register) error {
		r.Provider = scholarship.Provider{Name: "Example TVET Centre Inc.", AccreditationRef: "REF-1"}
		_, err := r.Append(scholarship.Entry{
			Kind: scholarship.KindProgramme, ProgrammeID: "TWSP-2026-01",
			Scheme: scholarship.SchemeTWSP, Qualification: "Shielded Metal Arc Welding NC II",
			RequiredMinutes: 600, FundingRef: "FUND-1",
			EventDate: scholarship.NewDate(2026, time.March, 2),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopening the file the tool just wrote: %v", err)
	}
	reopened.Read(func(r *scholarship.Register) {
		if r.Provider.Name != "Example TVET Centre Inc." {
			t.Errorf("provider came back as %q", r.Provider.Name)
		}
		if len(r.Entries) != 1 || r.Entries[0].ProgrammeID != "TWSP-2026-01" {
			t.Errorf("entries came back as %+v", r.Entries)
		}
		if !r.Verify().Intact {
			t.Error("the chain did not survive the round trip")
		}
	})
}

// The file holds scholars' names and addresses. Nobody but its owner reads it.
func TestDataFileIsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes do not work this way on Windows")
	}
	path := tempFile(t)
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(r *scholarship.Register) error {
		r.Provider.Name = "Example TVET Centre Inc."
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("the data file is mode %o; it holds personal data and must be 0600", mode)
	}
}

// A ledger edited outside the tool is not opened. Showing balances read off a
// ledger nobody can vouch for is worse than refusing to start.
func TestOpenStoreRefusesATamperedLedger(t *testing.T) {
	path := tempFile(t)
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(r *scholarship.Register) error {
		if _, err := r.Append(scholarship.Entry{
			Kind: scholarship.KindProgramme, ProgrammeID: "P1", Scheme: scholarship.SchemeSTEP,
			Qualification: "Cookery NC II", RequiredMinutes: 600,
			EventDate: scholarship.NewDate(2026, time.March, 2),
		}); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "Cookery NC II", "Cookery NC III", 1)
	if edited == string(raw) {
		t.Fatal("the test could not find the qualification in the file")
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := OpenStore(path); err == nil {
		t.Fatal("a hand-edited ledger was opened as though nothing had happened")
	} else if !strings.Contains(err.Error(), "changed by something other than this tool") {
		t.Fatalf("the refusal does not explain what happened: %v", err)
	}
}

// A ledger whose entries are each individually well-formed but which breaks
// its own rules as a whole is refused too — the hash chain cannot catch a
// file that was rebuilt, only one that was edited.
func TestOpenStoreRefusesALedgerThatDoesNotReplay(t *testing.T) {
	path := tempFile(t)
	// A liquidation against a disbursement that is not there. Written
	// directly, with no hashes, to stand in for a file produced by something
	// other than this tool.
	bogus := map[string]any{
		"provider": map[string]any{},
		"params": map[string]any{
			"bands":       scholarship.DefaultBands(),
			"bandsSource": "test",
		},
		"entries": []map[string]any{{
			"seq": 1, "kind": "liquidation", "recordedAt": "2026-03-12T00:00:00Z",
			"eventDate": "2026-03-12", "disbursementRef": "CHQ-NOPE",
			"receiptRef": "OR-1", "centavos": 100, "prevHash": "", "hash": "",
		}},
	}
	raw, err := json.Marshal(bogus)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a ledger that breaks its own rules was opened")
	}
}

func TestOpenStoreRefusesRubbish(t *testing.T) {
	path := tempFile(t)
	if err := os.WriteFile(path, []byte("this is not JSON"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a file that is not JSON was opened")
	}
}

// A refused write leaves memory exactly as it was, so the interface never
// shows an entry that is not on disk.
func TestWriteRollsBackWhenTheDomainRefuses(t *testing.T) {
	path := tempFile(t)
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Write(func(r *scholarship.Register) error {
		_, appendErr := r.Append(scholarship.Entry{
			Kind: scholarship.KindEnrolment, ProgrammeID: "NOPE", ScholarID: "S1",
			ScholarName: "Juan Dela Cruz", EventDate: scholarship.NewDate(2026, time.March, 2),
		})
		return appendErr
	})
	if err == nil {
		t.Fatal("an enrolment into a programme that does not exist was accepted")
	}
	store.Read(func(r *scholarship.Register) {
		if len(r.Entries) != 0 {
			t.Fatalf("%d entries after a refused write", len(r.Entries))
		}
	})
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatal("a refused write created the data file")
	}
}
