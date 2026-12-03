package main

import (
	"cmp"
	"encoding/gob"
	"io"
	"os"
)

// the write ahead log struct
type WAL[K cmp.Ordered, V any] struct {
	path    string
	file    *os.File
	encoder *gob.Encoder
}

func OpenWAL[K cmp.Ordered, V any](path string) (*WAL[K, V], error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0644)
	if err != nil {
		return nil, err
	}
	return &WAL[K, V]{
		path:    path,
		file:    file,
		encoder: gob.NewEncoder(file),
	}, nil
}

func (w *WAL[K, V]) Append(key K, value V, deleted bool) error {
	if err := w.encoder.Encode(Pair[K, V]{Key: key, Value: value, Deleted: deleted}); err != nil {
		return err
	}
	return w.file.Sync()
}

// repopulates the memtable from the existing wal on start
func (w *WAL[K, V]) Replay(memtable *MemTable[K, V]) error {
	if _, err := w.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	decoder := gob.NewDecoder(w.file)
	for {
		var pair Pair[K, V]
		if err := decoder.Decode(&pair); err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
		if pair.Deleted {
			memtable.Delete(pair.Key)
		} else {
			memtable.Put(pair.Key, pair.Value)
		}
	}
	return nil
}

func (w *WAL[K, V]) Reset() error {
	if err := w.file.Close(); err != nil {
		return err
	}
	// opens and cleans out the file
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	w.file = file
	w.encoder = gob.NewEncoder(file)
	return nil
}

func (w *WAL[K, V]) Close() error {
	return w.file.Close()
}

