package output

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"web-path-scan/internal/config"
)

func TestCsvField(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain", "plain"},
		{"a,b", `"a,b"`},
		{`he said "hi"`, `"he said ""hi"""`},
		{"line\nbreak", "\"line\nbreak\""},
	}
	for _, c := range cases {
		if got := csvField(c.in); got != c.want {
			t.Fatalf("csvField(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	done := make(chan string)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		done <- buf.String()
	}()
	fn()
	_ = w.Close()
	os.Stdout = old
	return <-done
}

func TestWriteTSV(t *testing.T) {
	w := New(config.Config{Format: "tsv"})
	r := config.ScanResult{Target: "http://a", Path: "/x", StatusCode: 200, Length: 5, ContentType: "text/html"}
	out := captureStdout(t, func() { w.Write(r) })
	if !strings.HasPrefix(out, "http://a\t/x\t200\t5\t\ttext/html\t") {
		t.Fatalf("unexpected tsv: %q", out)
	}
}

func TestWriteJSON(t *testing.T) {
	w := New(config.Config{Format: "json"})
	r := config.ScanResult{Target: "http://a", Path: "/x", StatusCode: 200}
	out := captureStdout(t, func() { w.Write(r) })
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &m); err != nil {
		t.Fatalf("invalid json %q: %v", out, err)
	}
	if m["path"] != "/x" {
		t.Fatalf("path field wrong: %v", m)
	}
}

func TestWriteCSV(t *testing.T) {
	w := New(config.Config{Format: "csv"})
	r := config.ScanResult{Target: "http://a", Path: "/x,y", StatusCode: 200}
	out := captureStdout(t, func() { w.Write(r) })
	if !strings.Contains(out, `"/x,y"`) {
		t.Fatalf("expected quoted path, got %q", out)
	}
}