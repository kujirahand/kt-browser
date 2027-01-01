package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFormatJSON(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"\ufeff" + `{"b":1.0,"a":[1,{"x":null}],"b":1e400,"e":[ ],"o":{}}`,
			"{\n  \"b\": 1.0,\n  \"a\": [\n    1,\n    {\n      \"x\": null\n    }\n  ],\n  \"b\": 1e400,\n  \"e\": [],\n  \"o\": {}\n}"},
		{`"{,:}\" [x"`, `"{,:}\" [x"`},
		{` true `, `true`},
		{`"\u65e5\u672C\ud83d\ude00"`, `"日本😀"`},
		// 制御文字・向きを変える文字・片方だけのサロゲート・ASCII は、エスケープのまま残す
		{`"\u001b\u202e\ud83d\u0022\u0041"`, `"\u001b\u202e\ud83d\u0022\u0041"`},
		{`"\\u65e5"`, `"\\u65e5"`},
	} {
		got, ok := FormatJSON([]byte(tt.src))
		if !ok || string(got) != tt.want {
			t.Errorf("FormatJSON(%s) = %v\n got %s\nwant %s", tt.src, ok, got, tt.want)
		}
		if !json.Valid(got) {
			t.Errorf("FormatJSON(%s) は正しい JSON でない", tt.src)
		}
	}
	for _, src := range []string{"", "{", `{"a":1,}`, "{}{}", `{"a":1}` + "\n" + `{"a":2}`} {
		if _, ok := FormatJSON([]byte(src)); ok {
			t.Errorf("FormatJSON(%q) が成功した", src)
		}
	}
}

// 深い入れ子に要素が並んでも、字下げで出力がふくれ上がらない。
func TestFormatJSONLimitsIndent(t *testing.T) {
	const depth = 9000
	src := strings.Repeat("[", depth) + strings.Repeat("1,", 1<<20) + "1" + strings.Repeat("]", depth)
	got, ok := FormatJSON([]byte(src))
	if !ok || len(got) > len(src)+2*MaxCells {
		t.Errorf("ok=%v len=%d", ok, len(got))
	}
}
