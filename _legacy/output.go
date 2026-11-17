// output.go - 输出模块
// stdout 每行一条结果，制表符分隔：目标地址\t路径\tHTTP状态码
// 所有日志和错误输出到 stderr
// 日期：2026-07-29
// 版本：1.0.0
package main

import (
	"fmt"
	"os"
	"sync"
)

// OutputWriter 输出写入器
type OutputWriter struct {
	mu      sync.Mutex
	outFile *os.File
}

// NewOutputWriter 创建输出写入器
func NewOutputWriter(outFile string) *OutputWriter {
	ow := &OutputWriter{}
	if outFile != "" {
		f, err := os.Create(outFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to create output file %s: %v\n", outFile, err)
			return ow
		}
		ow.outFile = f
	}
	return ow
}

// WriteResult 写入单条结果（stdout 和文件）
func (ow *OutputWriter) WriteResult(target string, path string, statusCode int) {
	ow.mu.Lock()
	defer ow.mu.Unlock()
	line := fmt.Sprintf("%s\t%s\t%d", target, path, statusCode)
	fmt.Println(line)
	if ow.outFile != nil {
		fmt.Fprintln(ow.outFile, line)
	}
}

// Close 关闭输出文件
func (ow *OutputWriter) Close() {
	if ow.outFile != nil {
		ow.outFile.Close()
	}
}

// LogInfo 输出信息到 stderr
func LogInfo(format string, a ...interface{}) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}
