package scan

import (
	"testing"

	"web-path-scan/internal/config"
)

func TestNormalizePath(t *testing.T) {
	cases := []struct {
		name    string
		current string
		newPath string
		want    string
	}{
		{"绝对路径", "/", "/admin", "/admin"},
		{"相对拼接", "/a/b", "c", "/a/c"},
		{"目录相对", "/a/b/", "c", "/a/b/c"},
		{"点斜杠归一", "/a/", "./c", "/a/c"},
		{"双点回溯", "/a/b/", "../c", "/a/c"},
		{"fragment剥离", "/", "/page#top", "/page"},
		{"空链接", "/", "", ""},
		{"javascript", "/", "javascript:void(0)", ""},
		{"mailto", "/", "mailto:a@b.com", ""},
		{"data", "/", "data:image/png;base64,xxx", ""},
		{"外链http", "/", "http://x.com/a", ""},
		{"外链https", "/", "https://x.com/a", ""},
		{"仅锚点", "/", "#top", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalizePath(c.current, c.newPath)
			if got != c.want {
				t.Fatalf("normalizePath(%q,%q)=%q, want %q", c.current, c.newPath, got, c.want)
			}
		})
	}
}

func TestExtractPaths(t *testing.T) {
	html := `<html>
<a href="/a">a</a>
<a href='/b'>b</a>
<link href="/c.css">
<script src="/d.js"></script>
<img src="/e.png">
<a href="#frag">f</a>
<a href="javascript:void(0)">j</a>
<a href="mailto:x@y.com">m</a>
<a href="/a">dup</a>
</html>`
	got := extractPaths(html)
	want := []string{"/a", "/b", "/c.css", "/d.js", "/e.png"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	seen := map[string]bool{}
	for _, v := range got {
		seen[v] = true
	}
	for _, w := range want {
		if !seen[w] {
			t.Fatalf("missing %q in %v", w, got)
		}
	}
}

func TestExtractPathsEmpty(t *testing.T) {
	if got := extractPaths("<html></html>"); len(got) != 0 {
		t.Fatalf("expected empty, got %v", got)
	}
}

func newFilterWithCodes(codes ...int) *Filter {
	return &Filter{validCodes: codes}
}

func TestFilterCodeMatch(t *testing.T) {
	f := newFilterWithCodes(200, 403)
	if !f.codeMatch(200) || !f.codeMatch(403) {
		t.Fatal("expected match 200/403")
	}
	if f.codeMatch(404) {
		t.Fatal("404 should not match")
	}
}

func TestFilterExcludeSize(t *testing.T) {
	f := &Filter{validCodes: []int{200}, excludeSize: 100}
	r := config.ScanResult{StatusCode: 200, Length: 100}
	if f.keep(r, "") {
		t.Fatal("exclude-size should drop matching length")
	}
	r.Length = 101
	if !f.keep(r, "") {
		t.Fatal("non-matching length should keep")
	}
}

func TestFilterFilterString(t *testing.T) {
	f := &Filter{validCodes: []int{200}, filterString: "not found"}
	if f.keep(config.ScanResult{StatusCode: 200}, "page: not found") {
		t.Fatal("filter-string should drop")
	}
	if !f.keep(config.ScanResult{StatusCode: 200}, "ok page") {
		t.Fatal("should keep")
	}
}

func TestFilterMatchString(t *testing.T) {
	f := &Filter{validCodes: []int{200}, matchString: "admin"}
	if f.keep(config.ScanResult{StatusCode: 200}, "no here") {
		t.Fatal("match-string must drop when absent")
	}
	if !f.keep(config.ScanResult{StatusCode: 200}, "admin panel") {
		t.Fatal("should keep when present")
	}
}

func TestFilterTitleFill(t *testing.T) {
	f := &Filter{validCodes: []int{200}, showTitle: true}
	r := config.ScanResult{StatusCode: 200}
	if !f.keep(r, "<title>Hi</title>") {
		t.Fatal("should keep")
	}
}