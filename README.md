# kt-browser (KTB)

[日本語](README-ja.md)

KTB is a small text-mode web browser for the terminal, written in Go.
It fetches a page, renders the HTML as wrapped text with numbered links, and
lets you browse with the keyboard or the mouse. Input that does not look like a
URL is sent to DuckDuckGo Lite as a search.

This is **stage 1**: reading pages and following links. It also shows
[images](#images) in supporting terminals. Forms, cookies and i18n are not
implemented yet (see [Roadmap](#roadmap)).

## Install

macOS / Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.ps1 | iex
```

This downloads the binary for your OS and CPU (amd64 / arm64) from the
[latest release](https://github.com/kujirahand/kt-browser/releases/latest) and installs it as a command named
`kt-browser`. It does not need administrator rights. Run it again to update to the latest version.

```sh
kt-browser https://example.com
```

- It is installed in `~/.local/bin` on macOS / Linux, and in `%LOCALAPPDATA%\Programs\kt-browser` on Windows.
- If that directory is not in your PATH, the installer adds it: to your shell's startup file (such as `.zshrc`) on
  macOS / Linux, and to your user environment variables on Windows.
- If `irm` fails to connect in an old Windows PowerShell 5.1, run this first (also when uninstalling):
  `[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12`
- The download is installed only if its SHA-256 checksum matches.
- The binaries are not signed by the developer. So that the OS does not block the downloaded file, the installer
  removes the macOS quarantine attribute or the Windows "downloaded from the internet" mark, from the `kt-browser`
  file only. It does not change system-wide security settings.

Environment variables change what the installer does:

| Variable | Meaning |
| --- | --- |
| `KTB_VERSION` | Version to install (e.g. `v0.1.0`) |
| `KTB_INSTALL_DIR` | Where to install (absolute path) |
| `KTB_NO_MODIFY_PATH` | Set to `1` to leave PATH unchanged |

Example: `curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.sh | KTB_VERSION=v0.1.0 sh`

### Uninstall

macOS / Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/uninstall.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/uninstall.ps1 | iex
```

This removes the command and the PATH setting that the installer added. If you installed with `KTB_INSTALL_DIR`,
set the same value when uninstalling.

## Build and run

Requires Go 1.27.5 or later (pinned in go.mod so builds use a toolchain with the latest standard-library security fixes).

```sh
go mod tidy          # first time only, to fill in go.sum
go build -o ktb .
./ktb https://example.com
```

With [just](https://github.com/casey/just):

```sh
just build                      # go build -o ktb .
just test                       # go test ./...
just run https://example.com    # go run . https://example.com
```

Usage (the command is named `kt-browser` when installed with the installer):

```text
ktb [options] [URL or search words]

  -no-images, --no-images   start with images off (they are not fetched)
  -version, --version       show the version
  -h, --help                show help
```

If no URL is given, KTB starts in URL input mode. KTB needs a terminal; when no
terminal is available it prints an error and exits with status 1.

## Screen

```text
Title | https://example.com/               <- top bar
...page text, links shown as [01]link...   <- body
[●] Reload  [←] Back  [→] Forward  [i] URL/Search  [:] Command  [q] Quit [Full page] status
```

(The actual labels in the bottom bar are in Japanese.) Bottom bar buttons and
links in the body can be clicked with the mouse. The bottom bar shows
`[本文のみ]` (main content only) or `[ページ全体]` (full page); clicking it toggles
the mode.

## Keys

| Key | Action |
| --- | --- |
| `Ctrl+Q`, `q` | Quit |
| `Ctrl+L`, `i` | Enter a URL or search words |
| `Ctrl+P`, `←` | Back |
| `Ctrl+N`, `→` | Forward |
| `Ctrl+R` | Reload |
| `Ctrl+T` | Toggle main content only / full page |
| `Ctrl+G`, `Ctrl+I` | Turn images on / off |
| `Esc` | Cancel input and return to the page |
| `k` / `j`, `↑` / `↓` | Scroll one line |
| `h` / `l`, `PageUp` / `PageDown` | Scroll one screen |
| `Home` / `End` | Top / bottom of the page |
| two digits (e.g. `0` `7`) | Follow link `[07]` (a non-digit key after the first digit cancels) |
| `:` or `：` | Command mode |
| mouse wheel | Scroll |

In URL / command input: `Enter` submits, `Esc` cancels, `←` `→` `Home` `End`
(`Ctrl+A` / `Ctrl+E`) move the cursor, `Backspace` / `Delete` delete, `Ctrl+U`
clears the line.

## Confirming possible credentials

Before sending your input to the search service or a site, KTB checks whether it contains credentials such as
`username:password@host`.

- Clear cases without spaces, such as `lookup user:secret@example.com`, are rejected with an error and not sent.
- When KTB cannot tell, as with `bob: my secret @example.com` or `std::vector @ cppreference`, it asks
  「認証情報を含む可能性があります。…へ送信しますか？ (y/N)」 ("This may contain credentials. Send it to …?").
  Press `y` to send. Any other key cancels (`Ctrl+Q` quits).
- Once you approve a URL, reload, back and forward do not ask again until you quit. The approval does not apply to
  redirect targets.

Credentials entered as `https://user:password@host/` are used for Basic authentication with that site.
Links in pages are never confirmed: those that look like they contain credentials cannot be opened.

## Commands

Type `:` then a command and press `Enter`. The leading `:` is optional.

| Command | Action |
| --- | --- |
| `:back` | Back |
| `:forward` | Forward |
| `:reload` | Reload |
| `:toggle` | Toggle main content only / full page |
| `:open URL`, `:o URL` | Open a URL (or search) |
| `:NUMBER` (e.g. `:12`, `:123`) | Follow the link with that number |
| `:q`, `:quit` | Quit |

## Images

In terminals that support images, each image is shown below its `[画像: description]`
label. Support is detected at startup, using one of these methods:

- the kitty graphics protocol with Unicode placeholders (kitty, Ghostty)
- Sixel (terminals that report Sixel support)

In other terminals the page is shown as text only, and images are not fetched.

- PNG, JPEG, GIF (first frame only) and WebP are supported.
- Up to 50 images are fetched per page, in the background. Images larger than 5 MB
  or 25 megapixels, or smaller than 32 pixels on either side, are not shown.
- Images are shrunk to fit the screen width (up to 200 columns) and 20 rows.
  Images in a table are shown below the table.
- Opening a page also connects to the sites that host its images. Use `Ctrl+G` or
  `--no-images` to turn images off; `[画像OFF]` is then shown in the bottom bar.
- Credentials in image URLs are not sent, and image URLs that look like they
  contain credentials are not fetched.
- Inside tmux, images are shown only when tmux supports Sixel, and the terminal
  running tmux must support it too.

## Roadmap

| Stage | Content | Status |
| --- | --- | --- |
| 1 | Fetch and render pages, links, history, commands | **done** |
| 2 | Forms | not implemented |
| 3 | Cookies | not implemented |
| 4 | Images | **done** |
| 4 | Better content extraction, table layout | not implemented |
| 5 | i18n | not implemented |

## Limitations

- Only `http` and `https` URLs.
- Only HTML (`text/html`, `application/xhtml+xml`) and plain text (`text/plain`).
  Other content types are rejected.
- Page bodies larger than 5 MB are rejected (measured after transport decompression, both before and after charset decoding).
- The body is converted to UTF-8 using the `charset` in `Content-Type`, or,
  if absent, the BOM or `<meta charset>` in the HTML (Shift_JIS, EUC-JP, etc.
  are supported).
- No JavaScript. `<meta http-equiv="refresh">` is followed up to 5 times
  (ignored inside `<template>`).
- Jumping to in-page anchors (`#...`) is not supported yet.
- Long lines in `<pre>` are not wrapped; horizontal scrolling is not supported,
  so they are cut off at the right edge of the screen.
- Fetching a page (including redirects and meta refresh) times out after
  15 seconds in total. Rendering after the fetch is not included in this
  budget, but is bounded by fixed size limits. Key input is not accepted
  while loading.
- Very large pages are truncated at 100,000 lines; only the first 10,000 links
  are numbered.
- HTML with elements nested more than 512 levels deep is shown in a simplified,
  text-only view: links and images are not available, and content nested too deeply is
  omitted.

## License

[MIT](LICENSE)
