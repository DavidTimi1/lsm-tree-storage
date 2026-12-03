package main

import (
	"cmp"
	"fmt"
	"io"
	"os"
)

// in memory storage
type MemTable[K cmp.Ordered, V any] struct {
	data map[K]V // generic key type
}

func (m *MemTable[K, V]) Put(key K, value V) {
	m.data[key] = value
}

func (m *MemTable[K, V]) Get(key K) (V, bool) {
	value, ok := m.data[key]
	var zero V // getting the zero value for the V data type whatever it may be

	if !ok {
		return zero, false
	}
	return value, true
}

// create a new memtable
// is a reciever function that uses the generic type parameters K and V
func NewMemTable[K cmp.Ordered, V any]() *MemTable[K, V] {
	return &MemTable[K, V]{
		data: make(map[K]V), // uses make not new to ensure that the map is initialized
	}
}

// create the umbrella d struct with the memtables, sttabes, manifest and other fields
const numLevels = 3

type DB[K cmp.Ordered, V any] struct {
	memtable *MemTable[K, V]
	levels   [][]*SSTable[K, V]
	wal      *WAL[K, V]
	manifest *Manifest
	maxSize  int
	nextSST  int
}

// factory function for DB type
func NewDB[K cmp.Ordered, V any](walPath, manifestPath string, maxSize int) (*DB[K, V], error) {
	memtable := NewMemTable[K, V]()
	wal, err := OpenWAL[K, V](walPath)
	if err != nil {
		return nil, err
	}
	if err := wal.Replay(memtable); err != nil {
		wal.Close()
		return nil, err
	}
	manifest, sstPaths, err := OpenManifest(manifestPath)
	if err != nil {
		wal.Close()
		return nil, err
	}
	levels := make([][]*SSTable[K, V], numLevels)
	levels[0] = loadSSTables[K, V](sstPaths)
	return &DB[K, V]{
		memtable: memtable,
		levels:   levels,
		wal:      wal,
		manifest: manifest,
		maxSize:  maxSize,
		nextSST:  len(sstPaths),
	}, nil
}

func (db *DB[K, V]) sstPaths() []string {
	var paths []string
	for _, lvl := range db.levels {
		for _, s := range lvl {
			paths = append(paths, s.path)
		}
	}
	return paths
}

func (db *DB[K, V]) Put(key K, value V) error {
	if err := db.wal.Append(key, value); err != nil {
		return err
	}
	db.memtable.Put(key, value)
	if len(db.memtable.data) >= db.maxSize {
		sstPath := fmt.Sprintf("sst_%d.db", db.nextSST)
		db.nextSST++
		sst, err := writeSSTable(db.memtable, sstPath)
		if err != nil {
			return err
		}
		db.levels[0] = append(db.levels[0], sst)
		if err := db.manifest.Save(db.sstPaths()); err != nil {
			return err
		}
		db.memtable = NewMemTable[K, V]()
		if err := db.wal.Reset(); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB[K, V]) Get(key K) (V, error) {
	if val, ok := db.memtable.Get(key); ok {
		var zero V
		if any(val) == any(zero) {
			return zero, ErrDeleted
		}
		return val, nil
	}
	for _, lvl := range db.levels {
		for i := len(lvl) - 1; i >= 0; i-- {
			val, err := lvl[i].Get(key)
			if err == nil {
				return val, nil
			}
			if err == ErrDeleted {
				var zero V
				return zero, ErrDeleted
			}
			if err != ErrNotFound {
				var zero V
				return zero, err
			}
		}
	}
	var zero V
	return zero, ErrNotFound
}

func (db *DB[K, V]) Delete(key K) error {
	var zero V
	return db.Put(key, zero)
}

func (db *DB[K, V]) Compact() error {
	for lvl := 0; lvl < numLevels-1; lvl++ {
		if len(db.levels[lvl]) == 0 {
			continue
		}
		if err := db.compactLevel(lvl); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB[K, V]) compactLevel(level int) error {
	if level >= numLevels-1 || len(db.levels[level]) == 0 {
		return nil
	}

	merged := NewMemTable[K, V]()
	// Read target level (L+1) first, then source level (L) so newer entries overwrite older ones.
	toMerge := append([]*SSTable[K, V]{}, db.levels[level+1]...)
	toMerge = append(toMerge, db.levels[level]...)

	for _, sst := range toMerge {
		file, err := os.Open(sst.path)
		if err != nil {
			return err
		}
		for {
			pair, err := readPair[K, V](file)
			if err != nil {
				if err == io.EOF {
					break
				}
				file.Close()
				return err
			}
			merged.Put(pair.Key, pair.Value)
		}
		file.Close()
	}

	// Only drop tombstones if there are no older SSTables below level+1.
	isBottom := true
	for deeper := level + 2; deeper < numLevels; deeper++ {
		if len(db.levels[deeper]) > 0 {
			isBottom = false
			break
		}
	}
	if isBottom {
		var zero V
		for k, v := range merged.data {
			if any(v) == any(zero) {
				delete(merged.data, k)
			}
		}
	}

	compactedPath := fmt.Sprintf("sst_%d.db", db.nextSST)
	db.nextSST++
	compactedSST, err := writeSSTable(merged, compactedPath)
	if err != nil {
		return err
	}

	db.levels[level] = nil
	db.levels[level+1] = []*SSTable[K, V]{compactedSST}
	if err := db.manifest.Save(db.sstPaths()); err != nil {
		return err
	}
	for _, old := range toMerge {
		os.Remove(old.path)
	}
	return nil
}

func main() {
	db, err := NewDB[string, string]("wal.db", "manifest.db", 2)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.wal.Close()
	fmt.Println("Adding key value")
	db.Put("a", "apple")
	db.Put("b", "banana") // triggers flush to sst_0.db
	fmt.Println("Getting value")
	val, _ := db.Get("a")
	fmt.Println(val)
	fmt.Println("Deleting value")
	db.Delete("a")
	db.Put("c", "cherry") // triggers flush to sst_1.db
	fmt.Println("Compacting SSTables...")
	if err := db.Compact(); err != nil {
		fmt.Println("Compact error:", err)
		return
	}
	fmt.Println("Getting deleted value after compaction:")
	val, err = db.Get("a")
	fmt.Println(val, err)
}
