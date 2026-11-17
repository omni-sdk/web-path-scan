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

// Filter 结果过滤规则（软404、关键字过滤）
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

func (f *Filter) codeMatch(code int) bool {
	for _, c := range f.validCodes {
		if code == c {
			return true
		}
	}
	return false
}

// keep 判断结果是否保留；body 用于关键字与标题判断
func (f *Filter) keep(r config.ScanResult, body string) bool {
	if !f.codeMatch(r.StatusCode) {
		return false
	}
	if f.excludeSize > 0 && r.Length == f.excludeSize {
		return false
	}
	if f.filterString != "" && strings.Contains(body, f.filterString) {
		return false
	}
	if f.matchString != "" && !strings.Contains(body, f.matchString) {
		return false
	}
	if f.showTitle && r.Title == "" {
		r.Title = probe.ExtractTitle(body)
	}
	return true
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
	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				res, ok := p.Probe(j.target, j.path)
				if !ok {
					continue
				}
				// 需要 body 才能做关键字/标题判断时再读 body
				needBody := f.filterString != "" || f.matchString != "" || f.showTitle
				var body string
				if needBody && f.codeMatch(res.StatusCode) {
					if full, ok2 := p.ProbeFull(j.target, j.path); ok2 {
						body = full.Body
						res.Length = full.Length
						res.Title = probe.ExtractTitle(full.Body)
					}
				}
				if f.keep(res, body) {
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

	resp, ok := p.ProbeFull(target, pth)
	if !ok {
		return
	}
	res := config.ScanResult{
		Target:      target,
		Path:        pth,
		StatusCode:  resp.Code,
		Length:      resp.Length,
		Location:    resp.Location,
		ContentType: resp.ContentType,
		Title:       probe.ExtractTitle(resp.Body),
	}
	if f.keep(res, resp.Body) {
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
	// 去掉 fragment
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