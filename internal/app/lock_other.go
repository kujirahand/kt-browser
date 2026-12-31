//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package app

// lockFile は、ファイルのロックに対応していない環境（Solaris など）では何もしない。複数の ktb が同時に保存すると、片方の Cookie が失われることがある。
func lockFile(string) (func(), error) { return func() {}, nil }
