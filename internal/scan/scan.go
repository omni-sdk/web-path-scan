// Package scan 实现字典枚举与自动爬虫两种扫描调度，含结果过滤
package scan

import (
	"bufio"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"web-path-scan/internal/config"
	"web-path-scan/internal/output"
	"web-path-scan/internal/probe"
)

// Filter 结果过滤规则（软404、关键字过滤、标题）
type Filter struct {
	excludeSize  int64
	filterString string
	matchString  string
	showTitle    bool
	validCodes   []int
}

// NewFilter 由配置构造过滤器
func NewFilter(cfg config.Config) *Filter {
	return &Filter{
		excludeSize:  cfg.ExcludeSize,
		filterString: cfg.FilterString,
		matchString:  cfg.MatchString,
		showTitle:    cfg.ShowTitle,
		validCodes:   cfg.StatusCode,
	}
}

// NeedBody 是否需要读取 body（关键字判断或抓标题）
func (f *Filter) NeedBody() bool {
	return f.filterString != "" || f.matchString != "" || f.showTitle
}

func (f *Filter) codeMatch(code int) bool {
	for _, c := range f.validCodes {
		if code == c {
			return true
		}
	}
	return false
}

// Decide 纯判断：输入采集结果，返回保留与否及最终记录（不再发任何请求）
func (f *Filter) Decide(target, pth string, resp probe.Response) (config.ScanResult, bool) {
	r := config.ScanResult{
		Target:      target,
		Path:        pth,
		StatusCode:  resp.Code,
		Length:      resp.Length,
		Location:    resp.Location,
		ContentType: resp.ContentType,
	}
	if !f.codeMatch(r.StatusCode) {
		return r, false
	}
	if f.excludeSize > 0 && r.Length == f.excludeSize {
		return r, false
	}
	if f.filterString != "" && strings.Contains(resp.Body, f.filterString) {
		return r, false
	}
	if f.matchString != "" && !strings.Contains(resp.Body, f.matchString) {
		return r, false
	}
	// 标题仅在显式开启时填充（修复 BUG-3：爬虫模式不再无条件填标题）
	if f.showTitle {
		r.Title = probe.ExtractTitle(resp.Body)
	}
	return r, true
}

// LoadWordlist 加载字典，每行一个路径，自动补 /，跳过空行与 # 注释
func LoadWordlist(p string) ([]string, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var paths []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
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

// RunDict 字典模式扫描
func RunDict(cfg config.Config, p *probe.Prober, w *output.Writer, f *Filter, paths []string) {
	type job struct {
		target string
		path   string
	}
	jobs := make(chan job, cfg.Concurrency*4)
	var wg sync.WaitGroup
	needBody := f.NeedBody()
	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				// 单次请求拿全，避免二次请求（修复 BUG-5）
				resp, ok := p.Fetch(j.target, j.path, needBody)
				if !ok {
					continue
				}
				if res, keep := f.Decide(j.target, j.path, resp); keep {
					w.Write(res)
				}
				if cfg.Delay > 0 {
					time.Sleep(cfg.Delay)
				}
			}
		}()
	}
	for _, t := range cfg.Targets {
		for _, pth := range paths {
			jobs <- job{target: t, path: pth}
		}
	}
	close(jobs)
	wg.Wait()
}

// RunCrawl 自动爬虫模式
func RunCrawl(cfg config.Config, p *probe.Prober, w *output.Writer, f *Filter) {
	for _, t := range cfg.Targets {
		output.LogInfo("Crawling %s ...", t)
		visited := make(map[string]bool)
		crawl(t, "/", cfg, p, w, f, visited, 0)
	}
}

func crawl(target, pth string, cfg config.Config, p *probe.Prober, w *output.Writer, f *Filter, visited map[string]bool, depth int) {
	if depth > cfg.CrawlDepth {
		return
	}
	key := target + pth
	if visited[key] {
		return
	}
	visited[key] = true

	// 爬虫需要 body 提取链接，故强制读取；判断逻辑与字典模式完全一致
	resp, ok := p.Fetch(target, pth, true)
	if !ok {
		return
	}
	if res, keep := f.Decide(target, pth, resp); keep {
		w.Write(res)
	}
	if depth >= cfg.CrawlDepth {
		if cfg.Delay > 0 {
			time.Sleep(cfg.Delay)
		}
		return
	}

	// 200 系：从 body 提取子链接
	if resp.Code >= 200 && resp.Code < 300 {
		for _, sub := range extractPaths(resp.Body) {
			if np := normalizePath(pth, sub); np != "" {
				crawl(target, np, cfg, p, w, f, visited, depth+1)
			}
		}
	}
	// 3xx：可选按 Location 深入
	if cfg.FollowRedirect && resp.Code >= 300 && resp.Code < 400 && resp.Location != "" {
		if np := normalizePath(pth, resp.Location); np != "" {
			crawl(target, np, cfg, p, w, f, visited, depth+1)
		}
	}

	if cfg.Delay > 0 {
		time.Sleep(cfg.Delay)
	}
}

var (
	reHref = regexp.MustCompile(`(?i)href\s*=\s*["']([^"']+)["']`)
	reSrc  = regexp.MustCompile(`(?i)src\s*=\s*["']([^"']+)["']`)
)

// extractPaths 从 HTML 中提取 href/src 链接
func extractPaths(html string) []string {
	var paths []string
	seen := make(map[string]bool)
	collect := func(re *regexp.Regexp) {
		for _, m := range re.FindAllStringSubmatch(html, -1) {
			if len(m) < 2 {
				continue
			}
			v := strings.TrimSpace(m[1])
			if v == "" || strings.HasPrefix(v, "javascript:") || strings.HasPrefix(v, "mailto:") || strings.HasPrefix(v, "#") {
				continue
			}
			if !seen[v] {
				seen[v] = true
				paths = append(paths, v)
			}
		}
	}
	collect(reHref)
	collect(reSrc)
	return paths
}

// normalizePath 归一化链接；path.Clean 处理 ./ 与 ../
func normalizePath(currentPath, newPath string) string {
	np := strings.TrimSpace(newPath)
	if np == "" {
		return ""
	}
	lower := strings.ToLower(np)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "data:") || strings.HasPrefix(np, "#") {
		return ""
	}
	if i := strings.Index(np, "#"); i >= 0 {
		np = np[:i]
	}
	if np == "" {
		return ""
	}
	if strings.HasPrefix(np, "/") {
		return path.Clean(np)
	}
	dir := currentPath
	if !strings.HasSuffix(dir, "/") {
		dir = path.Dir(dir) + "/"
	}
	joined := path.Clean(dir + np)
	if !strings.HasPrefix(joined, "/") {
		joined = "/" + joined
	}
	return joined
}