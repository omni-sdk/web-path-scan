//go:build integration

// Package integration 真实集成测试：启动本地 fixture HTTP 服务器，
// 通过 exec 运行编译后的 web-path-scan 二进制，逐功能验证。
// 运行：go test -tags=integration ./tests/integration/ -v
package integration

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	binPath    string
	baseURL    string
	serverCmd  *exec.Cmd
)

func TestMain(m *testing.M) {
	root, err := filepath.Abs("../..")
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve root: %v\n", err)
		os.Exit(1)
	}

	// 1. 构建被测二进制
	binPath = filepath.Join(root, "bin", "web-path-scan.exe")
	build := exec.Command("go", "build", "-o", binPath, "./cmd/web-path-scan")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build failed: %v\n%s\n", err, out)
		os.Exit(1)
	}

	// 2. 启动 Python fixture server（不编译二进制，避免杀软误报）
	addr := "127.0.0.1:18080"
	serverScript := filepath.Join(root, "tests", "fixtures", "server.py")
	serverCmd = exec.Command("python", serverScript, addr)
	serverCmd.Dir = root
	serverCmd.Stderr = os.Stderr
	if err := serverCmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "start fixture: %v\n", err)
		os.Exit(1)
	}
	if err := waitPort(addr, 30*time.Second); err != nil {
		fmt.Fprintf(os.Stderr, "fixture not ready: %v\n", err)
		_ = serverCmd.Process.Kill()
		os.Exit(1)
	}
	baseURL = "http://" + addr

	code := m.Run()

	_ = serverCmd.Process.Kill()
	_, _ = serverCmd.Process.Wait()
	os.Exit(code)
}

func waitPort(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for %s", addr)
}

// runBin 执行二进制，返回 stdout/stderr
func runBin(t *testing.T, args ...string) (string, string) {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() != 0 {
			t.Fatalf("binary exit %d, args=%v\nstderr=%s", ee.ExitCode(), args, errb.String())
		}
	}
	return out.String(), errb.String()
}

// writeDict 写入临时字典并返回路径
func writeDict(t *testing.T, paths ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "dict.txt")
	if err := os.WriteFile(p, []byte(strings.Join(paths, "\n")+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

// parseTSV 把输出行解析为字段
func parseTSV(out string) [][]string {
	var rows [][]string
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

// findRow 按 path 与 code 查行
func findRow(rows [][]string, path string, code string) []string {
	for _, r := range rows {
		if len(r) >= 3 && r[1] == path && r[2] == code {
			return r
		}
	}
	return nil
}

// hasPath 判断输出是否含某路径（任意状态码）
func hasPath(rows [][]string, path string) bool {
	for _, r := range rows {
		if len(r) >= 2 && r[1] == path {
			return true
		}
	}
	return false
}

var _ = json.Marshal