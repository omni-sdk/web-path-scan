package main

import "testing"

func TestParseStatusCodes(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []int
	}{
		{"正常", "200,403", []int{200, 403}},
		{"含空格", " 200 , 403 ", []int{200, 403}},
		{"含非法", "200,abc,403", []int{200, 403}},
		{"越界", "200,999,100", []int{200, 100}},
		{"全空默认", "", []int{200, 201, 301, 302, 401, 403, 500}},
		{"全非法默认", "x,y", []int{200, 201, 301, 302, 401, 403, 500}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseStatusCodes(c.in)
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for i := range c.want {
				if got[i] != c.want[i] {
					t.Fatalf("got %v, want %v", got, c.want)
				}
			}
		})
	}
}