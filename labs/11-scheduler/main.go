// 使用最小堆管理下一次执行时间，繁忙时跳过本次触发。
package main

import (
	"container/heap"
	"context"
	"fmt"
	"sync"
	"time"
)

type Job struct {
	Name     string
	Interval time.Duration
	Run      func(context.Context) error
}
type scheduled struct {
	job     Job
	next    time.Time
	running bool
}
type queue []*scheduled

func (q queue) Len() int           { return len(q) }
func (q queue) Less(i, j int) bool { return q[i].next.Before(q[j].next) }
func (q queue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(v any)        { *q = append(*q, v.(*scheduled)) }
func (q *queue) Pop() any {
	old := *q
	n := len(old)
	v := old[n-1]
	old[n-1] = nil
	*q = old[:n-1]
	return v
}

type result struct {
	item *scheduled
	err  error
}

// Run 的任务表启动后不变。任务必须响应 ctx，退出会等待所有运行中任务。
// onError 在调度循环中执行，应尽快返回。每个任务不重叠执行。
func Run(ctx context.Context, jobs []Job, workers int, onError func(string, error)) error {
	if workers <= 0 {
		return fmt.Errorf("并发数必须大于零")
	}
	q := queue{}
	names := make(map[string]bool)
	now := time.Now()
	for _, job := range jobs {
		if job.Name == "" || job.Interval <= 0 || job.Run == nil || names[job.Name] {
			return fmt.Errorf("无效或重复任务 %q", job.Name)
		}
		names[job.Name] = true
		heap.Push(&q, &scheduled{job: job, next: now.Add(job.Interval)})
	}
	done := make(chan result, workers)
	var wg sync.WaitGroup
	defer wg.Wait()
	active := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var timer *time.Timer
		var tick <-chan time.Time
		if len(q) > 0 {
			timer = time.NewTimer(time.Until(q[0].next))
			tick = timer.C
		}
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return ctx.Err()
		case result := <-done:
			if timer != nil {
				timer.Stop()
			}
			active--
			result.item.running = false
			if result.err != nil && onError != nil {
				onError(result.item.job.Name, result.err)
			}
		case now := <-tick:
			item := heap.Pop(&q).(*scheduled)
			// 从本轮实际时间计算，避免停顿后的集中补发。
			item.next = now.Add(item.job.Interval)
			heap.Push(&q, item)
			if item.running || active >= workers {
				continue
			}
			item.running = true
			active++
			wg.Add(1)
			go func(item *scheduled) {
				defer wg.Done()
				var err error
				func() {
					defer func() {
						if p := recover(); p != nil {
							err = fmt.Errorf("任务 panic %v", p)
						}
					}()
					err = item.job.Run(ctx)
				}()
				done <- result{item, err}
			}(item)
		}
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	count := 0
	err := Run(ctx, []Job{{Name: "heartbeat", Interval: 10 * time.Millisecond, Run: func(context.Context) error {
		count++
		fmt.Println("心跳", count)
		if count == 3 {
			cancel()
		}
		return nil
	}}}, 2, func(name string, err error) { fmt.Println(name, err) })
	fmt.Println("调度停止", err)
}
