package main

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"sort"
)

const (
	indexInterval = 2   // record byte offset every N keys for the sparse index
	bloomBits     = 128 // size of the bit array (m)
	bloomHashes   = 3   // number of hash positions per key (k)
)

// BloomFilter lets us skip SSTables that definitely do not contain a key
type BloomFilter struct {
	bits []bool
}

func newBloomFilter() *BloomFilter {
	return &BloomFilter{bits: make([]bool, bloomBits)}
}

// hashes generates two 64-bit FNV hashes for double hashing: (h1 + i*h2) % m
func (b *BloomFilter) hashes(key any) (uint64, uint64) {
	s := fmt.Sprintf("%v", key)
	h1 := fnv.New64a()
	h1.Write([]byte(s))
	h2 := fnv.New64()
	h2.Write([]byte(s))
	return h1.Sum64(), h2.Sum64()
}

func (b *BloomFilter) Add(key any) {
	h1, h2 := b.hashes(key)
	for i := range bloomHashes {
		idx := (h1 + uint64(i)*h2) % bloomBits
		b.bits[idx] = true
	}
}

func (b *BloomFilter) MightContain(key any) bool {
	h1, h2 := b.hashes(key)
	for i := range bloomHashes {
		idx := (h1 + uint64(i)*h2) % bloomBits
		if !b.bits[idx] {
			return false
		}
	}
	return true
}

var (
	ErrNotFound = errors.New("key not found")
	ErrDeleted  = errors.New("key deleted")
)

type indexEntry[K cmp.Ordered] struct {
	Key    K
	Offset int64 // byte offset in the SSTable file
}

type SSTable[K cmp.Ordered, V any] struct {
	path  string
	index []indexEntry[K]
	bloom *BloomFilter
}

type Pair[K cmp.Ordered, V any] struct {
	Key     K
	Value   V
	Deleted bool
}

func writeSSTable[K cmp.Ordered, V any](memtable *MemTable[K, V], path string) (*SSTable[K, V], error) {
	file, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	pairs := make([]Pair[K, V], 0, len(memtable.data))
	for k, entry := range memtable.data {
		pairs = append(pairs, Pair[K, V]{Key: k, Value: entry.value, Deleted: entry.deleted})
	}

	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].Key < pairs[j].Key
	})

	var index []indexEntry[K]
	bloom := newBloomFilter()
	var offset int64
	var lenBuf [4]byte

	for i, pair := range pairs {
		bloom.Add(pair.Key)
		if i%indexInterval == 0 {
			index = append(index, indexEntry[K]{Key: pair.Key, Offset: offset})
		}

		// prefix each gob record with its 4-byte length so Seek lands on clean boundaries
		var buf bytes.Buffer
		if err := gob.NewEncoder(&buf).Encode(pair); err != nil {
			return nil, err
		}
		data := buf.Bytes()
		binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(data)))

		if _, err := file.Write(lenBuf[:]); err != nil {
			return nil, err
		}
		if _, err := file.Write(data); err != nil {
			return nil, err
		}
		offset += int64(4 + len(data))
	}

	return &SSTable[K, V]{path: path, index: index, bloom: bloom}, nil
}

func readPair[K cmp.Ordered, V any](file *os.File) (Pair[K, V], error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(file, lenBuf[:]); err != nil {
		return Pair[K, V]{}, err
	}
	size := binary.LittleEndian.Uint32(lenBuf[:])
	data := make([]byte, size)
	if _, err := io.ReadFull(file, data); err != nil {
		return Pair[K, V]{}, err
	}
	var pair Pair[K, V]
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&pair); err != nil {
		return Pair[K, V]{}, err
	}
	return pair, nil
}

func (s *SSTable[K, V]) Get(key K) (V, error) {
	// skip disk I/O if Bloom filter says the key is definitely absent
	if s.bloom != nil && !s.bloom.MightContain(key) {
		var zero V
		return zero, ErrNotFound
	}

	file, err := os.Open(s.path)
	if err != nil {
		var zero V
		return zero, err
	}
	defer file.Close()

	if len(s.index) > 0 {
		// Binary search for the largest indexed key <= key.
		idx := sort.Search(len(s.index), func(i int) bool {
			return s.index[i].Key > key
		}) - 1
		if idx < 0 {
			var zero V
			return zero, ErrNotFound
		}
		if _, err := file.Seek(s.index[idx].Offset, io.SeekStart); err != nil {
			var zero V
			return zero, err
		}
	}

	for {
		pair, err := readPair[K, V](file)
		if err != nil {
			if err == io.EOF {
				break
			}
			var zero V
			return zero, err
		}

		if pair.Key == key {
			if pair.Deleted {
				var zero V
				return zero, ErrDeleted
			}
			return pair.Value, nil
		}

		if pair.Key > key {
			var zero V
			return zero, ErrNotFound
		}
	}

	var zero V
	return zero, ErrNotFound
}
