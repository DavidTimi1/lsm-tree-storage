package main

import (
	"bufio"
	"cmp"
	"os"
	"strings"
)

type Manifest struct {
	path string
}

func OpenManifest(path string) (*Manifest, []string, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0644)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()

	var paths []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			paths = append(paths, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, err
	}
	return &Manifest{path: path}, paths, nil
}

func (m *Manifest) Save(paths []string) error {
	tmpPath := m.path + ".tmp"
	file, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if _, err := file.WriteString(p + "\n"); err != nil {
			file.Close()
			return err
		}
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, m.path)
}

func loadSSTables[K cmp.Ordered, V any](paths []string) []*SSTable[K, V] {
	sstables := make([]*SSTable[K, V], 0, len(paths))
	for _, p := range paths {
		sstables = append(sstables, &SSTable[K, V]{path: p})
	}
	return sstables
}

