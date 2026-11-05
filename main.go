// main.go - web-path-scan Web路径扫描工具主入口
// 功能：支持字典模式或自动爬虫模式，发现目标Web路径
// 日期：2026-07-30
// 版本：1.1.0
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	targetStr := flag.String("targets", "", "目标地址，多个使用逗号分隔")
	filePath := flag.String("file", "", "加载目标列表文件")
	wordlist := flag.String("wordlist", "", "路径字典文件路径（留空则使用自动爬虫模式）")
	method := flag.String("method", "GET", "HTTP请求方法")
	ua := flag.String("ua", "", "自定义User-Agent")
	skipVerify := flag.Bool("skip-verify", false, "跳过TLS证书校验")
	statusCodeStr := flag.String("status-code", "200,201,301,302,401,403,500", "有效状态码列表，逗号分隔")
	timeoutMs := flag.Int("timeout", 3000, "HTTP请求超时(ms)")
	concurrency := flag.Int("concurrency", 20, "并发协程数量（最大100）")
	delayMs := flag.Int("delay", 0, "请求间隔毫秒数")
	outFile := flag.String("outfile", "", "探测结果写入本地文件")
	crawlDepth := flag.Int("crawl-depth", 3, "爬虫最大深度（仅自动模式）")
	flag.Parse()

	targets, err := ParseTargets(*targetStr, *filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	statusCodes := parseStatusCodes(*statusCodeStr)
	workers := *concurrency
	if workers < 1 {
		workers = 1
	}
	if workers > 100 {
		workers = 100
	}

	cfg := Config{
		Targets:     targets,
		Wordlist:    *wordlist,
		Method:      strings.ToUpper(*method),
		UserAgent:   *ua,
		SkipVerify:  *skipVerify,
		StatusCode:  statusCodes,
		Timeout:     time.Duration(*timeoutMs) * time.Millisecond,
		Concurrency: workers,
		Delay:       time.Duration(*delayMs) * time.Millisecond,
		OutFile:     *outFile,
		CrawlDepth:  *crawlDepth,
	}

	LogInfo("Starting web-path-scan: targets=%d, method=%s, workers=%d, timeout=%s",
		len(cfg.Targets), cfg.Method, cfg.Concurrency, cfg.Timeout)

	prober := NewHTTPProber(cfg)
	writer := NewOutputWriter(cfg.OutFile)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		LogInfo("Received interrupt signal, flushing results...")
		writer.Close()
		os.Exit(0)
	}()

	if *wordlist != "" {
		paths, err := loadWordlist(*wordlist)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: failed to load wordlist %s: %v\n", *wordlist, err)
			os.Exit(1)
		}
		LogInfo("Loaded %d paths from wordlist", len(paths))
		runDictScan(cfg, prober, writer, paths)
	} else {
		LogInfo("Auto-crawl mode, max depth: %d", cfg.CrawlDepth)
		runCrawlScan(cfg, prober, writer)
	}

	writer.Close()
	LogInfo("Scan completed")
}

func runDictScan(cfg Config, prober *HTTPProber, writer *OutputWriter, paths []string) {
	type job struct {
		target string
		path   string
	}
	jobs := make(chan job, cfg.Concurrency*4)
	var wg sync.WaitGroup
	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				code := prober.Probe(j.target, j.path)
				if isStatusCodeMatch(code, cfg.StatusCode) {
					writer.WriteResult(j.target, j.path, code)
				}
				if cfg.Delay > 0 {
					time.Sleep(cfg.Delay)
				}
			}
		}()
	}
	for _, target := range cfg.Targets {
		for _, path := range paths {
			jobs <- job{target: target, path: path}
		}
	}
	close(jobs)
	wg.Wait()
}

func runCrawlScan(cfg Config, prober *HTTPProber, writer *OutputWriter) {
	for _, target := range cfg.Targets {
		LogInfo("Crawling %s ...", target)
		visited := make(map[string]bool)
		crawl(target, "/", cfg, prober, writer, visited, 0)
	}
}

func crawl(target, path string, cfg Config, prober *HTTPProber, writer *OutputWriter, visited map[string]bool, depth int) {
	if depth > cfg.CrawlDepth {
		return
	}
	key := target + path
	if visited[key] {
		return
	}
	visited[key] = true

	code, body := prober.ProbeWithBody(target, path)
	if code == 0 {
		return
	}
	if isStatusCodeMatch(code, cfg.StatusCode) {
		writer.WriteResult(target, path, code)
	}
	if code >= 200 && code < 300 && depth < cfg.CrawlDepth {
		subPaths := extractPaths(body)
		for _, subPath := range subPaths {
			normalized := normalizePath(path, subPath)
			if normalized != "" {
				crawl(target, normalized, cfg, prober, writer, visited, depth+1)
			}
		}
	}
	if cfg.Delay > 0 {
		time.Sleep(cfg.Delay)
	}
}

func extractPaths(html string) []string {
	var paths []string
	seen := make(map[string]bool)
	reHref := regexp.MustCompile(`(?i)href\s*=\s*["']([^"']+)["']`)
	matches := reHref.FindAllStringSubmatch(html, -1)
	for _, m := range matches {
		if len(m) > 1 {
			p := strings.TrimSpace(m[1])
			if p != "" && !strings.HasPrefix(p, "#") && !strings.HasPrefix(p, "javascript:") {
				if !seen[p] {
					seen[p] = true
					paths = append(paths, p)
				}
			}
		}
	}
	reSrc := regexp.MustCompile(`(?i)src\s*=\s*["']([^"']+)["']`)
	matches2 := reSrc.FindAllStringSubmatch(html, -1)
	for _, m := range matches2 {
		if len(m) > 1 {
			p := strings.TrimSpace(m[1])
			if p != "" && !strings.HasPrefix(p, "javascript:") {
				if !seen[p] {
					seen[p] = true
					paths = append(paths, p)
				}
			}
		}
	}
	return paths
}

func normalizePath(currentPath, newPath string) string {
	if strings.HasPrefix(newPath, "http://") || strings.HasPrefix(newPath, "https://") {
		return ""
	}
	if strings.HasPrefix(newPath, "mailto:") {
		return ""
	}
	if strings.HasPrefix(newPath, "#") {
		return ""
	}
	if strings.HasPrefix(newPath, "/") {
		return newPath
	}
	dir := currentPath
	if !strings.HasSuffix(dir, "/") {
		lastSlash := strings.LastIndex(dir, "/")
		if lastSlash != -1 {
			dir = dir[:lastSlash+1]
		} else {
			dir = "/"
		}
	}
	return dir + newPath
}

func loadWordlist(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var paths []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, "/") {
			line = "/" + line
		}
		paths = append(paths, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return paths, nil
}

func parseStatusCodes(s string) []int {
	parts := strings.Split(s, ",")
	var codes []int
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		code, err := strconv.Atoi(p)
		if err != nil || code < 100 || code > 599 {
			fmt.Fprintf(os.Stderr, "Warning: invalid status code %s, skipped\n", p)
			continue
		}
		codes = append(codes, code)
	}
	if len(codes) == 0 {
		codes = []int{200, 201, 301, 302, 401, 403, 500}
	}
	return codes
}

func isStatusCodeMatch(code int, validCodes []int) bool {
	for _, c := range validCodes {
		if code == c {
			return true
		}
	}
	return false
}
