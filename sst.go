package main

import (
	"cmp"
	"encoding/gob"
	"errors"
	"io"
	"os"
	"sort"
)

var (
	ErrNotFound = errors.New("key not found")
	ErrDeleted  = errors.New("key deleted")
)

type SSTable[K cmp.Ordered, V any] struct {
	path string
}

type Pair[K cmp.Ordered, V any] struct {
	Key   K
	Value V
}

func writeSSTable[K cmp.Ordered, V any](memtable *MemTable[K, V], path string) (*SSTable[K, V], error) {
    file, err := os.Create(path)
    if err != nil {
        return nil, err
    }
    defer file.Close()

    pairs := make([]Pair[K, V], 0, len(memtable.data))
    for k, v := range memtable.data {
        pairs = append(pairs, Pair[K, V]{Key: k, Value: v})
    }

    sort.Slice(pairs, func(i, j int) bool {
        return pairs[i].Key < pairs[j].Key
    })

    encoder := gob.NewEncoder(file)
    for _, pair := range pairs {
        if err := encoder.Encode(pair); err != nil {
            return nil, err
        }
    }

    return &SSTable[K, V]{path: path}, nil
}


func (s *SSTable[K, V]) Get(key K) (V, error) {
    file, err := os.Open(s.path)
    if err != nil {
        var zero V
        return zero, err
    }
    defer file.Close()

    decoder := gob.NewDecoder(file)

    for {
        var pair Pair[K, V]
        if err := decoder.Decode(&pair); err != nil {
            if err == io.EOF {
                break
            }
            var zero V
            return zero, err
        }

        if pair.Key == key {
            var zero V
            if any(pair.Value) == any(zero) {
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