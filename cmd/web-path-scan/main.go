// web-path-scan Web 路径扫描工具主入口
// 版本：1.2.0
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"web-path-scan/internal/config"
	"web-path-scan/internal/output"
	"web-path-scan/internal/probe"
	"web-path-scan/internal/scan"
	"web-path-scan/internal/target"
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

	// v1.2.0 新增参数
	verbose := flag.Bool("verbose", false, "输出DEBUG日志")
	excludeSize := flag.Int64("exclude-size", 0, "排除响应体长度等于该值的路径（软404），0 不启用")
	filterStr := flag.String("filter-string", "", "响应体包含该字符串时排除")
	matchStr := flag.String("match-string", "", "响应体必须包含该字符串才保留")
	showTitle := flag.Bool("title", false, "抓取页面 <title> 作为附加列")
	format := flag.String("format", "tsv", "输出格式：tsv|json|csv")
	followRedirect := flag.Bool("follow-redirect", false, "3xx 时解析 Location 并纳入爬虫队列")

	flag.Parse()

	targets, err := target.Parse(*targetStr, *filePath)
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

	cfg := config.Config{
		Targets:        targets,
		Wordlist:       *wordlist,
		Method:         strings.ToUpper(*method),
		UserAgent:      *ua,
		SkipVerify:     *skipVerify,
		StatusCode:     statusCodes,
		Timeout:        ms(*timeoutMs),
		Concurrency:    workers,
		Delay:          ms(*delayMs),
		OutFile:        *outFile,
		CrawlDepth:     *crawlDepth,
		Verbose:        *verbose,
		ExcludeSize:    *excludeSize,
		FilterString:   *filterStr,
		MatchString:    *matchStr,
		ShowTitle:      *showTitle,
		Format:         *format,
		FollowRedirect: *followRedirect,
	}

	output.LogInfo("Starting web-path-scan: targets=%d, method=%s, workers=%d, timeout=%s",
		len(cfg.Targets), cfg.Method, cfg.Concurrency, cfg.Timeout)

	p := probe.New(cfg)
	w := output.New(cfg)
	f := scan.NewFilter(cfg)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		output.LogInfo("Received interrupt signal, flushing results...")
		w.Close()
		os.Exit(0)
	}()

	if cfg.Wordlist != "" {
		paths, err := scan.LoadWordlist(cfg.Wordlist)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: failed to load wordlist %s: %v\n", cfg.Wordlist, err)
			os.Exit(1)
		}
		output.LogInfo("Loaded %d paths from wordlist", len(paths))
		scan.RunDict(cfg, p, w, f, paths)
	} else {
		output.LogInfo("Auto-crawl mode, max depth: %d", cfg.CrawlDepth)
		scan.RunCrawl(cfg, p, w, f)
	}

	w.Close()
	output.LogInfo("Scan completed")
}

func ms(v int) time.Duration { return time.Duration(v) * time.Millisecond }
// parseStatusCodes 解析逗号分隔的状态码列表
func parseStatusCodes(s string) []int {
	var codes []int
	for _, p := range strings.Split(s, ",") {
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