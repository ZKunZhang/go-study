// TTL 缓存使用读写锁，过期时间以写入时为准。
package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type entry[V any] struct {
	value   V
	expires time.Time
}
type Cache[K comparable, V any] struct {
	mu    sync.RWMutex
	items map[K]entry[V]
	now   func() time.Time
}

func NewCache[K comparable, V any]() *Cache[K, V] {
	return &Cache[K, V]{items: make(map[K]entry[V]), now: time.Now}
}

func (c *Cache[K, V]) Set(key K, value V, ttl time.Duration) error {
	if ttl <= 0 {
		return fmt.Errorf("TTL 必须大于零")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[key] = entry[V]{value, c.now().Add(ttl)}
	return nil
}

func (c *Cache[K, V]) Get(key K) (V, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.items[key]
	if ok && c.now().Before(e.expires) {
		return e.value, true
	}
	var zero V
	return zero, false
}

func (c *Cache[K, V]) Delete(key K) { c.mu.Lock(); defer c.mu.Unlock(); delete(c.items, key) }
func (c *Cache[K, V]) Sweep() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	now, removed := c.now(), 0
	for key, e := range c.items {
		if !now.Before(e.expires) {
			delete(c.items, key)
			removed++
		}
	}
	return removed
}

// 调用方管理清理协程的取消与等待，避免隐藏的后台协程。
func (c *Cache[K, V]) Run(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		return fmt.Errorf("清理间隔必须大于零")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			c.Sweep()
		}
	}
}

func main() {
	c := NewCache[string, string]()
	if err := c.Set("language", "Go", time.Minute); err != nil {
		panic(err)
	}
	value, ok := c.Get("language")
	fmt.Println(value, ok)
	c.Delete("language")
	_, ok = c.Get("language")
	fmt.Println("删除后命中", ok)
}
