package main

import (
	"os"
	"path/filepath"
	"testing"
)

func newTestDB(t *testing.T, maxSize int) (*DB[string, string], string, string) {
	t.Helper()
	dir := t.TempDir()
	walPath := filepath.Join(dir, "wal.db")
	manifestPath := filepath.Join(dir, "manifest.db")
	db, err := NewDB[string, string](walPath, manifestPath, maxSize)
	if err != nil {
		t.Fatalf("NewDB failed: %v", err)
	}
	t.Cleanup(func() { db.wal.Close() })
	return db, walPath, manifestPath
}

func TestPutGetDelete(t *testing.T) {
	db, _, _ := newTestDB(t, 10)

	if err := db.Put("a", "apple"); err != nil {
		t.Fatalf("Put failed: %v", err)
	}
	got, err := db.Get("a")
	if err != nil || got != "apple" {
		t.Fatalf("Get(a) = (%q, %v), want (\"apple\", nil)", got, err)
	}

	if err := db.Delete("a"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := db.Get("a"); err != ErrDeleted {
		t.Fatalf("Get(a) after Delete = %v, want ErrDeleted", err)
	}

	if _, err := db.Get("missing"); err != ErrNotFound {
		t.Fatalf("Get(missing) = %v, want ErrNotFound", err)
	}
}

func TestFlushAndSparseIndex(t *testing.T) {
	// maxSize=2 forces flushes to SSTables while leaving the last key in MemTable
	db, _, _ := newTestDB(t, 2)

	entries := map[string]string{
		"a": "apple",
		"b": "banana",
		"c": "cherry",
		"d": "date",
		"e": "elderberry",
	}
	for k, v := range entries {
		if err := db.Put(k, v); err != nil {
			t.Fatalf("Put(%s) failed: %v", k, err)
		}
	}

	for k, want := range entries {
		got, err := db.Get(k)
		if err != nil || got != want {
			t.Fatalf("Get(%s) = (%q, %v), want (%q, nil)", k, got, err, want)
		}
	}
}

func TestWALRecovery(t *testing.T) {
	dir := t.TempDir()
	walPath := filepath.Join(dir, "wal.db")
	manifestPath := filepath.Join(dir, "manifest.db")

	db1, err := NewDB[string, string](walPath, manifestPath, 10)
	if err != nil {
		t.Fatalf("NewDB 1 failed: %v", err)
	}
	if err := db1.Put("k1", "v1"); err != nil {
		t.Fatalf("Put failed: %v", err)
	}
	db1.wal.Close() // simulate restart before flush

	db2, err := NewDB[string, string](walPath, manifestPath, 10)
	if err != nil {
		t.Fatalf("NewDB 2 failed: %v", err)
	}
	defer db2.wal.Close()

	got, err := db2.Get("k1")
	if err != nil || got != "v1" {
		t.Fatalf("recovered Get(k1) = (%q, %v), want (\"v1\", nil)", got, err)
	}
}

func TestLeveledCompaction(t *testing.T) {
	db, _, _ := newTestDB(t, 2)

	_ = db.Put("a", "apple")
	_ = db.Put("b", "banana") // flushes to L0
	_ = db.Delete("a")
	_ = db.Put("c", "cherry") // flushes to L0

	if err := db.Compact(); err != nil {
		t.Fatalf("Compact failed: %v", err)
	}

	if _, err := db.Get("a"); err != ErrNotFound {
		t.Fatalf("Get(a) after compaction = %v, want ErrNotFound", err)
	}
	for k, want := range map[string]string{"b": "banana", "c": "cherry"} {
		got, err := db.Get(k)
		if err != nil || got != want {
			t.Fatalf("Get(%s) after compaction = (%q, %v), want (%q, nil)", k, got, err, want)
		}
	}
}

func TestWALCorruptTailTruncation(t *testing.T) {
	dir := t.TempDir()
	walPath := filepath.Join(dir, "wal.db")
	manifestPath := filepath.Join(dir, "manifest.db")

	db1, err := NewDB[string, string](walPath, manifestPath, 10)
	if err != nil {
		t.Fatalf("NewDB 1 failed: %v", err)
	}
	if err := db1.Put("k1", "v1"); err != nil {
		t.Fatalf("Put failed: %v", err)
	}
	db1.wal.Close()

	// Simulate a crash mid-write by appending corrupt bytes to the end of wal.db.
	f, err := os.OpenFile(walPath, os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatalf("open wal for corruption failed: %v", err)
	}
	if _, err := f.Write([]byte{0x10, 0x00, 0x00, 0x00, 0xde, 0xad, 0xbe, 0xef, 0x01, 0x02}); err != nil {
		t.Fatalf("write corrupt tail failed: %v", err)
	}
	f.Close()

	db2, err := NewDB[string, string](walPath, manifestPath, 10)
	if err != nil {
		t.Fatalf("NewDB 2 failed: %v", err)
	}
	defer db2.wal.Close()

	got, err := db2.Get("k1")
	if err != nil || got != "v1" {
		t.Fatalf("recovered Get(k1) = (%q, %v), want (\"v1\", nil)", got, err)
	}
}

