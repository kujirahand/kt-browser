package core

import "testing"

func TestParseWatch(t *testing.T) {
	for s, want := range map[string]Command{
		"watch":       {Kind: CmdWatch},
		"watch off":   {Kind: CmdWatch, Value: "off"},
		"watch 5":     {Kind: CmdWatch, Seconds: 5},
		"watch 86400": {Kind: CmdWatch, Seconds: 86400},
	} {
		if got, err := ParseCommand(s); err != nil || got != want {
			t.Errorf("%q = %+v, %v", s, got, err)
		}
	}
	for _, s := range []string{"watch 0", "watch 4", "watch 86401", "watch -30", "watch +30", "watch 1.5", "watch x", "watch 30 40", "watch off 1", "watch 99999999999999999999"} {
		if got, err := ParseCommand(s); err == nil {
			t.Errorf("%q = %+v", s, got)
		}
	}
}
