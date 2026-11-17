// Package target 解析目标地址：支持 ip:port、域名、完整 http/https 地址，逗号分隔，文件加载，自动去重
package target

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Parse 解析目标参数，返回去重后的目标地址列表
func Parse(targetStr string, filePath string) ([]string, error) {
	seen := make(map[string]bool)
	var targets []string

	if targetStr != "" {
		for _, p := range strings.Split(targetStr, ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			normalized := normalize(p)
			if normalized != "" && !seen[normalized] {
				seen[normalized] = true
				targets = append(targets, normalized)
			}
		}
	}

	if filePath != "" {
		fileTargets, err := loadFromFile(filePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to load targets from file %s: %v\n", filePath, err)
		} else {
			for _, t := range fileTargets {
				normalized := normalize(t)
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

// normalize 规范化目标地址，确保包含协议头
func normalize(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "http://" + raw
	}
	return strings.TrimRight(raw, "/")
}

// loadFromFile 从文件加载目标列表
func loadFromFile(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var targets []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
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