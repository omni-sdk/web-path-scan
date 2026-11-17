// Package output 负责结果输出与日志
// 结果走 stdout（tsv/json/csv），日志与错误走 stderr
package output

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"web-path-scan/internal/config"
)

// Writer 输出写入器
type Writer struct {
	mu      sync.Mutex
	outFile *os.File
	format  string
	showTitle bool
	first   bool
}

// New 创建输出写入器
func New(cfg config.Config) *Writer {
	w := &Writer{format: strings.ToLower(cfg.Format), showTitle: cfg.ShowTitle, first: true}
	if w.format == "" {
		w.format = "tsv"
	}
	if cfg.OutFile != "" {
		f, err := os.Create(cfg.OutFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to create output file %s: %v\n", cfg.OutFile, err)
		} else {
			w.outFile = f
		}
	}
	return w
}

// Write 写入单条结果
func (w *Writer) Write(r config.ScanResult) {
	w.mu.Lock()
	defer w.mu.Unlock()

	var line string
	switch w.format {
	case "json":
		b, _ := json.Marshal(r)
		line = string(b)
	case "csv":
		line = fmt.Sprintf("%s,%s,%d,%d,%s,%s,%s",
			csvField(r.Target), csvField(r.Path), r.StatusCode, r.Length,
			csvField(r.Location), csvField(r.ContentType), csvField(r.Title))
	default: // tsv
		line = fmt.Sprintf("%s\t%s\t%d\t%d\t%s\t%s\t%s",
			r.Target, r.Path, r.StatusCode, r.Length,
			r.Location, r.ContentType, r.Title)
	}
	fmt.Println(line)
	if w.outFile != nil {
		fmt.Fprintln(w.outFile, line)
	}
}

func csvField(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
	}
	return s
}

// Close 关闭输出文件
func (w *Writer) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.outFile != nil {
		_ = w.outFile.Close()
		w.outFile = nil
	}
}

// LogInfo 输出信息到 stderr
func LogInfo(format string, a ...interface{}) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
}