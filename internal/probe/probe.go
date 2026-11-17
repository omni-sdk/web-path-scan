// Package probe 提供 HTTP 探测引擎
package probe

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"

	"web-path-scan/internal/config"
)

// Prober HTTP 探测器
type Prober struct {
	client    *http.Client
	method    string
	userAgent string
	verbose   bool
}

// Response 探测返回的完整信息
type Response struct {
	Code        int
	Body        string
	Length      int64
	Location    string
	ContentType string
}

var reTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// New 创建探测器
func New(cfg config.Config) *Prober {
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
	return &Prober{
		client:    client,
		method:    cfg.Method,
		userAgent: cfg.UserAgent,
		verbose:   cfg.Verbose,
	}
}

// Probe 仅探测状态码与元信息，不读取 body
func (p *Prober) Probe(target string, path string) (config.ScanResult, bool) {
	url := target + path
	req, err := http.NewRequest(p.method, url, nil)
	if err != nil {
		if p.verbose {
			fmt.Fprintf(os.Stderr, "[DEBUG] request create failed for %s: %v\n", url, err)
		}
		return config.ScanResult{}, false
	}
	if p.userAgent != "" {
		req.Header.Set("User-Agent", p.userAgent)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if p.verbose {
			fmt.Fprintf(os.Stderr, "[DEBUG] request failed for %s: %v\n", url, err)
		}
		return config.ScanResult{}, false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	if p.verbose {
		fmt.Fprintf(os.Stderr, "[DEBUG] %s -> %d\n", url, resp.StatusCode)
	}

	return config.ScanResult{
		Target:      target,
		Path:        path,
		StatusCode:  resp.StatusCode,
		Length:      resp.ContentLength,
		Location:    resp.Header.Get("Location"),
		ContentType: resp.Header.Get("Content-Type"),
	}, true
}

// ProbeFull 探测并读取 body（限 1MB），返回完整信息
func (p *Prober) ProbeFull(target string, path string) (Response, bool) {
	url := target + path
	req, err := http.NewRequest(p.method, url, nil)
	if err != nil {
		if p.verbose {
			fmt.Fprintf(os.Stderr, "[DEBUG] request create failed for %s: %v\n", url, err)
		}
		return Response{}, false
	}
	if p.userAgent != "" {
		req.Header.Set("User-Agent", p.userAgent)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if p.verbose {
			fmt.Fprintf(os.Stderr, "[DEBUG] request failed for %s: %v\n", url, err)
		}
		return Response{}, false
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		if p.verbose {
			fmt.Fprintf(os.Stderr, "[DEBUG] read body failed for %s: %v\n", url, err)
		}
		return Response{
			Code:        resp.StatusCode,
			Location:    resp.Header.Get("Location"),
			ContentType: resp.Header.Get("Content-Type"),
		}, true
	}
	if p.verbose {
		fmt.Fprintf(os.Stderr, "[DEBUG] %s -> %d\n", url, resp.StatusCode)
	}
	return Response{
		Code:        resp.StatusCode,
		Body:        string(bodyBytes),
		Length:      int64(len(bodyBytes)),
		Location:    resp.Header.Get("Location"),
		ContentType: resp.Header.Get("Content-Type"),
	}, true
}

// ExtractTitle 提取页面标题
func ExtractTitle(body string) string {
	m := reTitle.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	t := strings.TrimSpace(m[1])
	t = strings.Join(strings.Fields(t), " ")
	if len(t) > 120 {
		t = t[:120]
	}
	return t
}