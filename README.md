# LSM-Tree Storage Engine in Go

A Log-Structured Merge-Tree (LSM-Tree) storage engine built from scratch in Go, following the [freeCodeCamp LSM-Tree Handbook](https://www.freecodecamp.org/news/build-an-lsm-tree-storage-engine-from-scratch-handbook/) and guided by the `socratic-tutor` skill.

## Features
- **SkipList MemTable** (`skiplist.go`) — $O(\log N)$ in-memory writes/reads with $O(N)$ sorted flushes
- **SSTables** (`sst.go`) — length-prefixed `gob` records, in-memory **Sparse Index** (`file.Seek`), and **Bloom Filter** (FNV-1a double hashing)
- **Write-Ahead Log** (`wal.go`) — `fsync` durability, **CRC32** checksums, and corrupt-tail truncation on recovery
- **Manifest & Leveled Compaction** (`manifest.go`, `main.go`) — atomic `.tmp` + `os.Rename` manifest updates and multi-level compaction with safe tombstone removal

## Run & Test
```bash
go run main.go sst.go wal.go manifest.go skiplist.go
go test -v main.go sst.go wal.go manifest.go skiplist.go lsm_test.go
```

## Final Skill Map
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
