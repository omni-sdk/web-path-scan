package scan

import (
	"testing"

	"web-path-scan/internal/probe"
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

// 回归 BUG-1/BUG-2：长度来自 probe.Response.Length，Decide 不再重算
func TestFilterExcludeSize(t *testing.T) {
	f := &Filter{validCodes: []int{200}, excludeSize: 100}
	resp := probe.Response{Code: 200, Length: 100}
	if _, keep := f.Decide("http://a", "/x", resp); keep {
		t.Fatal("exclude-size should drop matching length")
	}
	resp.Length = 101
	if _, keep := f.Decide("http://a", "/x", resp); !keep {
		t.Fatal("non-matching length should keep")
	}
}

func TestFilterFilterString(t *testing.T) {
	f := &Filter{validCodes: []int{200}, filterString: "not found"}
	if _, keep := f.Decide("t", "/x", probe.Response{Code: 200, Body: "page: not found"}); keep {
		t.Fatal("filter-string should drop")
	}
	if _, keep := f.Decide("t", "/x", probe.Response{Code: 200, Body: "ok page"}); !keep {
		t.Fatal("should keep")
	}
}

func TestFilterMatchString(t *testing.T) {
	f := &Filter{validCodes: []int{200}, matchString: "admin"}
	if _, keep := f.Decide("t", "/x", probe.Response{Code: 200, Body: "no here"}); keep {
		t.Fatal("match-string must drop when absent")
	}
	if _, keep := f.Decide("t", "/x", probe.Response{Code: 200, Body: "admin panel"}); !keep {
		t.Fatal("should keep when present")
	}
}

// 回归 BUG-3：showTitle=false 时不填标题，true 时填充
func TestFilterTitleOnlyWhenEnabled(t *testing.T) {
	off := &Filter{validCodes: []int{200}, showTitle: false}
	r1, keep := off.Decide("t", "/x", probe.Response{Code: 200, Body: "<title>Hi</title>"})
	if !keep {
		t.Fatal("should keep")
	}
	if r1.Title != "" {
		t.Fatalf("title must stay empty when -title off, got %q", r1.Title)
	}

	on := &Filter{validCodes: []int{200}, showTitle: true}
	r2, keep2 := on.Decide("t", "/x", probe.Response{Code: 200, Body: "<title>Hi</title>"})
	if !keep2 {
		t.Fatal("should keep")
	}
	if r2.Title != "Hi" {
		t.Fatalf("title should be filled, got %q", r2.Title)
	}
}

// 回归 BUG-1/BUG-2：Decide 输出的 Length 与采集值严格一致
func TestDecideLengthPassthrough(t *testing.T) {
	f := newFilterWithCodes(200)
	for _, n := range []int64{0, 14, 2097188} {
		r, keep := f.Decide("t", "/x", probe.Response{Code: 200, Length: n})
		if !keep {
			t.Fatal("should keep")
		}
		if r.Length != n {
			t.Fatalf("length passthrough broken: got %d want %d", r.Length, n)
		}
	}
}

func TestNeedBody(t *testing.T) {
	if (&Filter{}).NeedBody() {
		t.Fatal("no rules should not need body")
	}
	for _, f := range []*Filter{
		{filterString: "a"}, {matchString: "b"}, {showTitle: true},
	} {
		if !f.NeedBody() {
			t.Fatalf("should need body: %+v", f)
		}
	}
}