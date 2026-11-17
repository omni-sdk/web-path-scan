//go:build integration

package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// IT-01 帮助信息完整
func TestIT01_Help(t *testing.T) {
	stdout, stderr := runBin(t, "-h")
	out := stdout + stderr
	required := []string{
		"-targets", "-file", "-wordlist", "-method", "-ua", "-skip-verify",
		"-status-code", "-timeout", "-concurrency", "-delay", "-outfile", "-crawl-depth",
		"-verbose", "-exclude-size", "-filter-string", "-match-string", "-title",
		"-format", "-follow-redirect",
	}
	for _, r := range required {
		if !strings.Contains(out, r) {
			t.Fatalf("help missing %s\n%s", r, out)
		}
	}
}

// IT-02 字典模式：tsv 7 列，命中 200
func TestIT02_DictTSV(t *testing.T) {
	dict := writeDict(t, "/a", "/target")
	out, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-concurrency", "4")
	rows := parseTSV(out)
	if len(rows) != 2 {
		t.Fatalf("expect 2 rows, got %d: %q", len(rows), out)
	}
	for _, r := range rows {
		if len(r) != 7 {
			t.Fatalf("expect 7 columns, got %d: %v", len(r), r)
		}
	}
	if findRow(rows, "/a", "200") == nil {
		t.Fatalf("missing /a 200: %v", rows)
	}
	if findRow(rows, "/target", "200") == nil {
		t.Fatalf("missing /target 200: %v", rows)
	}
}

// IT-03 状态码过滤：默认不含 404 则不输出，指定后输出
func TestIT03_StatusCodeFilter(t *testing.T) {
	dict := writeDict(t, "/nope")
	out, _ := runBin(t, "-targets", baseURL, "-wordlist", dict)
	if strings.TrimSpace(out) != "" {
		t.Fatalf("404 should be filtered by default, got %q", out)
	}
	out2, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-status-code", "404")
	if findRow(parseTSV(out2), "/nope", "404") == nil {
		t.Fatalf("expect /nope 404 when allowed, got %q", out2)
	}
}

// IT-04 爬虫模式 depth=1：提取根页链接，302 不深入
func TestIT04_Crawl(t *testing.T) {
	out, _ := runBin(t, "-targets", baseURL, "-crawl-depth", "1")
	rows := parseTSV(out)
	for _, p := range []string{"/", "/a", "/redir", "/soft404", "/needle", "/img.png"} {
		if !hasPath(rows, p) {
			t.Fatalf("crawl missing %s: %v", p, rows)
		}
	}
	if hasPath(rows, "/target") {
		t.Fatalf("302 should not be followed by default: %v", rows)
	}
}

// IT-05 -follow-redirect：3xx Location 入队
func TestIT05_FollowRedirect(t *testing.T) {
	out, _ := runBin(t, "-targets", baseURL, "-crawl-depth", "2", "-follow-redirect")
	rows := parseTSV(out)
	if !hasPath(rows, "/target") {
		t.Fatalf("follow-redirect should reach /target: %v", rows)
	}
}

// IT-06 -title：附加列含标题
func TestIT06_Title(t *testing.T) {
	dict := writeDict(t, "/a")
	out, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-title")
	row := findRow(parseTSV(out), "/a", "200")
	if row == nil {
		t.Fatalf("missing /a 200: %q", out)
	}
	if row[6] != "Page A" {
		t.Fatalf("title col=%q, want Page A", row[6])
	}
}

// IT-07 -format json：合法 JSON 且字段正确
func TestIT07_JSON(t *testing.T) {
	dict := writeDict(t, "/a")
	out, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-format", "json", "-title")
	line := strings.TrimSpace(out)
	if line == "" {
		t.Fatal("empty json output")
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatalf("invalid json %q: %v", line, err)
	}
	if m["path"] != "/a" || m["status_code"].(float64) != 200 || m["title"] != "Page A" {
		t.Fatalf("json fields wrong: %v", m)
	}
}

// IT-08 -format csv：可被解析，字段完整
func TestIT08_CSV(t *testing.T) {
	dict := writeDict(t, "/a")
	out, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-format", "csv", "-title")
	line := strings.TrimSpace(out)
	parts := strings.Split(line, ",")
	if len(parts) != 7 {
		t.Fatalf("csv cols=%d: %q", len(parts), line)
	}
	if parts[1] != "/a" || parts[2] != "200" || parts[6] != "Page A" {
		t.Fatalf("csv fields wrong: %v", parts)
	}
}

// IT-09 -exclude-size：软404 按长度剔除
func TestIT09_ExcludeSize(t *testing.T) {
	dict := writeDict(t, "/soft404")
	out, _ := runBin(t, "-targets", baseURL, "-wordlist", dict)
	rows := parseTSV(out)
	row := findRow(rows, "/soft404", "200")
	if row == nil {
		t.Fatalf("baseline should include /soft404: %q", out)
	}
	size := row[3]
	if size == "0" || size == "" {
		t.Fatalf("unexpected length: %v", row)
	}
	out2, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-exclude-size", size)
	if strings.TrimSpace(out2) != "" {
		t.Fatalf("exclude-size %s should drop /soft404, got %q", size, out2)
	}
}

// IT-10 -filter-string：body 含关键字则剔除
func TestIT10_FilterString(t *testing.T) {
	dict := writeDict(t, "/soft404", "/a")
	out, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-filter-string", "NOT FOUND")
	rows := parseTSV(out)
	if hasPath(rows, "/soft404") {
		t.Fatalf("filter-string should drop /soft404: %v", rows)
	}
	if !hasPath(rows, "/a") {
		t.Fatalf("filter-string should keep /a: %v", rows)
	}
}

// IT-11 -match-string：body 必须含关键字
func TestIT11_MatchString(t *testing.T) {
	dict := writeDict(t, "/needle", "/a")
	out, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-match-string", "SECRET_NEEDLE")
	rows := parseTSV(out)
	if !hasPath(rows, "/needle") {
		t.Fatalf("match-string should keep /needle: %v", rows)
	}
	if hasPath(rows, "/a") {
		t.Fatalf("match-string should drop /a: %v", rows)
	}
}

// IT-12 -verbose：DEBUG 日志开关
func TestIT12_Verbose(t *testing.T) {
	dict := writeDict(t, "/a")
	_, errOff := runBin(t, "-targets", baseURL, "-wordlist", dict)
	if strings.Contains(errOff, "[DEBUG]") {
		t.Fatalf("DEBUG should be off by default: %s", errOff)
	}
	_, errOn := runBin(t, "-targets", baseURL, "-wordlist", dict, "-verbose")
	if !strings.Contains(errOn, "[DEBUG]") {
		t.Fatalf("DEBUG should appear with -verbose: %s", errOn)
	}
}

// IT-13 -outfile：文件内容与 stdout 完全一致
func TestIT13_Outfile(t *testing.T) {
	dict := writeDict(t, "/a", "/target")
	outFile := filepath.Join(t.TempDir(), "result.tsv")
	stdout, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-outfile", outFile)
	saved, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read outfile: %v", err)
	}
	if strings.TrimSpace(string(saved)) != strings.TrimSpace(stdout) {
		t.Fatalf("outfile mismatch\nstdout=%q\nfile=%q", stdout, string(saved))
	}
}

// IT-14 -concurrency 回显 + -delay 不报错
func TestIT14_ConcurrencyDelay(t *testing.T) {
	dict := writeDict(t, "/a")
	_, stderr := runBin(t, "-targets", baseURL, "-wordlist", dict, "-concurrency", "7", "-delay", "10")
	if !strings.Contains(stderr, "workers=7") {
		t.Fatalf("workers not echoed: %s", stderr)
	}
}

// IT-15 -timeout 极短：不可达地址快速失败且正常退出
func TestIT15_Timeout(t *testing.T) {
	dict := writeDict(t, "/a")
	start := time.Now()
	out, _ := runBin(t, "-targets", "http://10.255.255.1:9", "-wordlist", dict, "-timeout", "300")
	elapsed := time.Since(start)
	if strings.TrimSpace(out) != "" {
		t.Fatalf("unreachable target should yield no result: %q", out)
	}
	if elapsed > 20*time.Second {
		t.Fatalf("timeout not effective, took %v", elapsed)
	}
}

// IT-16 -ua 真实生效：服务端回显 UA，用 match-string 验证
func TestIT16_UserAgent(t *testing.T) {
	dict := writeDict(t, "/headers")
	out, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-ua", "MyTestUA/9.9", "-match-string", "MyTestUA/9.9")
	if !hasPath(parseTSV(out), "/headers") {
		t.Fatalf("UA not sent (match-string filtered out): %q", out)
	}
	out2, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-match-string", "MyTestUA/9.9")
	if strings.TrimSpace(out2) != "" {
		t.Fatalf("without -ua should not contain marker: %q", out2)
	}
}

// IT-17 -method：/post 仅 POST 返回 200
func TestIT17_Method(t *testing.T) {
	dict := writeDict(t, "/post")
	outGET, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-status-code", "405")
	if findRow(parseTSV(outGET), "/post", "405") == nil {
		t.Fatalf("GET should yield 405: %q", outGET)
	}
	outPOST, _ := runBin(t, "-targets", baseURL, "-wordlist", dict, "-method", "POST", "-status-code", "200")
	if findRow(parseTSV(outPOST), "/post", "200") == nil {
		t.Fatalf("POST should yield 200: %q", outPOST)
	}
}

// IT-18 多目标 + -file 去重
func TestIT18_MultiTargetFile(t *testing.T) {
	dict := writeDict(t, "/a")
	tf := filepath.Join(t.TempDir(), "targets.txt")
	content := baseURL + "\n" + strings.Replace(baseURL, "http://", "", 1) + "\n"
	if err := os.WriteFile(tf, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	out, _ := runBin(t, "-targets", baseURL, "-file", tf, "-wordlist", dict)
	rows := parseTSV(out)
	if len(rows) != 1 {
		t.Fatalf("dedup failed, expect 1 row, got %d: %v", len(rows), rows)
	}
}