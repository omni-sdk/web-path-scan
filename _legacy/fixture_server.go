// Package main 本地集成测试用 HTTP 服务器（fixture）
// 启动：go run ./tests/fixtures [addr]，默认 127.0.0.1:18080
package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	addr := "127.0.0.1:18080"
	if len(os.Args) > 1 {
		addr = os.Args[1]
	}

	mux := http.NewServeMux()

	writeHTML := func(w http.ResponseWriter, body string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, body)
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		writeHTML(w, `<html><title>Root Page</title>
<a href="/a">A</a>
<a href="/redir">R</a>
<a href="/soft404">S</a>
<a href="/needle">N</a>
<img src="/img.png">
<a href="#frag">skip</a>
<a href="javascript:void(0)">skip</a>
</html>`)
	})

	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, "<html><title>Page A</title>body-a</html>")
	})

	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/target")
		w.WriteHeader(http.StatusFound) // 302
	})

	mux.HandleFunc("/target", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, "<html><title>Target Page</title>body-target</html>")
	})

	mux.HandleFunc("/soft404", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, "NOT FOUND PAGE") // 固定长度 14，状态 200
	})

	mux.HandleFunc("/needle", func(w http.ResponseWriter, r *http.Request) {
		writeHTML(w, "<html><title>Needle</title>SECRET_NEEDLE</html>")
	})

	mux.HandleFunc("/headers", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"ua":%q}`, r.UserAgent())
	})

	mux.HandleFunc("/post", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(http.StatusMethodNotAllowed) // 405
			return
		}
		writeHTML(w, "<html><title>Posted</title>ok</html>")
	})

	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("\x89PNG\r\n\x1a\n"))
	})

	fmt.Fprintf(os.Stderr, "fixture server listening on http://%s\n", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Fprintf(os.Stderr, "fixture server error: %v\n", err)
		os.Exit(1)
	}
}