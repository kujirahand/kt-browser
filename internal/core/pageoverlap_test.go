package core

import "testing"

func TestParsePageOverlap(t *testing.T) {
	for _, c := range []struct {
		src  string
		want int
		bad  bool
	}{
		{"", 1, false},
		{"[ui]\neditor = \"vim\"\n", 1, false},
		{"[ui]\npage_overlap = 3 # 行\n", 3, false},
		{"[ui]\npage_overlap = 0\n", 0, false},
		{"ui.Page_Overlap = 100\n", 100, false},
		{"[http]\npage_overlap = 5\n", 1, false},
		{"[ui]\npage_overlap = 101\n", 0, true},
		{"[ui]\npage_overlap = -1\n", 0, true},
		{"[ui]\npage_overlap = \"2\"\n", 0, true},
		{"[ui\n", 0, true},
	} {
		if got, err := ParsePageOverlap(c.src); got != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %d, %v", c.src, got, err)
		}
	}
}
