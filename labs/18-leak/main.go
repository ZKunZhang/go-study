package main

import (
	"bytes"
	"context"
	"fmt"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"time"
)

// 消费者提前退出后，裸发送会一直等。保留救援接收端以便演示后清理。
func blocked(out chan<- int) { out <- 42 }
func produce(ctx context.Context, out chan<- int) {
	select {
	case out <- 42:
	case <-ctx.Done():
	}
}
func snapshot() string {
	var b bytes.Buffer
	if err := pprof.Lookup("goroutine").WriteTo(&b, 2); err != nil {
		panic(err)
	}
	for _, stack := range strings.Split(b.String(), "\n\n") {
		if strings.Contains(stack, ".blocked(") {
			return stack
		}
	}
	return ""
}
func diagnose() string {
	out := make(chan int)
	var wg sync.WaitGroup
	wg.Add(1)
	ready := make(chan struct{})
	go func() { defer wg.Done(); close(ready); blocked(out) }()
	<-ready
	var stack string
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		runtime.Gosched()
		stack = snapshot()
		if strings.Contains(stack, "[chan send]") {
			break
		}
	}
	<-out
	wg.Wait()
	return stack
}
func main() {
	fmt.Println("无人接收时的调用栈", diagnose())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); produce(ctx, make(chan int)) }()
	cancel()
	<-done
	fmt.Println("修复后，取消即可退出")
}
