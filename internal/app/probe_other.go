//go:build !(aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris || zos)

package app

// probeGraphics は、端末への問い合わせに対応していない OS では画像を使わない。
func probeGraphics() graphics { return graphics{} }
