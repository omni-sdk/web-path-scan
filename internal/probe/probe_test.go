package probe

import "testing"

func TestExtractTitle(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"简单", "<title>Hello</title>", "Hello"},
		{"大小写", "<TITLE>Hi</TITLE>", "Hi"},
		{"带属性", `<title id="x">Page</title>`, "Page"},
		{"压缩空白", "<title>  a   b  </title>", "a b"},
		{"无标题", "<html></html>", ""},
		{"空标题", "<title></title>", ""},
		{"多行", "<title>\n  L1\n  L2\n</title>", "L1 L2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ExtractTitle(c.in)
			if got != c.want {
				t.Fatalf("ExtractTitle(%q)=%q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestExtractTitleTruncate(t *testing.T) {
	long := make([]byte, 200)
	for i := range long {
		long[i] = 'x'
	}
	got := ExtractTitle("<title>" + string(long) + "</title>")
	if len(got) != 120 {
		t.Fatalf("expected 120, got %d", len(got))
	}
}
