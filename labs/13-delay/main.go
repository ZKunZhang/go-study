// 单机内存延迟队列，用小顶堆按到期时间排序。
package main

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type Job struct {
	ID       string
	Due      time.Time
	sequence uint64
}
type jobs []Job

func (h jobs) Len() int { return len(h) }
func (h jobs) Less(i, j int) bool {
	if h[i].Due.Equal(h[j].Due) {
		return h[i].sequence < h[j].sequence
	}
	return h[i].Due.Before(h[j].Due)
}
func (h jobs) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *jobs) Push(v any)   { *h = append(*h, v.(Job)) }
func (h *jobs) Pop() any {
	old := *h
	n := len(old) - 1
	v := old[n]
	old[n] = Job{}
	*h = old[:n]
	return v
}

var ErrClosed = errors.New("queue closed")

type Queue struct {
	mu       sync.Mutex
	items    jobs
	changed  chan struct{}
	closed   bool
	sequence uint64
}

func NewQueue() *Queue { return &Queue{changed: make(chan struct{})} }

// 每次变化关闭旧通知通道，唤醒所有等待者重新检查堆顶。
func (q *Queue) signal() { close(q.changed); q.changed = make(chan struct{}) }
func (q *Queue) Push(id string, due time.Time) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrClosed
	}
	q.sequence++
	heap.Push(&q.items, Job{ID: id, Due: due, sequence: q.sequence})
	q.signal()
	return nil
}
func (q *Queue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.closed {
		q.closed = true
		q.items = nil
		q.signal()
	}
}
func (q *Queue) Pop(ctx context.Context) (Job, error) {
	for {
		q.mu.Lock()
		if err := ctx.Err(); err != nil {
			q.mu.Unlock()
			return Job{}, err
		}
		if q.closed {
			q.mu.Unlock()
			return Job{}, ErrClosed
		}
		changed := q.changed
		var timer *time.Timer
		var tick <-chan time.Time
		if len(q.items) > 0 {
			wait := time.Until(q.items[0].Due)
			if wait <= 0 {
				job := heap.Pop(&q.items).(Job)
				q.mu.Unlock()
				return job, nil
			}
			timer = time.NewTimer(wait)
			tick = timer.C
		}
		q.mu.Unlock()
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return Job{}, ctx.Err()
		case <-changed:
		case <-tick:
		}
		if timer != nil {
			timer.Stop()
		}
	}
}
func main() {
	q := NewQueue()
	defer q.Close()
	if err := q.Push("发送提醒", time.Now().Add(20*time.Millisecond)); err != nil {
		panic(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	job, err := q.Pop(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println("到期任务", job.ID)
}
