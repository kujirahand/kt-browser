//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package app

// lockFile は、ファイルのロックに対応していない環境では何もしない。
func lockFile(string) (func(), error) { return func() {}, nil }
