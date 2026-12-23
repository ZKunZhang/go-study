package main

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func TestSearch(t *testing.T) {
	idx := NewIndex()
	idx.Add("b", "GO go, 并发 后端")
	idx.Add("a", "Go 网络")
	for _, tc := range []struct {
		query string
		want  []string
	}{{"go", []string{"a", "b"}}, {"GO 并发", []string{"b"}}, {"missing", nil}, {"  !", nil}, {"go 不存在", nil}, {"go go", []string{"a", "b"}}} {
		if got := idx.Search(tc.query); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q got %v want %v", tc.query, got, tc.want)
		}
	}
	idx.Add("a", "Rust")
	if got := idx.Search("go"); !reflect.DeepEqual(got, []string{"b"}) {
		t.Fatal(got)
	}
	idx.Delete("b")
	idx.Delete("absent")
	if got := idx.Search("go"); len(got) != 0 {
		t.Fatal(got)
	}
}
func TestConcurrent(t *testing.T) {
	idx := NewIndex()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				idx.Add(id, "go test")
				idx.Search("go")
				idx.Delete(id)
			}
		}(fmt.Sprint(i))
	}
	wg.Wait()
}
func BenchmarkSearch(b *testing.B) {
	idx := NewIndex()
	for i := 0; i < 1000; i++ {
		idx.Add(fmt.Sprint(i), fmt.Sprintf("go backend topic%d", i%10))
	}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			idx.Search("go topic1")
		}
	})
}
