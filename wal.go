package main

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/gob"
	"hash/crc32"
	"io"
	"os"
)

type WAL[K cmp.Ordered, V any] struct {
	path string
	file *os.File
}

func OpenWAL[K cmp.Ordered, V any](path string) (*WAL[K, V], error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0644)
	if err != nil {
		return nil, err
	}
	return &WAL[K, V]{
		path: path,
		file: file,
	}, nil
}

// Append writes [4-byte length][4-byte CRC32][gob payload] and syncs to disk.
func (w *WAL[K, V]) Append(key K, value V, deleted bool) error {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(Pair[K, V]{Key: key, Value: value, Deleted: deleted}); err != nil {
		return err
	}
	payload := buf.Bytes()
	checksum := crc32.ChecksumIEEE(payload)

	var header [8]byte
	binary.LittleEndian.PutUint32(header[0:4], uint32(len(payload)))
	binary.LittleEndian.PutUint32(header[4:8], checksum)

	if _, err := w.file.Write(header[:]); err != nil {
		return err
	}
	if _, err := w.file.Write(payload); err != nil {
		return err
	}
	return w.file.Sync()
}

// Replay reads valid WAL records into memtable and truncates any incomplete/corrupt tail.
func (w *WAL[K, V]) Replay(memtable *MemTable[K, V]) error {
	if _, err := w.file.Seek(0, io.SeekStart); err != nil {
		return err
	}

	var lastValidOffset int64
	var header [8]byte

	for {
		if _, err := io.ReadFull(w.file, header[:]); err != nil {
			if err == io.EOF {
				break
			}
			// Incomplete header at EOF: truncate back to last valid record.
			return w.truncateTail(lastValidOffset)
		}

		size := binary.LittleEndian.Uint32(header[0:4])
		expectedCRC := binary.LittleEndian.Uint32(header[4:8])

		payload := make([]byte, size)
		if _, err := io.ReadFull(w.file, payload); err != nil {
			return w.truncateTail(lastValidOffset)
		}

		if crc32.ChecksumIEEE(payload) != expectedCRC {
			return w.truncateTail(lastValidOffset)
		}

		var pair Pair[K, V]
		if err := gob.NewDecoder(bytes.NewReader(payload)).Decode(&pair); err != nil {
			return w.truncateTail(lastValidOffset)
		}

		if pair.Deleted {
			memtable.Delete(pair.Key)
		} else {
			memtable.Put(pair.Key, pair.Value)
		}
		lastValidOffset += int64(8 + size)
	}
	return nil
}

func (w *WAL[K, V]) truncateTail(offset int64) error {
	if err := w.file.Truncate(offset); err != nil {
		return err
	}
	if err := w.file.Sync(); err != nil {
		return err
	}
	_, err := w.file.Seek(offset, io.SeekStart)
	return err
}

func (w *WAL[K, V]) Reset() error {
	if err := w.file.Close(); err != nil {
		return err
	}
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	w.file = file
	return nil
}

func (w *WAL[K, V]) Close() error {
	return w.file.Close()
}
