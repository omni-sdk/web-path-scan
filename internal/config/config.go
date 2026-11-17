// Package config 定义扫描配置与结果数据结构
package config

import "time"

// Config 扫描配置
type Config struct {
	Targets     []string      // 目标地址列表
	Wordlist    string        // 路径字典文件路径
	Method      string        // HTTP 请求方法
	UserAgent   string        // 自定义 User-Agent
	SkipVerify  bool          // 跳过 TLS 证书校验
	StatusCode  []int         // 有效状态码列表
	Timeout     time.Duration // HTTP 请求超时
	Concurrency int           // 并发协程数量
	Delay       time.Duration // 请求间隔
	OutFile     string        // 结果输出文件
	CrawlDepth  int           // 爬虫最大深度

	// 以下为 v1.2.0 新增
	Verbose        bool   // 输出 DEBUG 日志
	ExcludeSize    int64  // 响应体长度等于该值时排除（软404），<=0 不启用
	FilterString   string // 响应体包含该字符串时排除
	MatchString    string // 响应体必须包含该字符串才保留
	ShowTitle      bool   // 抓取页面 <title> 作为附加列
	Format         string // 输出格式：tsv|json|csv
	FollowRedirect bool   // 3xx 时解析 Location 并纳入爬虫队列
}

// ScanResult 单次探测结果
type ScanResult struct {
	Target      string `json:"target"`
	Path        string `json:"path"`
	StatusCode  int    `json:"status_code"`
	Length      int64  `json:"length"`
	Location    string `json:"location,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Title       string `json:"title,omitempty"`
}