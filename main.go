// main.go - web-path-scan Web路径爆破工具主入口
// 功能：并发探测目标Web服务的有效路径，输出状态码匹配的路径
// 日期：2026-07-29
// 版本：1.0.0
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	// CLI 参数
	targetStr := flag.String("targets", "", "目标地址，多个使用逗号分隔")
	filePath := flag.String("file", "", "加载目标列表文件")
	wordlist := flag.String("wordlist", "", "路径字典文件路径")
	method := flag.String("method", "GET", "HTTP请求方法")
	ua := flag.String("ua", "", "自定义User-Agent")
	skipVerify := flag.Bool("skip-verify", false, "跳过TLS证书校验")
	statusCodeStr := flag.String("status-code", "200,201,301,302,401,403", "有效状态码列表，逗号分隔")
	timeoutMs := flag.Int("timeout", 3000, "HTTP请求超时(ms)")
	concurrency := flag.Int("concurrency", 20, "并发协程数量（最大100）")
	delayMs := flag.Int("delay", 0, "请求间隔毫秒数")
	outFile := flag.String("outfile", "", "探测结果写入本地文件")
	flag.Parse()

	if *wordlist == "" {
		fmt.Fprintf(os.Stderr, "Error: -wordlist is required\n")
		flag.Usage()
		os.Exit(1)
	}

	// 解析目标
	targets, err := ParseTargets(*targetStr, *filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// 解析有效状态码
	statusCodes := parseStatusCodes(*statusCodeStr)

	// 并发限制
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
	}

	LogInfo("Starting web-path-scan: targets=%d, method=%s, workers=%d, timeout=%s",
		len(cfg.Targets), cfg.Method, cfg.Concurrency, cfg.Timeout)

	// 加载字典
	paths, err := loadWordlist(cfg.Wordlist)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to load wordlist %s: %v\n", cfg.Wordlist, err)
		os.Exit(1)
	}
	LogInfo("Loaded %d paths from wordlist", len(paths))

	// 创建探测器
	prober := NewHTTPProber(cfg)
	writer := NewOutputWriter(cfg.OutFile)

	// 并发任务
	type job struct {
		target string
		path   string
	}
	jobs := make(chan job, workers*4)
	results := make(chan ScanResult, workers*4)

	var wg sync.WaitGroup

	// 信号监听
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	// 启动 worker
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				code := prober.Probe(j.target, j.path)
				if isStatusCodeMatch(code, statusCodes) {
					results <- ScanResult{Target: j.target, Path: j.path, StatusCode: code}
				}
				// 请求间隔
				if cfg.Delay > 0 {
					time.Sleep(cfg.Delay)
				}
			}
		}()
	}

	// 任务分发
	go func() {
		for _, target := range targets {
			for _, path := range paths {
				jobs <- job{target: target, path: path}
			}
		}
		close(jobs)
	}()

	// 等待 worker 完成
	go func() {
		wg.Wait()
		close(results)
	}()

	// 收集结果
	done := make(chan struct{})
	go func() {
		for res := range results {
			writer.WriteResult(res.Target, res.Path, res.StatusCode)
		}
		close(done)
	}()

	select {
	case <-sigCh:
		LogInfo("Received interrupt signal, flushing results...")
		writer.Close()
		os.Exit(0)
	case <-done:
		// 正常完成
	}

	writer.Close()
	LogInfo("Scan completed")
}

// loadWordlist 加载路径字典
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
		// 确保路径以 / 开头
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

// parseStatusCodes 解析有效状态码列表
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
		codes = []int{200, 201, 301, 302, 401, 403}
	}
	return codes
}

// isStatusCodeMatch 判断状态码是否匹配
func isStatusCodeMatch(code int, validCodes []int) bool {
	for _, c := range validCodes {
		if code == c {
			return true
		}
	}
	return false
}