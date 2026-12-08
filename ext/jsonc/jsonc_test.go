package jsonc

import "testing"

func TestNormalizeCoordinateParity(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"terminal newline inside block comment", "[1,\n/* tail\n", "[1,\n"},
		{"earlier newline inside unclosed block comment", "[1,/* one\ntwo\n", "[1,\n"},
		{"terminal newline after closed block comment", "[1,/* one\ntwo */]\n", "[1\n]\n"},
		{"terminal newline inside line comment", "[1,// one\n", "[1,\n"},
		{"escaped delimiters in strings", `["a\"//b","/*",/* c */]`, `["a\"//b","/*"]`},
		{"backslash and quote before comment", `["a\\",/* c */"x"]`, `["a\\","x"]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(Normalize([]byte(tc.input))); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
