// config.go - 配置定义与数据结构
// 日期：2026-07-30
// 版本：1.1.0
package main

import "time"

// Config 扫描配置
type Config struct {
	Targets     []string      // 目标地址列表
	Wordlist    string        // 路径字典文件路径
	Method      string        // HTTP请求方法
	UserAgent   string        // 自定义User-Agent
	SkipVerify  bool          // 是否跳过TLS证书校验
	StatusCode  []int         // 有效状态码列表
	Timeout     time.Duration // HTTP请求超时
	Concurrency int           // 并发协程数量
	Delay       time.Duration // 请求间隔
	OutFile     string        // 结果输出文件
	CrawlDepth  int           // 爬虫最大深度
}

// ScanResult 单次探测结果
type ScanResult struct {
	Target     string // 目标地址
	Path       string // 请求路径
	StatusCode int    // HTTP状态码
}
