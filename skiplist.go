package main

import (
	"cmp"
	"math/rand"
)

const (
	maxLevel    = 16
	probability = 0.5
)

type skipNode[K cmp.Ordered, V any] struct {
	key     K
	value   V
	deleted bool
	forward []*skipNode[K, V]
}

// SkipList keeps keys sorted in memory with O(log N) Put/Get/Delete.
type SkipList[K cmp.Ordered, V any] struct {
	head  *skipNode[K, V]
	level int
	size  int
}

func NewSkipList[K cmp.Ordered, V any]() *SkipList[K, V] {
	return &SkipList[K, V]{
		head:  &skipNode[K, V]{forward: make([]*skipNode[K, V], maxLevel)},
		level: 1,
	}
}

func randomLevel() int {
	lvl := 1
	for lvl < maxLevel && rand.Float64() < probability {
		lvl++
	}
	return lvl
}

func (s *SkipList[K, V]) Put(key K, value V, deleted bool) {
	update := make([]*skipNode[K, V], maxLevel)
	curr := s.head

	for i := s.level - 1; i >= 0; i-- {
		for curr.forward[i] != nil && curr.forward[i].key < key {
			curr = curr.forward[i]
		}
		update[i] = curr
	}

	curr = curr.forward[0]
	if curr != nil && curr.key == key {
		curr.value = value
		curr.deleted = deleted
		return
	}

	newLvl := randomLevel()
	if newLvl > s.level {
		for i := s.level; i < newLvl; i++ {
			update[i] = s.head
		}
		s.level = newLvl
	}

	node := &skipNode[K, V]{
		key:     key,
		value:   value,
		deleted: deleted,
		forward: make([]*skipNode[K, V], newLvl),
	}
	for i := 0; i < newLvl; i++ {
		node.forward[i] = update[i].forward[i]
		update[i].forward[i] = node
	}
	s.size++
}

func (s *SkipList[K, V]) Get(key K) (V, bool, bool) {
	curr := s.head
	for i := s.level - 1; i >= 0; i-- {
		for curr.forward[i] != nil && curr.forward[i].key < key {
			curr = curr.forward[i]
		}
	}
	curr = curr.forward[0]
	if curr != nil && curr.key == key {
		return curr.value, curr.deleted, true
	}
	var zero V
	return zero, false, false
}

// Entries returns all pairs in sorted key order in O(N) time.
func (s *SkipList[K, V]) Entries() []Pair[K, V] {
	pairs := make([]Pair[K, V], 0, s.size)
	for curr := s.head.forward[0]; curr != nil; curr = curr.forward[0] {
		pairs = append(pairs, Pair[K, V]{
			Key:     curr.key,
			Value:   curr.value,
			Deleted: curr.deleted,
		})
	}
	return pairs
}

func (s *SkipList[K, V]) Len() int {
	return s.size
}

