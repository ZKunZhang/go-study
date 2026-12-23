// 一个教学用 LSM 存储，包含内存表、不可变有序段、manifest 和合并。
// 单个目录只允许一个 Store 实例。Put 先写内存，Flush 或 Close 后才能重启读取。
// 尚未实现 WAL、目录 fsync 和后台合并，不保证断电恢复。
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

type Record struct {
	Key     string
	Value   string
	Deleted bool
}

type Store struct {
	mu       sync.RWMutex
	dir      string
	mem      map[string]Record
	names    []string
	segments [][]Record // 按从旧到新排列
	closed   bool
}

var ErrClosed = errors.New("store closed")

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, mem: make(map[string]Record)}
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &s.names); err != nil {
		return nil, err
	}
	for _, name := range s.names {
		if filepath.Base(name) != name || name == "." {
			return nil, errors.New("invalid segment name")
		}
		b, err = os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		var rows []Record
		if err = json.Unmarshal(b, &rows); err != nil {
			return nil, err
		}
		for i := 1; i < len(rows); i++ {
			if rows[i-1].Key >= rows[i].Key {
				return nil, errors.New("unsorted segment")
			}
		}
		s.segments = append(s.segments, rows)
	}
	return s, nil
}

func (s *Store) Put(key, value string) error { return s.write(Record{Key: key, Value: value}) }
func (s *Store) Delete(key string) error     { return s.write(Record{Key: key, Deleted: true}) }
func (s *Store) write(r Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	s.mem[r.Key] = r
	return nil
}

func (s *Store) Get(key string) (string, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return "", false, ErrClosed
	}
	if r, ok := s.mem[key]; ok {
		return r.Value, !r.Deleted, nil
	}
	for n := len(s.segments) - 1; n >= 0; n-- {
		rows := s.segments[n]
		i := sort.Search(len(rows), func(i int) bool { return rows[i].Key >= key })
		if i < len(rows) && rows[i].Key == key {
			return rows[i].Value, !rows[i].Deleted, nil
		}
	}
	return "", false, nil
}

// 临时文件写入完成后 rename 发布，避免读到半截 JSON。
func atomicJSON(dir, name string, v any) error {
	f, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = json.NewEncoder(f).Encode(v); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}

func sorted(rows map[string]Record) []Record {
	out := make([]Record, 0, len(rows))
	for _, r := range rows {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// manifest 是提交点，旧段在提交成功前始终保持可用。
func (s *Store) publish(rows []Record, compact bool) error {
	f, err := os.CreateTemp(s.dir, "segment-*.json")
	if err != nil {
		return err
	}
	name := filepath.Base(f.Name())
	if err = json.NewEncoder(f).Encode(rows); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return err
	}
	names := append(append([]string(nil), s.names...), name)
	if compact {
		names = []string{name}
	}
	if err = atomicJSON(s.dir, "manifest.json", names); err != nil {
		os.Remove(f.Name())
		return err
	}
	old := s.names
	if compact {
		s.segments = [][]Record{rows}
	} else {
		s.segments = append(s.segments, rows)
	}
	s.names = names
	clear(s.mem)
	if compact {
		for _, n := range old {
			_ = os.Remove(filepath.Join(s.dir, n))
		}
	}
	return nil
}

func (s *Store) flush() error {
	if len(s.mem) == 0 {
		return nil
	}
	return s.publish(sorted(s.mem), false)
}
func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	return s.flush()
}
func (s *Store) Compact() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	merged := make(map[string]Record)
	for _, rows := range s.segments {
		for _, r := range rows {
			merged[r.Key] = r
		}
	}
	for k, r := range s.mem {
		merged[k] = r
	}
	for k, r := range merged {
		if r.Deleted {
			delete(merged, k)
		}
	}
	return s.publish(sorted(merged), true)
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	if err := s.flush(); err != nil {
		return err
	}
	s.closed = true
	return nil
}

func run() error {
	dir, err := os.MkdirTemp("", "lsm-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	s, err := Open(dir)
	if err != nil {
		return err
	}
	if err = s.Put("go", "并发"); err != nil {
		return err
	}
	if err = s.Flush(); err != nil {
		return err
	}
	if err = s.Put("go", "后端"); err != nil {
		return err
	}
	if err = s.Compact(); err != nil {
		return err
	}
	if err = s.Close(); err != nil {
		return err
	}
	s, err = Open(dir)
	if err != nil {
		return err
	}
	defer s.Close()
	v, ok, err := s.Get("go")
	fmt.Println("重启后", v, ok)
	return err
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
