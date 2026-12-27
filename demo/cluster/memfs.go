package cluster

import (
	"os"
	"sort"

	"github.com/yuvi1-1/raftkv/wal"
)

// memFS is an in-memory wal.FS. A crash drops every byte that was not synced,
// so a restarted server recovers only what it had made durable.
type memFS struct{ files map[string]*memFile }

type memFile struct {
	data   []byte
	synced int
}

func newMemFS() *memFS { return &memFS{files: map[string]*memFile{}} }

type handle struct{ f *memFile }

func (h handle) Write(p []byte) (int, error) { h.f.data = append(h.f.data, p...); return len(p), nil }
func (h handle) Sync() error                 { h.f.synced = len(h.f.data); return nil }
func (h handle) Close() error                { return nil }

func (m *memFS) Create(name string) (wal.File, error) {
	f := &memFile{}
	m.files[name] = f
	return handle{f}, nil
}

func (m *memFS) ReadFile(name string) ([]byte, error) {
	f, ok := m.files[name]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), f.data...), nil
}

func (m *memFS) Rename(from, to string) error {
	f, ok := m.files[from]
	if !ok {
		return os.ErrNotExist
	}
	delete(m.files, from)
	m.files[to] = f
	return nil
}

func (m *memFS) Remove(name string) error { delete(m.files, name); return nil }

func (m *memFS) List() ([]string, error) {
	names := make([]string, 0, len(m.files))
	for n := range m.files {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

func (m *memFS) SyncDir() error { return nil }

func (m *memFS) crash() {
	for _, f := range m.files {
		f.data = f.data[:f.synced]
	}
}
