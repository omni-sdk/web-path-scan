package target

import "testing"

func TestNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"域名补http", "example.com", "http://example.com"},
		{"ip端口补http", "192.168.1.1:8080", "http://192.168.1.1:8080"},
		{"保留https", "https://example.com", "https://example.com"},
		{"去尾斜杠", "http://a.com/", "http://a.com"},
		{"去多重尾斜杠", "http://a.com///", "http://a.com"},
		{"空串", "", ""},
		{"仅空格", "   ", ""},
		{"前后空格", "  http://a.com  ", "http://a.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalize(c.in)
			if got != c.want {
				t.Fatalf("normalize(%q)=%q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestParseCommaSeparated(t *testing.T) {
	got, err := Parse("a.com,http://b.com, a.com ,", "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	want := []string{"http://a.com", "http://b.com"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestParseEmpty(t *testing.T) {
	if _, err := Parse("", ""); err == nil {
		t.Fatal("expected error for no targets")
	}
}