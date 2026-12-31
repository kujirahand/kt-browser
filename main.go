// ktb は端末で動くテキストブラウザ KTB のエントリポイント。
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/kujirahand/kt-browser/internal/app"
	"github.com/kujirahand/kt-browser/internal/core"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("ktb", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	// flag パッケージは -name と --name の両方を受け付けるので、1回の定義で
	// -no-images / --no-images、-h / --help の両方に対応できる。
	noImages := fs.Bool("no-images", false, "画像を取得・表示しない（起動後に Ctrl+G で切り替えられる）")
	fs.Usage = func() {
		out := fs.Output()
		fmt.Fprintln(out, "使い方: ktb [オプション] [URL または検索語句]")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "オプション:")
		fs.PrintDefaults()
		fmt.Fprintln(out, "  -h, --help")
		fmt.Fprintln(out, "    \tこのヘルプを表示する")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.SetOutput(os.Stderr)
			fs.Usage()
			return 0
		}
		fmt.Fprintln(os.Stderr, "ktb: オプションが不正です")
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "ktb: URL は1つだけ指定してください（検索語句に空白を含めるときは引用符で囲んでください）")
		fs.SetOutput(os.Stderr)
		fs.Usage()
		return 2
	}

	opts := app.Options{NoImages: *noImages}
	if fs.NArg() == 1 {
		if utf8.RuneCountInString(fs.Arg(0)) > app.MaxInputRunes {
			fmt.Fprintf(os.Stderr, "ktb: URL は %d 文字までです\n", app.MaxInputRunes)
			return 2
		}
		var err error
		opts.Start, err = core.ResolveInput(fs.Arg(0), nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ktb: %v\n", err)
			return 2
		}
	}
	if err := app.Run(opts); err != nil {
		fmt.Fprintf(os.Stderr, "ktb: %v\n", err)
		return 1
	}
	return 0
}
