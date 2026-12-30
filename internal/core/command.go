package core

import (
	"fmt"
	"strconv"
	"strings"
)

// CommandKind はコマンドの種類。
type CommandKind int

const (
	CmdQuit CommandKind = iota + 1
	CmdBack
	CmdForward
	CmdReload
	CmdToggle
	// CmdOpen は URL を開く。
	CmdOpen
	// CmdFollow はリンク番号を辿る。
	CmdFollow
)

// Command は解析済みのコマンド。
type Command struct {
	Kind CommandKind
	URL  string // CmdOpen のときの引数（未正規化）
	Link int    // CmdFollow のときのリンク番号（1以上）
}

// ParseCommand は ":q" ":open URL" ":12" などのコマンド文字列を解析する。
// 先頭の ":" は省略できる。
func ParseCommand(s string) (Command, error) {
	fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(s), ":"))
	if len(fields) == 0 {
		return Command{}, fmt.Errorf("コマンドが空です")
	}
	name, args := fields[0], fields[1:]

	noArgs := func(kind CommandKind) (Command, error) {
		if len(args) > 0 {
			return Command{}, fmt.Errorf(":%s に引数は指定できません", name)
		}
		return Command{Kind: kind}, nil
	}

	switch name {
	case "q", "quit":
		return noArgs(CmdQuit)
	case "back":
		return noArgs(CmdBack)
	case "forward":
		return noArgs(CmdForward)
	case "reload":
		return noArgs(CmdReload)
	case "toggle":
		return noArgs(CmdToggle)
	case "open", "o":
		if len(args) != 1 {
			return Command{}, fmt.Errorf(":%s には URL を1つ指定してください", name)
		}
		return Command{Kind: CmdOpen, URL: args[0]}, nil
	}

	if isDigits(name) {
		n, err := strconv.Atoi(name)
		if err != nil || n < 1 {
			return Command{}, fmt.Errorf("リンク番号が不正です: %s", name)
		}
		if len(args) > 0 {
			return Command{}, fmt.Errorf(":%s に引数は指定できません", name)
		}
		return Command{Kind: CmdFollow, Link: n}, nil
	}
	return Command{}, fmt.Errorf("不明なコマンドです: %s", name)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
