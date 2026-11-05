// http_probe.go - HTTP 探测引擎
// 日期：2026-07-30
// 版本：1.1.1
package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
)

type HTTPProber struct {
	client    *http.Client
	method    string
	userAgent string
}

func NewHTTPProber(cfg Config) *HTTPProber {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.SkipVerify},
	}
	client := &http.Client{
		Timeout:   cfg.Timeout,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // 不跟随重定向
		},
	}
	return &HTTPProber{
		client:    client,
		method:    cfg.Method,
		userAgent: cfg.UserAgent,
	}
}

func (p *HTTPProber) Probe(target string, path string) int {
	url := target + path
	req, err := http.NewRequest(p.method, url, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[DEBUG] Failed to create request for %s: %v\n", url, err)
		return 0
	}
	if p.userAgent != "" {
		req.Header.Set("User-Agent", p.userAgent)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[DEBUG] Request failed for %s: %v\n", url, err)
		return 0
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func (p *HTTPProber) ProbeWithBody(target string, path string) (int, string) {
	url := target + path
	req, err := http.NewRequest(p.method, url, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[DEBUG] Request create failed for %s: %v\n", url, err)
		return 0, ""
	}
	if p.userAgent != "" {
		req.Header.Set("User-Agent", p.userAgent)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[DEBUG] Request failed for %s: %v\n", url, err)
		return 0, ""
	}
	defer resp.Body.Close()

	fmt.Fprintf(os.Stderr, "[DEBUG] %s -> %d\n", url, resp.StatusCode)

	// 只读取 HTML 内容的前 1MB
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		fmt.Fprintf(os.Stderr, "[DEBUG] Read body failed for %s: %v\n", url, err)
		return resp.StatusCode, ""
	}
	// 提取的路径数量
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		subPaths := extractPaths(string(bodyBytes))
		fmt.Fprintf(os.Stderr, "[DEBUG] Extracted %d sub-paths from %s\n", len(subPaths), url)
	}
	return resp.StatusCode, string(bodyBytes)
}
