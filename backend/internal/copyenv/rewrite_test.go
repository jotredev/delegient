package copyenv

import (
	"regexp"
	"slices"
	"strconv"
	"testing"
)

var digits = regexp.MustCompile(`\d+`)

// Rewriting a value may only turn a moved port's digits into its new ones.
func FuzzRewriteChangesOnlyPortDigits(f *testing.F) {
	moved := map[int]int{3000: 3100, 4000: 14100}
	for _, seed := range []string{
		"3000",
		"http://localhost:3000,http://localhost:4000",
		"http://localhost:3000,\nhttp://localhost:4000",
		"http://localhost:3000,\r\nhttp://localhost:4000,\r\n\thttp://127.0.0.1:3000",
		"\n\thttp://localhost:3000/3000?p=4000 ,\t localhost:4000\n",
		"\u00a0localhost:3000,\v\flocalhost:4000",
		"postgres://user:3000@localhost:5432/db3000",
		"https://example.com:3000, http://[::1]:4000",
	} {
		f.Add("URLS", seed)
		f.Add("PORT", seed)
	}
	f.Fuzz(func(t *testing.T, name, text string) {
		out := rewrite(name, text, moved)
		before, after := digits.FindAllString(text, -1), digits.FindAllString(out, -1)
		if !slices.Equal(digits.Split(text, -1), digits.Split(out, -1)) || len(before) != len(after) {
			t.Fatalf("%q became %q", text, out)
		}
		for i := range before {
			port, _ := strconv.Atoi(before[i])
			if before[i] != after[i] && strconv.Itoa(moved[port]) != after[i] {
				t.Fatalf("%q became %q", text, out)
			}
		}
	})
}

func TestRewriteMovesEveryPortOfAMultilineList(t *testing.T) {
	for _, separator := range []string{",\n", ",\r\n", ",\t", ",\n\t  "} {
		got := rewrite("ORIGINS", "http://localhost:3000"+separator+"http://localhost:3000", map[int]int{3000: 3100})
		if want := "http://localhost:3100" + separator + "http://localhost:3100"; got != want {
			t.Errorf("separator %q: %q, want %q", separator, got, want)
		}
	}
}
