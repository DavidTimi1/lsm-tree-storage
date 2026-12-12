# LSM-Tree Storage Engine in Go

![Status](https://img.shields.io/badge/Status-Completed-brightgreen)
![Go](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&logoColor=white)
![Topic](https://img.shields.io/badge/Topic-LSM--Tree%20Storage%20Engine-blue)
![Testing](https://img.shields.io/badge/Testing-go%20test-success)
![Learning Method](https://img.shields.io/badge/Learning%20Method-Socratic%20Tutor-purple)

## Overview

A Log-Structured Merge-Tree (LSM-Tree) key-value storage engine built from scratch in Go, following the [freeCodeCamp LSM-Tree Handbook](https://www.freecodecamp.org/news/build-an-lsm-tree-storage-engine-from-scratch-handbook/) to master Go fundamentals and distributed storage systems design.


## Running Tests

```bash
go test -v main.go sst.go wal.go manifest.go skiplist.go lsm_test.go
```

> **Learning Methodology:** Guided by the `socratic-tutor` skill—building mastery through diagnostic placement, Socratic questioning, edge-case probing, and hands-on implementation.

## Current Mastery Scoresheet

```text
Topic: LSM-Tree in Go                   overall: ██████████ 100%
-----------------------------------------------------------------
Go Basics & Pointers  [██████████]  5/5  * mastery
Go Generics & Types   [██████████]  5/5  * mastery
MemTable & Write Path [██████████]  5/5  * mastery
SSTable & Disk I/O    [██████████]  5/5  * mastery
WAL & Crash Recovery  [██████████]  5/5  * mastery
Manifest & Compaction [██████████]  5/5  * mastery
-----------------------------------------------------------------
```

## Implemented Architecture

- **SkipList MemTable ([skiplist.go](file:///home/devid/codes/golang/lsm-tree-storage/skiplist.go), [main.go](file:///home/devid/codes/golang/lsm-tree-storage/main.go))**: `SkipList[K cmp.Ordered, V any]` and `MemTable[K, V]` with $O(\log N)$ `Put`, `Get`, and `Delete` (using explicit `Deleted bool` tombstones), plus $O(N)$ sorted `Entries()` for zero-sort flushing.
- **SSTables, Sparse Index & Bloom Filter ([sst.go](file:///home/devid/codes/golang/lsm-tree-storage/sst.go))**: `SSTable[K, V]` and `Pair[K, V]` persisted as 4-byte length-prefixed `gob` records; `writeSSTable` builds an in-memory `indexEntry[K]` sparse index (`file.Seek` + `sort.Search`) and a `BloomFilter` using FNV-1a double hashing (`(h1 + i*h2) % m`) to skip disk I/O on absent keys.
- **Write-Ahead Log ([wal.go](file:///home/devid/codes/golang/lsm-tree-storage/wal.go))**: `WAL[K, V]` with `OpenWAL`, `Append` (`[4-byte length][4-byte CRC32][gob payload]` + `file.Sync()`), `Replay` (verifies CRC32 and calls `truncateTail` on incomplete/corrupt EOF artifacts), `Reset`, and `Close`.
- **Manifest & Leveled Compaction ([manifest.go](file:///home/devid/codes/golang/lsm-tree-storage/manifest.go), [main.go](file:///home/devid/codes/golang/lsm-tree-storage/main.go))**: `Manifest` with atomic `Save` (writes `.tmp`, `Sync()`, and `os.Rename`); `DB[K, V]` manages `levels [][]*SSTable[K, V]` (`Compact` / `compactLevel`), dropping tombstones only at the bottom-most level so older keys are never resurrected.
- **Unit Tests ([lsm_test.go](file:///home/devid/codes/golang/lsm-tree-storage/lsm_test.go))**: `TestPutGetDelete`, `TestFlushAndSparseIndex`, `TestWALRecovery`, `TestLeveledCompaction`, and `TestWALCorruptTailTruncation`.

## Fundamental Understanding: Study Questions

1. In `func (m *MemTable[K, V]) Put(...)`, what does the `*` pointer receiver do in Go, and what happens to non-reference struct fields (like `size int`) if you use a value receiver instead?
2. Why does an LSM-tree write incoming data to an in-memory `MemTable` and flush to immutable `SSTable` files rather than updating records in place on disk?
3. What happens if the server loses power while data is only in the `MemTable`, and what component solves that?
4. Why can't an LSM-tree delete a key directly from an `SSTable` on disk, and what problem do accumulating tombstones cause?
5. Why put `defer file.Close()` immediately after `os.Create(path)` instead of calling `file.Close()` once at the end of the function?
6. What happens at runtime if `writeSSTable` uses `any(pairs[i].Key).(string)` on a `DB[int, string]`?
7. How can you constrain `K` in Go (instead of `comparable`) so `<` works directly on `K` at compile time, and does `map[K]V` still compile with that constraint?
8. Why does an `SSTable` need its keys sorted on disk, and why can't you binary-search directly into a raw `gob`-encoded file?
9. Given a sparse index `["a": 0, "m": 512, "z": 1024]`, which byte offset do you `file.Seek` to for `Get("p")`, and when do you stop scanning?
10. When `DB` flushes multiple `MemTable`s into `db.sstables`, in what order should `DB.Get(key)` search `db.sstables`, and what must it do if it hits `ErrDeleted`?
11. In `DB.Put(key, value)`, which write must happen first—WAL or `MemTable`—and what happens if you reverse them and crash in between?
12. After `walFile.Write(entry)` returns `err == nil`, is the data guaranteed to survive a power loss 1ms later? What `*os.File` method is required?
13. When `MemTable` flushes to an `SSTable`, what should happen to the old WAL file, and why?
14. Why does an LSM-tree use a `Manifest` file to track active SSTables instead of calling `os.ReadDir`?
15. During compaction of SSTable #1 and #2, when is it actually safe to drop a `TOMBSTONE`, and what happens if you drop it while an older SSTable #0 still exists below?
16. Why is using `any(val) == any(zero)` to detect tombstones a bug for `DB[string, int]` when `Put("count", 0)` is called, and how do you fix it?
17. If `DB.Put` flushes `MemTable`, saves `manifest.db`, and crashes right before `wal.Reset()`, is replaying `wal.db` on restart safe? Why?
18. Why does a `BloomFilter` have zero false negatives yet can have false positives?
19. Why did `Manifest.Save` write to `manifest.db.tmp`, `Sync()`, and `os.Rename` instead of opening `manifest.db` with `O_TRUNC`?
20. What is the system design tradeoff of backing `MemTable` with a `map` versus a `SkipList`?
21. In `WAL.Replay`, what should happen when a CRC32 mismatch or `io.ErrUnexpectedEOF` is detected at the end of `wal.db`, and why is `Truncate(lastValidOffset)` safe?

