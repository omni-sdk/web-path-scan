// http_probe.go - HTTP 探测引擎
// 支持 HTTP/HTTPS，可跳过 TLS 证书校验，自定义 User-Agent 和请求方法
// 日期：2026-07-29
// 版本：1.0.0
package main

import (
	"crypto/tls"
	"net/http"
)

// HTTPProber HTTP 探测器
type HTTPProber struct {
	client    *http.Client
	method    string
	userAgent string
}

// NewHTTPProber 创建 HTTP 探测器
func NewHTTPProber(cfg Config) *HTTPProber {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.SkipVerify},
	}
	client := &http.Client{
		Timeout:   cfg.Timeout,
		Transport: tr,
	}
	return &HTTPProber{
		client:    client,
		method:    cfg.Method,
		userAgent: cfg.UserAgent,
	}
}

// Probe 对指定目标+路径发起 HTTP 请求，返回状态码
// 返回 0 表示请求失败（超时、连接错误等）
func (p *HTTPProber) Probe(target string, path string) int {
	url := target + path
	req, err := http.NewRequest(p.method, url, nil)
	if err != nil {
		return 0
	}
	if p.userAgent != "" {
		req.Header.Set("User-Agent", p.userAgent)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	return resp.StatusCode
}