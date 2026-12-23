package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestTTL(t *testing.T) {
	c := NewCache[string, int]()
	now := time.Unix(100, 0)
	c.now = func() time.Time { return now }
	if err := c.Set("a", 7, time.Second); err != nil {
		t.Fatal(err)
	}
	if v, ok := c.Get("a"); !ok || v != 7 {
		t.Fatal(v, ok)
	}
	now = now.Add(time.Second)
	if _, ok := c.Get("a"); ok {
		t.Fatal("到期仍命中")
	}
	if c.Sweep() != 1 {
		t.Fatal("未清理")
	}
	if c.Set("a", 1, 0) == nil {
		t.Fatal("接受无效 TTL")
	}
	c.Set("a", 2, time.Second)
	c.Delete("a")
	if _, ok := c.Get("a"); ok {
		t.Fatal("删除失败")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Run(ctx, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if c.Run(ctx, 0) == nil {
		t.Fatal("接受无效间隔")
	}
}

func TestConcurrentCache(t *testing.T) {
	c := NewCache[int, int]()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(key int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				c.Set(key, j, time.Minute)
				c.Get(key)
				c.Sweep()
				c.Delete(key)
			}
		}(i)
	}
	wg.Wait()
}

func BenchmarkCacheParallel(b *testing.B) {
	c := NewCache[int, int]()
	c.Set(1, 42, time.Hour)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c.Get(1)
		}
	})
}
