package api

import (
	"context"
	"net/http"
	"strings"
)

type ctxParamsKeyType struct{}

var ctxParamsKey = ctxParamsKeyType{}

type routeEntry struct {
	method   string
	segments []string
	prefix   bool
	handler  http.HandlerFunc
}

type methodRouter struct {
	routes   []routeEntry
	fallback http.HandlerFunc
}

func newMethodRouter() *methodRouter {
	return &methodRouter{}
}

func (mr *methodRouter) HandleFunc(pattern string, fn http.HandlerFunc) {
	parts := strings.SplitN(strings.TrimSpace(pattern), " ", 2)
	if len(parts) != 2 {
		return
	}
	method := strings.ToUpper(strings.TrimSpace(parts[0]))
	p := strings.TrimSpace(parts[1])
	if p == "/" {
		mr.fallback = fn
		return
	}
	trimmed := strings.Trim(p, "/")
	var segs []string
	if trimmed != "" {
		segs = strings.Split(trimmed, "/")
	}
	mr.routes = append(mr.routes, routeEntry{
		method:   method,
		segments: segs,
		handler:  fn,
	})
}

func (mr *methodRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.Trim(r.URL.Path, "/")
	var reqSegs []string
	if trimmed != "" {
		reqSegs = strings.Split(trimmed, "/")
	}

	var best *routeEntry
	var bestParams map[string]string
	bestLiterals := -1

	for i := range mr.routes {
		rt := &mr.routes[i]
		if rt.method != r.Method && !(rt.method == "GET" && r.Method == http.MethodHead) {
			continue
		}
		if len(rt.segments) != len(reqSegs) {
			continue
		}
		var params map[string]string
		literals := 0
		matched := true
		for j, seg := range rt.segments {
			if len(seg) >= 2 && seg[0] == '{' && seg[len(seg)-1] == '}' {
				if params == nil {
					params = make(map[string]string)
				}
				params[seg[1:len(seg)-1]] = reqSegs[j]
			} else if seg == reqSegs[j] {
				literals++
			} else {
				matched = false
				break
			}
		}
		if matched && literals > bestLiterals {
			best = rt
			bestParams = params
			bestLiterals = literals
		}
	}

	if best != nil {
		if len(bestParams) > 0 {
			r = r.WithContext(context.WithValue(r.Context(), ctxParamsKey, bestParams))
		}
		best.handler(w, r)
		return
	}

	if mr.fallback != nil && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		mr.fallback(w, r)
		return
	}
	http.NotFound(w, r)
}

func pathParam(r *http.Request, name string) string {
	if m, ok := r.Context().Value(ctxParamsKey).(map[string]string); ok {
		return m[name]
	}
	return ""
}
