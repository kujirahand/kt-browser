// Package testenv は、テストの実行環境を調べる。テストからだけ使う。
package testenv

import (
	"runtime/debug"
	"slices"
	"testing"
)

// RaceEnabled は、このテストが -race 付きでビルドされたかどうかを返す。
func RaceEnabled() bool {
	info, ok := debug.ReadBuildInfo()
	return ok && slices.Contains(info.Settings, debug.BuildSetting{Key: "-race", Value: "true"})
}

// SkipTimingUnderRace は、処理時間の上限を確かめるテストを -race のときだけ飛ばす。
//
// -race は処理を何倍も遅くするので、上限を超えても計算量が悪化したとは限らず、CI の速さ次第で失敗する。
// 1つの goroutine で計算するだけのテストなので、-race で動かしても競合は見つからない。上限は通常の go test で確かめる。
func SkipTimingUnderRace(t *testing.T) {
	t.Helper()
	if RaceEnabled() {
		t.Skip("処理時間は -race なしで確かめる")
	}
}
