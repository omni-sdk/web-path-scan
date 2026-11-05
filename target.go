// target.go - 目标解析模块
// 支持 ip:port、域名、完整 http/https 地址，逗号分隔，文件加载，自动去重
// 日期：2026-07-29
// 版本：1.0.0
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// ParseTargets 解析目标参数，返回去重后的目标地址列表
func ParseTargets(targetStr string, filePath string) ([]string, error) {
	seen := make(map[string]bool)
	var targets []string

	// 从 -targets 参数解析
	if targetStr != "" {
		parts := strings.Split(targetStr, ",")
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			normalized := normalizeTarget(p)
			if normalized != "" && !seen[normalized] {
				seen[normalized] = true
				targets = append(targets, normalized)
			}
		}
	}

	// 从 -file 参数加载
	if filePath != "" {
		fileTargets, err := loadTargetsFromFile(filePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to load targets from file %s: %v\n", filePath, err)
		} else {
			for _, t := range fileTargets {
				normalized := normalizeTarget(t)
				if normalized != "" && !seen[normalized] {
					seen[normalized] = true
					targets = append(targets, normalized)
				}
			}
		}
	}

	if len(targets) == 0 {
		return nil, fmt.Errorf("no valid targets found")
	}
	return targets, nil
}

// normalizeTarget 规范化目标地址，确保包含协议头
func normalizeTarget(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// 如果没有协议头，默认添加 http://
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "http://" + raw
	}
	// 去除末尾斜杠
	raw = strings.TrimRight(raw, "/")
	return raw
}

// loadTargetsFromFile 从文件加载目标列表
func loadTargetsFromFile(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var targets []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// 每行可能包含逗号分隔的多个目标
		for _, t := range strings.Split(line, ",") {
			t = strings.TrimSpace(t)
			if t != "" {
				targets = append(targets, t)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return targets, nil
}
