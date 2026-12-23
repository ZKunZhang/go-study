package main

import (
	"fmt"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"io"
	"net/http"
	"net/http/httptest"
	"time"
)

func app() http.Handler {
	reg := prometheus.NewRegistry()
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "work_requests_total", Help: "Completed tasks by result."}, []string{"result"})
	latency := prometheus.NewHistogram(prometheus.HistogramOpts{Name: "work_duration_seconds", Help: "Task duration.", Buckets: []float64{0.001, 0.01, 0.1, 1}})
	reg.MustRegister(requests, latency)
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	mux.HandleFunc("/work", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() { latency.Observe(time.Since(start).Seconds()) }()
		// 标签限定为两个值，避免按用户输入生成大量时间序列。
		if r.URL.Query().Get("item") == "" {
			requests.WithLabelValues("invalid").Inc()
			http.Error(w, "缺少 item", 400)
			return
		}
		requests.WithLabelValues("ok").Inc()
		w.WriteHeader(204)
	})
	return mux
}
func main() {
	s := httptest.NewServer(app())
	defer s.Close()
	for _, path := range []string{"/work?item=demo", "/work", "/metrics"} {
		r, err := s.Client().Get(s.URL + path)
		if err != nil {
			panic(err)
		}
		data, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil {
			panic(err)
		}
		if path == "/metrics" {
			fmt.Print(string(data))
		}
	}
}
