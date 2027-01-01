package core

import "testing"

func TestParseCommand(t *testing.T) {
	tests := []struct {
		input   string
		want    Command
		wantErr bool
	}{
		{":q", Command{Kind: CmdQuit}, false},
		{":quit", Command{Kind: CmdQuit}, false},
		{"  :quit  ", Command{Kind: CmdQuit}, false},
		{"q", Command{Kind: CmdQuit}, false},
		{":back", Command{Kind: CmdBack}, false},
		{":forward", Command{Kind: CmdForward}, false},
		{":reload", Command{Kind: CmdReload}, false},
		{":toggle", Command{Kind: CmdToggle}, false},
		{":clear-cache", Command{Kind: CmdClearCache}, false},
		{"clear-cache", Command{Kind: CmdClearCache}, false},
		{":help", Command{Kind: CmdHelp}, false},
		{":help x", Command{}, true},
		{":open https://example.com/", Command{Kind: CmdOpen, URL: "https://example.com/"}, false},
		{":o example.com", Command{Kind: CmdOpen, URL: "example.com"}, false},
		{":open   example.com  ", Command{Kind: CmdOpen, URL: "example.com"}, false},
		{":3", Command{Kind: CmdFollow, Link: 3}, false},
		{":01", Command{Kind: CmdFollow, Link: 1}, false},
		{":120", Command{Kind: CmdFollow, Link: 120}, false},
		{":F1", Command{Kind: CmdField, Field: 1}, false},
		{":f12", Command{Kind: CmdField, Field: 12}, false},
		{":fill F1 a  b ", Command{Kind: CmdFill, Field: 1, Value: "a  b"}, false},
		{":fill 2 F2 x", Command{Kind: CmdFill, Field: 2, Value: "F2 x"}, false},
		{":fill F3", Command{Kind: CmdFill, Field: 3}, false},
		{":submit", Command{Kind: CmdSubmit, Form: 1}, false},
		{":submit 2", Command{Kind: CmdSubmit, Form: 2}, false},
		{":F0", Command{}, true},
		{":F1 x", Command{}, true},
		{":F", Command{}, true},
		{":fill", Command{}, true},
		{":fill python", Command{}, true},
		{":submit 0", Command{}, true},
		{":submit +1", Command{}, true},
		{":submit 1 2", Command{}, true},
		{"", Command{}, true},
		{":", Command{}, true},
		{":unknown", Command{}, true},
		{":Q", Command{}, true},
		{":q now", Command{}, true},
		{":back 2", Command{}, true},
		{":reload x", Command{}, true},
		{":clear-cache x", Command{}, true},
		{":open", Command{}, true},
		{":open a b", Command{Kind: CmdOpen, URL: "a b"}, false},
		{":o  go  言語 ", Command{Kind: CmdOpen, URL: "go  言語"}, false},
		{":open open o", Command{Kind: CmdOpen, URL: "open o"}, false},
		{":o   ", Command{}, true},
		{":find go  言語 ", Command{Kind: CmdFind, Value: "go  言語"}, false},
		{":find", Command{}, true},
		{":bookmark", Command{Kind: CmdBookmark}, false},
		{":bookmark  a  b ", Command{Kind: CmdBookmark, Value: "a  b"}, false},
		{":bookmarks", Command{Kind: CmdBookmarks}, false},
		{":history", Command{Kind: CmdHistory}, false},
		{":history  go  言語 ", Command{Kind: CmdHistory, Value: "go  言語"}, false},
		{":image on", Command{Kind: CmdImage, Value: "on"}, false},
		{":image off", Command{Kind: CmdImage, Value: "off"}, false},
		{":image", Command{}, true},
		{":image yes", Command{}, true},
		{":image on off", Command{}, true},
		{":source", Command{Kind: CmdSource}, false},
		{":source x", Command{}, true},
		{":toc", Command{Kind: CmdTOC}, false},
		{":toc 1", Command{}, true},
		{":theme-list", Command{Kind: CmdThemeList}, false},
		{":theme-list x", Command{}, true},
		{":theme", Command{Kind: CmdTheme}, false},
		{":theme sepia ", Command{Kind: CmdTheme, Value: "sepia"}, false},
		{":theme a b", Command{}, true},
		{":clear-history", Command{Kind: CmdClearHistory}, false},
		{":clear-history x", Command{}, true},
		{":unbookmark", Command{Kind: CmdUnbookmark}, false},
		{":unbookmark 03", Command{Kind: CmdUnbookmark, Link: 3}, false},
		{":unbookmark 0", Command{}, true},
		{":unbookmark x", Command{}, true},
		{":unbookmark 1 2", Command{}, true},
		{":url 03", Command{Kind: CmdURL, Link: 3}, false},
		{":url", Command{}, true},
		{":url 0", Command{}, true},
		{":url x", Command{}, true},
		{":url 1 2", Command{}, true},
		{":url 99999999999999999999999", Command{}, true},
		{":browser", Command{Kind: CmdExternal}, false},
		{":external 03", Command{Kind: CmdExternal, Link: 3}, false},
		{":browser 0", Command{}, true},
		{":browser https://h.test/", Command{}, true},
		{":browser 1 2", Command{}, true},
		{":download", Command{Kind: CmdDownload}, false},
		{":dl", Command{Kind: CmdDownload}, false},
		{":download 03", Command{Kind: CmdDownload, Link: 3}, false},
		{":dl 1", Command{Kind: CmdDownload, Link: 1}, false},
		{":download https://h.test/a.zip", Command{Kind: CmdDownload, URL: "https://h.test/a.zip"}, false},
		{":download 0", Command{}, true},
		{":wrap", Command{Kind: CmdWrap}, false},
		{":wrap on", Command{}, true},
		{":copy", Command{Kind: CmdCopy}, false},
		{":copy 03", Command{Kind: CmdCopy, Link: 3}, false},
		{":copy 0", Command{}, true},
		{":copy x", Command{}, true},
		{":copy 1 2", Command{}, true},
		{":0", Command{}, true},
		{":-1", Command{}, true},
		{":3 4", Command{}, true},
		{":3a", Command{}, true},
		{":99999999999999999999999", Command{}, true},
	}
	for _, tt := range tests {
		got, err := ParseCommand(tt.input)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseCommand(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			continue
		}
		if err != nil && err.Error() == "" {
			t.Errorf("ParseCommand(%q) returned empty error message", tt.input)
		}
		if got != tt.want {
			t.Errorf("ParseCommand(%q) = %+v, want %+v", tt.input, got, tt.want)
		}
	}
}
