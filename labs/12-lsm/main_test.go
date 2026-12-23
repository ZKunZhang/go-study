package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestPersistenceAndCompaction(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{{"a", "old"}, {"b", "keep"}} {
		if err := s.Put(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("a", "new"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("b"); err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := s.Compact(); err != nil {
		t.Fatal(err)
	}
	if len(s.names) != 1 {
		t.Fatal("expected single segment")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("x", "y"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v, ok, err := s.Get("a")
	if err != nil || !ok || v != "new" {
		t.Fatalf("%q %v %v", v, ok, err)
	}
	_, ok, err = s.Get("b")
	if err != nil || ok {
		t.Fatalf("deleted key returned %v %v", ok, err)
	}
}
func TestCorruption(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("corruption accepted")
	}
}
func TestConcurrent(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if err := s.Put("a", "v"); err != nil {
					t.Error(err)
				}
				if _, _, err := s.Get("a"); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
}

func TestFailedFlushRetainsMemory(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("pending", "value"); err != nil {
		t.Fatal(err)
	}
	// 目录不能被 manifest 文件替换，制造真正的提交失败。
	manifest := filepath.Join(dir, "manifest.json")
	if err := os.Mkdir(manifest, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(); err == nil {
		t.Fatal("expected manifest failure")
	}
	v, ok, err := s.Get("pending")
	if err != nil || !ok || v != "value" {
		t.Fatalf("pending write lost %q %v %v", v, ok, err)
	}
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v, ok, err = s.Get("pending")
	if err != nil || !ok || v != "value" {
		t.Fatalf("retry lost write %q %v %v", v, ok, err)
	}
}
