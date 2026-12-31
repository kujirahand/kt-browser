package core

import "testing"

func TestHistory(t *testing.T) {
	type step struct {
		op         string // visit, replace, back, forward
		arg        string
		wantURL    string // back/forward の戻り値、visit/replace 後は Current
		wantOK     bool
		canBack    bool
		canForward bool
		wantLen    int
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{
			name: "空の履歴",
			steps: []step{
				{op: "back", wantOK: false},
				{op: "forward", wantOK: false},
			},
		},
		{
			name: "訪問と戻る進む",
			steps: []step{
				{op: "visit", arg: "a", wantURL: "a", wantOK: true, wantLen: 1},
				{op: "visit", arg: "b", wantURL: "b", wantOK: true, canBack: true, wantLen: 2},
				{op: "visit", arg: "c", wantURL: "c", wantOK: true, canBack: true, wantLen: 3},
				{op: "back", wantURL: "b", wantOK: true, canBack: true, canForward: true, wantLen: 3},
				{op: "back", wantURL: "a", wantOK: true, canForward: true, wantLen: 3},
				{op: "back", wantOK: false, canForward: true, wantLen: 3},
				{op: "forward", wantURL: "b", wantOK: true, canBack: true, canForward: true, wantLen: 3},
				{op: "forward", wantURL: "c", wantOK: true, canBack: true, wantLen: 3},
				{op: "forward", wantOK: false, canBack: true, wantLen: 3},
			},
		},
		{
			name: "同一URLの連続は追加しない",
			steps: []step{
				{op: "visit", arg: "a", wantURL: "a", wantOK: true, wantLen: 1},
				{op: "visit", arg: "a", wantURL: "a", wantOK: true, wantLen: 1},
				{op: "visit", arg: "b", wantURL: "b", wantOK: true, canBack: true, wantLen: 2},
				{op: "visit", arg: "b", wantURL: "b", wantOK: true, canBack: true, wantLen: 2},
				{op: "visit", arg: "a", wantURL: "a", wantOK: true, canBack: true, wantLen: 3},
			},
		},
		{
			name: "戻ってから訪問すると進む履歴を切り捨て",
			steps: []step{
				{op: "visit", arg: "a", wantURL: "a", wantOK: true, wantLen: 1},
				{op: "visit", arg: "b", wantURL: "b", wantOK: true, canBack: true, wantLen: 2},
				{op: "visit", arg: "c", wantURL: "c", wantOK: true, canBack: true, wantLen: 3},
				{op: "back", wantURL: "b", wantOK: true, canBack: true, canForward: true, wantLen: 3},
				{op: "back", wantURL: "a", wantOK: true, canForward: true, wantLen: 3},
				{op: "visit", arg: "d", wantURL: "d", wantOK: true, canBack: true, wantLen: 2},
				{op: "forward", wantOK: false, canBack: true, wantLen: 2},
				{op: "back", wantURL: "a", wantOK: true, canForward: true, wantLen: 2},
			},
		},
		{
			name: "戻った位置と同じURLの訪問は進む履歴を残す",
			steps: []step{
				{op: "visit", arg: "a", wantURL: "a", wantOK: true, wantLen: 1},
				{op: "visit", arg: "b", wantURL: "b", wantOK: true, canBack: true, wantLen: 2},
				{op: "back", wantURL: "a", wantOK: true, canForward: true, wantLen: 2},
				{op: "visit", arg: "a", wantURL: "a", wantOK: true, canForward: true, wantLen: 2},
			},
		},
		{
			name: "空の履歴の置換は何もしない",
			steps: []step{
				{op: "replace", arg: "a", wantURL: "", wantOK: false, wantLen: 0},
				{op: "visit", arg: "b", wantURL: "b", wantOK: true, wantLen: 1},
			},
		},
		{
			name: "現在位置の置換は前後の履歴を残す",
			steps: []step{
				{op: "visit", arg: "a", wantURL: "a", wantOK: true, wantLen: 1},
				{op: "visit", arg: "b", wantURL: "b", wantOK: true, canBack: true, wantLen: 2},
				{op: "visit", arg: "c", wantURL: "c", wantOK: true, canBack: true, wantLen: 3},
				{op: "back", wantURL: "b", wantOK: true, canBack: true, canForward: true, wantLen: 3},
				{op: "replace", arg: "b2", wantURL: "b2", wantOK: true, canBack: true, canForward: true, wantLen: 3},
				{op: "back", wantURL: "a", wantOK: true, canForward: true, wantLen: 3},
				{op: "forward", wantURL: "b2", wantOK: true, canBack: true, canForward: true, wantLen: 3},
				{op: "forward", wantURL: "c", wantOK: true, canBack: true, wantLen: 3},
			},
		},
		{
			name: "置換後は新しいURLと同じ訪問を追加しない",
			steps: []step{
				{op: "visit", arg: "a", wantURL: "a", wantOK: true, wantLen: 1},
				{op: "replace", arg: "a2", wantURL: "a2", wantOK: true, wantLen: 1},
				{op: "visit", arg: "a2", wantURL: "a2", wantOK: true, wantLen: 1},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var h History
			for i, s := range tt.steps {
				var got string
				var ok bool
				switch s.op {
				case "visit":
					h.Visit(s.arg)
					got, ok = h.Current()
				case "replace":
					h.ReplaceCurrent(s.arg)
					got, ok = h.Current()
				case "back":
					got, ok = h.Back()
				case "forward":
					got, ok = h.Forward()
				default:
					t.Fatalf("unknown op %q", s.op)
				}
				if got != s.wantURL || ok != s.wantOK {
					t.Errorf("step %d %s: got (%q, %v), want (%q, %v)", i, s.op, got, ok, s.wantURL, s.wantOK)
				}
				if h.CanBack() != s.canBack || h.CanForward() != s.canForward {
					t.Errorf("step %d %s: CanBack=%v CanForward=%v, want %v %v", i, s.op, h.CanBack(), h.CanForward(), s.canBack, s.canForward)
				}
				if h.Len() != s.wantLen {
					t.Errorf("step %d %s: Len=%d, want %d", i, s.op, h.Len(), s.wantLen)
				}
			}
		})
	}
}

func TestHistoryCurrentEmpty(t *testing.T) {
	var h History
	if u, ok := h.Current(); ok || u != "" {
		t.Errorf("Current() = (%q, %v), want (\"\", false)", u, ok)
	}
}
