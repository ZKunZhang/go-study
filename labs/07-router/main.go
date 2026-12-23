// 轻量路由演示方法匹配、路径参数与中间件执行顺序。
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
)

type Middleware func(http.Handler) http.Handler
type route struct {
	method, path string
	handler      http.Handler
}
type Router struct {
	routes     []route
	middleware []Middleware
}
type paramsKey struct{}

func Param(r *http.Request, name string) string {
	p, _ := r.Context().Value(paramsKey{}).(map[string]string)
	return p[name]
}

// 注册在提供服务前完成，服务期间路由表只读。
func (r *Router) Handle(method, path string, handler http.Handler) error {
	if method == "" || !strings.HasPrefix(path, "/") || handler == nil {
		return fmt.Errorf("无效路由")
	}
	for _, old := range r.routes {
		if old.method == method && old.path == path {
			return fmt.Errorf("重复路由")
		}
	}
	r.routes = append(r.routes, route{method, path, handler})
	return nil
}

func match(pattern, path string) (map[string]string, bool) {
	a, b := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(a) != len(b) {
		return nil, false
	}
	p := make(map[string]string)
	for i := range a {
		if strings.HasPrefix(a[i], ":") && len(a[i]) > 1 && b[i] != "" {
			p[a[i][1:]] = b[i]
		} else if a[i] != b[i] {
			return nil, false
		}
	}
	return p, true
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		allowed := make([]string, 0)
		for _, route := range r.routes {
			params, ok := match(route.path, req.URL.Path)
			if !ok {
				continue
			}
			if route.method != req.Method {
				allowed = append(allowed, route.method)
				continue
			}
			route.handler.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), paramsKey{}, params)))
			return
		}
		if len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		http.NotFound(w, req)
	})
	for i := len(r.middleware) - 1; i >= 0; i-- {
		handler = r.middleware[i](handler)
	}
	handler.ServeHTTP(w, req)
}

func main() {
	r := &Router{middleware: []Middleware{func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("X-Lab", "router")
			next.ServeHTTP(w, req)
		})
	}}}
	if err := r.Handle(http.MethodGet, "/users/:name", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { fmt.Fprintf(w, "你好，%s", Param(req, "name")) })); err != nil {
		panic(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/users/gopher", nil))
	fmt.Println(w.Code, w.Body.String())
}
