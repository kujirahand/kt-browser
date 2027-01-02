# kt-browser

[日本語](README-ja.md)

KTB is a small text-mode web browser for the terminal, written in Go.
It fetches a page, renders the HTML as wrapped text with numbered links, and
lets you browse with the keyboard or the mouse. Input that does not look like a
URL is sent to DuckDuckGo Lite as a search ([you can change the search engine](#search-engines)).

You can read pages, follow links and submit [forms](#forms). It also shows
[images](#images) in supporting terminals. It saves [cookies](#cookies), so you stay logged in. You can [search within a page](#find-in-page) and
keep [bookmarks](#bookmarks). The screen is available in [four languages](#display-language).

Besides web pages, KTB can also format and show a Markdown file on your computer, so you can use it as a
[Markdown viewer](#use-as-a-markdown-viewer).

Screenshots of pages opened in KTB are available in the [Gallery](docs/gallery.md).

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
- The installer and uninstaller show their messages in Japanese or English. They choose in the same way as
  [KTB itself](#display-language), but do not read the configuration file, and use English for any other language.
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
curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/scripts/uninstall.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/scripts/uninstall.ps1 | iex
```

This removes the command and the PATH setting that the installer added. If you installed with `KTB_INSTALL_DIR`,
set the same value when uninstalling.
Saved [cookies](#cookies), the [browsing history](#browsing-history), the [cache](#cache) and the [configuration file](#configuration-file), including
[bookmarks](#bookmarks), are not removed.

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
ktb [options] [URL or search words | -]

  -continue, --continue     open the page that was open when KTB last quit
  -dump, --dump             write the page text and a list of links to standard output without opening the terminal UI
  -format format            input format for stdin '-' (auto / html / markdown / json / feed / text)
  -no-cache, --no-cache     do not use the cache
  -no-images, --no-images   start with images off (they are not fetched)
  -version, --version       show the version
  -h, --help                show help
```

Pass `-` to view a document read from standard input in the terminal UI. After it opens, you can scroll, search within the page,
and follow links as usual. When `-format` is omitted (or `auto`), KTB detects HTML, [JSON, feeds](#json-and-feeds) or plain text automatically. Use
`-format markdown` (or `md`) to render Markdown. The 5 MiB limit applies to the input and the converted document,
including HTML generated from Markdown.

```sh
cat doc.html | kt-browser -
cat README.md | kt-browser -format md -
cat notes.txt | kt-browser -format text -
curl -s https://api.example.com/items | kt-browser -
```

With `--dump`, KTB writes the formatted text to standard output without opening the terminal UI, for use in scripts and pipes.
The text is followed by a list of the numbers and URLs of the links in it (omitted when there are no links).

```sh
kt-browser --dump https://example.com > page.txt
cat README.md | kt-browser --dump -format md - | grep KTB
```

```text
# News

A new version is out. See 01the changes for details.

Links:
01 https://example.com/changes
```

- The output covers the same part of the page as the "Main only" view, without wrapping lines. Images are not fetched.
- If the page cannot be fetched, or the server returns an HTTP error (such as 404), nothing is written to standard output; the
  reason goes to standard error and the exit status is 1. Invalid arguments, such as a missing URL, exit with status 2.
- Input that may contain credentials and would need confirmation is not sent, because KTB cannot ask; the exit status is 1.
- A document from standard input has no URL of its own, so its relative links are listed as placeholder URLs starting with
  `https://ktb.invalid/`.
- Saved cookies, the cache and the browsing history are neither read nor written. Pages that need a login are fetched logged out.

With `--continue`, KTB opens the page that was open when it last quit, at the position where you were reading.

```sh
kt-browser --continue
```

- It uses the [browsing history](#browsing-history). If KTB quit on a page that is not recorded there (the start page, the result of
  a submitted form, an error page and so on), or did not quit normally (for example, the terminal was closed), the newest page in
  the history is opened.
- If there is no history, or `save_history = false` is set, the usual front page is opened.
- "Back" returns to the start page. It cannot be combined with a URL, search words or `-` (exit status 2).

If no URL is given, KTB shows a start page with a search box and more. To show another page, set the [front
page](#front-page). The start page and the READMEs are built into KTB, so they open without a connection. Type a URL or search
words in the search box (`F1`) and press `Enter` to open it right away. Without `--dump`, KTB needs a terminal; when no
terminal is available it prints an error and exits with status 1.

## Screen

```text
Title | https://example.com/               <- top bar
...page text, links shown as 01link...     <- body
[←]Back [i]URL [a]Cursor [:]Cmd [q]Quit [Main only] status         35%
```

Headings (`<h1>` to `<h6>`) are shown in bold on a colored band across the screen. In the default [color theme](#color-settings), it is magenta for `<h1>`, teal for `<h2>`
and gray for `<h3>` and below. The number of leading `#` marks is the level (`## Heading` for `<h2>`).

The right end of the bottom bar shows your position in the page (`0%` at the top, `100%` at the bottom). It is hidden
when the page fits on one screen or when the status leaves no room.

Bottom bar buttons and links in the body can be clicked with the mouse. The
bottom bar shows `[Main only]` or `[Full page]`; clicking it toggles the mode.

## Keys

| Key | Action |
| --- | --- |
| `Ctrl+Q`, `q` | Quit |
| `Ctrl+L`, `i` | Enter a URL or search words |
| `u` | Edit the URL of the current page and open it. A URL that contains credentials such as a password cannot be edited |
| `Ctrl+P`, `b`, `←` | Back |
| `Ctrl+N`, `n`, `→` | Forward (during [find in page](#find-in-page), `n` goes to the next match) |
| `Ctrl+R` | Reload |
| `Ctrl+T` | Toggle main content only / full page |
| `Ctrl+G` | Turn images on / off |
| `w` | Toggle wrapping of long lines in `<pre>` |
| `Esc` | Cancel input and return to the page. Ends find in page. Cancels loading |
| `k` / `j`, `↑` / `↓` | Scroll one line |
| `h` / `l`, `PageUp` / `PageDown` | Scroll one screen, keeping one line of the previous screen (change it with [`page_overlap`](#configuration-file)) |
| `Space` | Scroll down one screen |
| `g` / `G`, `Home` / `End` | Top / bottom of the page |
| `[` / `]` | Go to the previous / next [heading](#headings-and-table-of-contents) |
| two digits (e.g. `0` `7`) | Follow link `07`. On pages with 100 or more links, numbers are shown as `001`, so type three digits (e.g. `0` `0` `7`). A non-digit key cancels. For links numbered 1000 or higher, use `:NUMBER` |
| `f` then a number (e.g. `f` `1`) | Operate form field `F1` (same as clicking it). When a longer number is possible, as with `1` on a page with 12 fields, press `Enter` to accept. Any other key cancels |
| `m` and a number (e.g. `m` `1`) | [Enlarge image `m1`](#enlarge-and-save-images), only while images are numbered with `:image-show` |
| `/` | [Find in page](#find-in-page) |
| `a` | Toggle [cursor mode](#select-and-copy): move the cursor to choose where to start selecting, or press `Enter` on a link or form field to open or operate it |
| `v` / `V` | Start [selecting](#select-and-copy) characters / lines |
| `:` or `：` | Command mode |
| mouse wheel | Scroll |
| drag | [Select](#select-and-copy) |
| point at a link | Show its URL at the bottom of the screen without opening it (only in terminals that report pointer movement) |

In URL / command input: `Enter` submits, `Esc` cancels, `←` `→` `Home` `End`
(`Ctrl+A` / `Ctrl+E`) move the cursor, `Backspace` / `Delete` delete, `Ctrl+U`
clears the line.

While entering a URL, a command or a phrase to find, press `↑` and `↓` to recall previous input. Each has its own history of up to 100
entries. Keep pressing `↓` to return to what you were typing.

- The history is not saved to a file, and is gone when you quit KTB.
- Input in form fields, `:fill` values, input that may contain credentials, and commands with errors are not remembered.

While loading takes time, an animation such as `⠹ Loading` is shown at the start of the title bar at the top of the screen.

Press `Esc` while a page is loading to cancel it and stay on the current page. `Ctrl+Q` quits. Other input is carried out after
loading finishes. Input during a form POST is discarded, so that the form is not sent twice. Even if you cancel a POST, the
server may already have received it.

Pasted text goes into the current input. If you paste while viewing a page, KTB opens the URL input and puts the text
there. In both cases, nothing is sent until you press `Enter`. Line breaks inside the pasted text become spaces
(they are kept when [editing a textarea](#editing-a-textarea)).
Your terminal must support bracketed paste. This is not supported on Windows, where pasted text is treated as
individual key presses.

## Find in page

Press `/`, type the text and press `Enter` (or use `:find TEXT`). KTB highlights the text in the current page and moves to
the first match below the top of the screen. The bottom bar shows the count, such as `Match 3/12`.

| Key | Action |
| --- | --- |
| `n` | Next match (after the last one, back to the first) |
| `N` | Previous match |
| `Esc` | End the search |

- Upper and lower case are treated as the same. Full-width and half-width characters are treated as different.
- Text that wraps onto the next line or has a link inside is also found. Link and field numbers are not searched.
- In the main-content view, only the main content is searched. To include navigation and so on, switch to the full page
  with `Ctrl+T`.
- Opening another page ends the search. Only the first 10,000 matches are used.
- When long `<pre>` lines are not wrapped (`w`), matches in the part cut off at the right edge are counted, even though they are not
  visible.

## Headings and table of contents

Press `]` to go to the next heading and `[` to go to the previous one. In the middle of a section, `[` returns to the heading of that
section. The bottom bar shows the heading, such as `Heading 3/12: Title`.

Type `:toc` to list the headings of the page in document order. The number of `#` marks and the indentation show the level
(on a narrow screen, the indentation is reduced, or the level is shown as `h2`).

| Key | Action |
| --- | --- |
| `j` / `k`, `↓` / `↑` | Select an item |
| `l` / `h`, `PageDown` / `PageUp` | Move one screen |
| `g` / `G`, `Home` / `End` | First / last item |
| `Enter`, click | Go to the heading |
| `Esc`, `q` | Close the table of contents |

- Headings without an `id` work too. When only the main content is shown, only the headings on display are included (switch with
  `Ctrl+T`).
- Opening the table of contents does not leave the page or use the network. Moving to a heading is not added to the back history.
- Headings inside the cells of tables shown with aligned columns are not included.

## Select and copy

Drag over the page with the mouse to select text. With the keyboard:

1. Press `a` to enter cursor mode. The cursor appears at the first character on the screen, or at the current match if [find in
   page](#find-in-page) shows one.
2. Move the cursor to where you want to start, and press `v` (characters) or `V` (lines) to start selecting.
3. Move to the end and press `y` to copy to the clipboard.

If you skip `a` and press `v` or `V`, the selection starts right away at the position described in step 1.

| Key | Action |
| --- | --- |
| `h` `j` `k` `l`, arrow keys | Move the cursor |
| `0` or `^` / `$`, `Home` / `End` | Start / end of the line |
| `g` / `G` | Top / bottom of the page |
| `[` / `]` | Previous / next [heading](#headings-and-table-of-contents) |
| `Space`, `PageDown` / `PageUp` | Move one screen |
| `v` / `V` | Start selecting characters / lines, or switch between them. If already in that mode, restart from the cursor |
| `o` | Move the other end |
| `y` | Copy |
| `Enter` | Copy while selecting; in cursor mode on a link or form field, open the link or operate the field |
| `a` | Leave cursor mode (when not selecting) |
| `Esc`, `q` | End the selection. If you started with `a`, this returns to cursor mode; press it again to leave |

- Lines wrapped to the screen width are joined without a line break. Link and field numbers and control characters are left out.
- In cursor mode, clicking the page moves the cursor there instead of opening links.
- Dragging to the edge of the screen scrolls while selecting. Links and fields open when you release the button without dragging.
- `:copy` copies the URL of the current page, and `:copy 12` the URL of link 12. URLs that may contain credentials cannot be
  copied.
- KTB copies with `pbcopy` on macOS, PowerShell on Windows, and `wl-copy`, `xclip` or `xsel` on Linux. If none is available, or over
  SSH, it uses the copy feature of the terminal (OSC 52), which works only in terminals that support it, up to about 74 KB.
- To use the selection of the terminal itself, hold `Shift` or `Option` while dragging in most terminals.

## Open in another browser

Pages that need JavaScript, PDFs and others that KTB cannot show can be opened in the default browser of the OS. Type `:browser`
for the current page, or `:browser 12` for link 12.

- KTB uses `open` on macOS, `rundll32` on Windows and `xdg-open` on Linux.
- It does not work over SSH or on Linux without a display. Copy the URL with `:copy` instead.
- URLs that may contain credentials cannot be opened. Cookies in KTB are not passed on.

## Bookmarks

`:bookmark` adds the current page to the bookmarks. You can add a memo, as in `:bookmark read later`.
`:bookmarks` shows the list, where you open a page by its link number or by
clicking it. The 10 newest ones can also be shown on the [start page](#front-page).

To remove a bookmark, type `:unbookmark` on that page, or give the link number in the list, as in `:unbookmark 3`.

Bookmarks are saved in `[bookmark]` in the [configuration file](#configuration-file) `~/.config/kt-browser/config.toml`. Each one
takes one line, so you can also edit them directly.

```toml
[bookmark]
0 = {"title" = "example", "url" = "https://example.com", "memo" = "hoge"}
1 = {"title" = "example2", "url" = "https://example.com/2", "memo" = ""}
```

- The list is ordered from the highest number (newest) to the lowest. A new bookmark gets the number after the highest one in
  use. Removing a bookmark does not change the other numbers.
- Inside `{ }`, KTB also reads `:` as the separator, as in `"title": "example"`, but the correct TOML form is `=`.
- Adding or removing a bookmark changes only the lines in `[bookmark]`; other settings and comments are kept. If the file cannot
  be read as TOML, KTB shows an error and does not change it.
- A URL that may contain credentials cannot be added, so that it is not left in the file. This includes a URL you opened by
  answering `y` to a [confirmation](#confirming-possible-credentials).
- The start page, the help and the READMEs cannot be added. You can have up to 2,000 bookmarks.

## Browsing history

KTB records the pages you open, so that you can find and reopen them even after quitting.

- `:history` lists them by date, newest first. Open a page by its link number or by clicking it.
- With words, as in `:history go language`, it shows only the pages whose title or URL contains all of the words, ignoring case.
  You can also use the search box on the list page.
- `:clear-history` clears the whole history. Single entries cannot be removed. The back and forward history of the running KTB is kept.

### Resuming where you left off

When you leave a page or quit KTB, the reading position is saved in the history. Opening the same page again, even after a restart,
shows it from that position. Press `g` to go to the top.

- After the screen width changes, KTB counts the characters of the text to show the same place as closely as possible. The
  main content / full page view is also restored.
- A URL with `#...` goes to that place instead. Going back and forward and reloading work as before.
- Positions are not saved for pages that are not recorded in the history. `:clear-history` removes them too. With
  `save_history = false`, they are kept only until you quit.
- The position may be off if the page has changed. If KTB ends without a quit command, for example because the terminal is
  closed, the position of the page then shown is not saved.

### Where the history is saved

The history is saved in `~/.local/share/ktb/history.jsonl` (permissions `0600`). Set `KTB_HISTORY_FILE` to change the path.

- The newest 2,000 entries are kept. The list shows up to 200, so use words to find older ones.
- Each URL is kept only once, for the last time you opened it. The part after `#` is not saved. Going back or forward and reloading
  are not recorded.
- Result pages of the search service are recorded too, so the phrases you searched for remain.
- URLs that may contain credentials are not recorded. This includes URLs you opened by answering `y` to a
  [confirmation](#confirming-possible-credentials), the pages they redirect to, and URLs with values such as `token=…` or
  `password=…`. URLs that cannot be recognized by their form, such as `/reset/abc123`, are recorded.
- Results of a POST, error pages (such as 404), URLs over 2,048 bytes, and the start page, the help and the like are not recorded either.
- To keep the history out of files, set `save_history = false` in `[ui]` of the [configuration file](#configuration-file). The list
  still works until you quit. Entries already saved are not removed, so run `:clear-history` first.
- If the specified file is not a history file, KTB shows an error and does not overwrite it.

## Confirming possible credentials

Before sending your input to the search service or a site, KTB checks whether it contains credentials such as
`username:password@host`.

- Clear cases without spaces, such as `lookup user:secret@example.com`, are rejected with an error and not sent.
- When KTB cannot tell, as with `bob: my secret @example.com` or `std::vector @ cppreference`, it asks
  `This may contain login information. Send it to …? (y/N)`.
  Press `y` to send. Any other key cancels (`Ctrl+Q` quits).
- Once you approve a URL, reload, back and forward do not ask again until you quit. The approval does not apply to
  redirect targets or links in pages.

Credentials entered as `https://user:password@host/` are used for Basic authentication with that site.
Links in pages are never confirmed: those that look like they contain credentials cannot be opened.

## Commands

Type `:` then a command and press `Enter`. The leading `:` is optional.
Pressing `:` lists the commands with descriptions, and the list narrows as you type (on a short screen, only the names are shown on one
line). Click a command to run it; if it needs an argument, you can type the rest.

Press `Tab` to complete a command name (`:his` becomes `:history`). If several commands match, the part they share is filled in, and
pressing `Tab` again goes through them. `Shift+Tab` goes backward. For `:theme` and `:image`, the argument is completed too. Completion
only fills in text; press `Enter` to run the command.

Type `:help` to show all keys and commands as a page. Go back to
return to the page you were reading.

| Command | Action |
| --- | --- |
| `:help` | List keys and commands |
| `:back` | Back |
| `:forward` | Forward |
| `:reload` | Reload |
| `:toggle` | Toggle main content only / full page |
| `:wrap` | Toggle wrapping of long lines in `<pre>` |
| `:image on`, `:image off` | Turn images on / off |
| `:image-show` | Number the images to [enlarge or save one](#enlarge-and-save-images) (enter it again to hide the numbers) |
| `:theme`, `:theme NAME` | Switch to the next (named) [color theme](#color-settings) |
| `:theme-list` | List the color themes |
| `:open URL`, `:o URL` | Open a URL (or search, e.g. `:open go language`) |
| `:save-md`, `:save-text` | [Save the current page](#saving-pages) as Markdown or text. You can give a file, as in `:save-md memo.md` |
| `:watch SECONDS` (e.g. `:watch 30`), `:watch off` | [Refresh](#auto-refresh) the current page at a fixed interval, or stop |
| `:toc` | Show the [table of contents](#headings-and-table-of-contents) |
| `:find TEXT` | [Find in page](#find-in-page) |
| `:NUMBER` (e.g. `:12`, `:123`) | Follow the link with that number |
| `:FNUMBER` (e.g. `:F1`) | Operate a form field (same as clicking it) |
| `:fill FNUMBER VALUE` (e.g. `:fill F1 python`) | Set the value of a form field |
| `:submit`, `:submit N` | Submit the first (Nth) form of the page |
| `:bookmark`, `:bookmark MEMO` | Add the current page to the [bookmarks](#bookmarks) |
| `:bookmarks` | Show the list of bookmarks |
| `:unbookmark`, `:unbookmark N` | Remove the bookmark of the current page (of link N) |
| `:history`, `:history TEXT` | Show the [browsing history](#browsing-history) (matching the text) |
| `:clear-history` | Clear all saved browsing history |
| `:url N` | Show the URL of link N at the bottom of the screen without opening it |
| `:copy`, `:copy N` | [Copy](#select-and-copy) the URL of the current page (of link N) |
| `:browser`, `:browser N` | Open the current page (link N) in [another browser](#open-in-another-browser). Same as `:external` |
| `:download`, `:dl` | Save the current page, a link (`:dl 1`), or a URL (`:dl https://...`) to a file |
| `:source` | Show the [source](#page-source) of the current page (HTML, JSON or XML) |
| `:clear-cache` | Clear all saved cache entries |
| `:q`, `:quit` | Quit |

## Saving pages

`:save-md` saves the current page as Markdown, and `:save-text` saves it as formatted text. The location of the saved file is shown at the
bottom of the screen.

- What is saved is what you are viewing (main content or whole page); switch with `Ctrl+T`. Nothing is fetched again.
- Without a destination, the file goes to `download_dir` in the [configuration file](#configuration-file) (default `~/Downloads`), named after the
  page title. You can give a file, as in `:save-md ~/memo/news.md`, or a folder, as in `:save-md .`. Relative paths start from the folder
  where you started KTB.
- An existing file is never overwritten; a number is added instead, as in `news (1).md`.
- Markdown keeps headings, lists, links, images, quotes, emphasis, code and tables. Pages other than HTML, such as JSON, go into a code
  block.
- Text has the same form as [`--dump`](#build-and-run), with a list of links at the end.
- Values you typed into forms are not saved (Markdown leaves out the fields too).

## Auto refresh

Type `:watch 30` to reload the current page every 30 seconds. The interval can be from 5 to 86400 seconds (one day).
While it is on, `[Refresh 30s]` is shown at the bottom of the screen.

- To stop, press `Esc`, type `:watch off` or click `[Refresh 30s]`. It also stops when you move to another page.
- Your place in the page is kept. If loading fails, the page stays as it is with an error, and KTB tries again at the next interval.
- While you are typing, selecting, using find in page or [numbering images](#enlarge-and-save-images), and while a form has values you entered, KTB waits so that nothing is lost
  (`[Refresh paused]` is shown).
- Pages are refreshed with GET; submitted forms (POST) are not sent again. A URL opened after confirming possible credentials cannot be
  refreshed automatically.

## Page source

Type `:source` to show the HTML of the current page, or JSON or a feed (XML) before formatting, on the whole screen. Tags and line breaks are kept as they are, and only lines wider
than the screen are wrapped. When you close it, you return to the same place in the page.

| Key | Action |
| --- | --- |
| `h` `j` `k` `l`, arrow keys | Move the cursor |
| `Space`, `PageDown` / `PageUp` | Move one screen |
| `0` or `^` / `$`, `Home` / `End` | Start / end of the line |
| `g` / `G` | Top / bottom of the source |
| `/` | Search for text. `n` goes to the next match, `N` to the previous one |
| `:LINE` | Go to that line |
| `Esc`, `q` | Close |

- It is read-only. It shows what has already been fetched, so it does not use the network.
- The text is converted to UTF-8. Content added later by JavaScript is not included.
- It is not available for plain text pages.

## Main content and tables

KTB opens a page showing its main content only. Press `Ctrl+T` to switch to the full page.

- The main content is a non-empty `<main>`, or an element with `role="main"`, or otherwise the whole page.
- In every case, navigation, footers and sidebars are removed. Only the headings are kept from headers.

A horizontal rule (`<hr>`) is shown as a line across the screen, except inside table cells.

A link to a place within the page (`#...`) scrolls there without loading the page again, and going back returns to
where you were. If the place is outside the main content, KTB switches to the full page.

Tables are shown with aligned columns, separated by box-drawing lines (`│` `─` `┼`). If these characters are set to be
two columns wide (environment variable `RUNEWIDTH_EASTASIAN=1`), `|` `-` `+` are used instead.

- A table wider than the screen is shown as `column: value`, one line per cell. A header row containing links or fields is also shown as it is.
  If the table has no column names, its cells are joined with ` │ ` and wrapped.
- A cell that spans rows is shown only in its first row when the columns are aligned, and in every row in the `column: value` form.
- A table that contains another table, or one without column names that arranges headings, lists and so on, is treated as
  page layout, and its content is shown as ordinary text.

## Ruby text

Ruby text (`<ruby>`), such as readings of kanji, is shown in the form `漢字(かんじ)`. The form is the same whether or not the page
includes its own parentheses (`<rp>`).

To leave out ruby text and read only the base text, write the following in the [configuration file](#configuration-file). It takes
effect the next time KTB starts.

```toml
[ui]
show_ruby = false
```

- While ruby text is left out, find in page also finds `漢字` in words split by ruby text, such as `漢(かん)字(じ)`.
- [`:save-text` and `:save-md`](#saving-pages) save the page in the same form as the screen. `--dump` always includes ruby text.

## Forms

Fields inside a `<form>` are shown with numbers such as `F1` and `F2`. To operate a field, press `f` and then
its number (e.g. `f` `1`), click it, or type a command such as `:F1`.

| Display | Field | When operated |
| --- | --- | --- |
| `F1q: ____` | Text, password and so on | Opens an edit line at the bottom (`Enter` to accept, `Esc` to cancel) |
| `F1q: ____` | Textarea | Opens the [editor](#editing-a-textarea) (`Ctrl+S` to accept, `Esc` to cancel) |
| `F2[x] name` | Checkbox | Toggles it |
| `F3(●) name=value` | Radio button | Selects it |
| `F4name: item` | Select | Switches to the next item |
| `F5[Submit]` | Submit button | Submits the form |
| `F6name: (no file selected)` | File | Chooses a [file to send](#sending-files) |

- To set a select with `:fill`, give the value or the label of an item.
- `:submit` submits the form as if its first submit button was pressed, or refuses if that button is disabled. Forms are counted from the top of the page in
  the current view mode, including those scrolled off the screen.
- Values you enter are kept when you change the view mode or the screen width, and are lost when you open another page (going back or forward restores non-password values).
- Reloading a page opened with POST fetches the same URL with GET instead of submitting again.

### Sending files

Operating a file field lets you type the path of a file at the bottom of the screen. Paths starting with `~/` work, and so do paths entered by
dragging a file onto the terminal. You can also use `:fill F6 ~/photo.jpg`.

- The name of the chosen file is shown. Nothing is sent yet. Operate the field again to change the file, or empty the path and press
  `Enter` to clear it.
- The file is read when you submit, and sent with the other fields as `multipart/form-data`. The site receives only the name and contents
  of the file, not its folder.
- If a file cannot be read, KTB shows the reason and does not submit the form.
- Each field takes one file, and up to 100 MB in total can be sent at once.
- Files are not sent from an https page to an unencrypted (http) destination.

### Editing a textarea

Operating a textarea switches the whole screen to an editor where you can write several lines. The available keys are
shown at the bottom.

| Key | Action |
| --- | --- |
| `Ctrl+S` | Accept and return to the page (this only fills in the field; it does not submit the form) |
| `Esc` | Cancel and return to the page |
| `Ctrl+X` | Finish editing. If there are changes, choose whether to accept (`y`) or discard (`n`) them |
| `Enter`, `Tab` | Insert a line break or a tab |
| `↑` `↓` `←` `→` (`Ctrl+P` `Ctrl+N` `Ctrl+B` `Ctrl+F`), click | Move the cursor |
| `PageUp` / `PageDown` (`Ctrl+Y` / `Ctrl+V`) | Move by one screen |
| `Home` / `End` (`Ctrl+A` / `Ctrl+E`) | Move to the start or end of the line |
| `Ctrl+K` | Cut the line (press repeatedly to cut several lines together) |
| `Ctrl+U` | Paste the cut lines |
| `Ctrl+Z`, `Alt+U` | Undo |
| `Ctrl+T` | Switch to [vi-style keys](#vi-style-keys) |
| `Ctrl+Q` | Quit KTB |

- If you press `Esc` or `Ctrl+Q` after making changes, KTB asks whether to discard them. Press `y` to discard. Any other key
  returns to the editor (pressing `Ctrl+Q` again quits).
- Line breaks and tabs in text pasted from the terminal are kept.
- You can write up to 65,536 characters. Typed or pasted text that exceeds the limit is not inserted.
- To avoid losing unfinished text, keys shared by the other screens, such as `Ctrl+L` (URL input) and `Ctrl+R` (reload), do
  nothing here. `Ctrl+P` and `Ctrl+N` move the cursor instead of moving between pages.

### vi-style keys

While editing, press `Ctrl+T` or click `[Ctrl+T]vi mode` at the bottom to switch to vi (Vim) style keys. Press it again to
return to the nano-style keys. Your unfinished text is kept, and the next textarea you open uses the same style.
To start with vi-style keys, write `editor = "vim"` under `[ui]` in the [configuration file](#configuration-file).

| Type | Keys |
| --- | --- |
| Start typing | `i` `a` `I` `A` `o` `O` (`Esc` returns to normal mode) |
| Move | `h` `j` `k` `l` `w` `b` `e` `0` `^` `$` `gg` `G` `gj` `gk`, `Ctrl+F` `Ctrl+B` `Ctrl+D` `Ctrl+U` |
| Delete, change, copy | `d` `c` `y` with a movement (such as `dw`), `dd` `cc` `yy` `x` `X` `D` `C` `s` `S` `Y` `r` `J` |
| Paste | `p` `P` |
| Search | `/`, then the words and `Enter`. `n` moves to the next match and `N` to the previous one |
| Go to a line | `:12` (line 12), `:$` (last line) |
| Undo, redo | `u`, `Ctrl+R` |
| Accept | `Ctrl+S`, `:wq` `:x` `ZZ` (`:w` fills in the field and continues editing) |
| Cancel | `:q` (asks if there are changes), `:q!` `ZQ` (without asking) |

- You can add a count, as in `3j` and `2dd`.
- In insert mode, all the nano-style keys except `Esc` and `Alt+U` work. A terminal cannot tell a character typed with `Alt` from
  one typed after `Esc`, so it works as a normal mode command. To undo while inserting, use `Ctrl+Z`.
- Like searching in a page, `/` ignores case. Regular expressions are not supported. After the last match, it continues from the top.
- The top right corner shows the current line and the number of lines. A line wrapped at the edge of the screen counts as one.
- Visual mode, searching backward with `?`, repeating with `.`, and text objects such as `iw` are not supported.
- Normal mode commands do not work while an input method for Japanese or other languages is on.

### Protecting what you enter

To protect passwords and other secrets:

- Passwords are shown as `●` both in the page and in the edit line. `:fill` refuses them because the command line is visible.
- A form with a password field is not submitted with GET, because the password would end up in the URL, the history and
  server logs. It is not submitted from an https page to an http address either.
- On an http page, KTB asks before sending a password without encryption (except to `localhost`).
- Values of a GET form become part of the URL, so they are shown in the top bar and elsewhere.
- If the text you entered looks like credentials, KTB asks before sending it, as described in
  [Confirming possible credentials](#confirming-possible-credentials).
- Responses that forward the submitted data to another site (307 / 308) are not followed. Within the same site, the data is sent again.

## Cookies

Cookies received from a site are sent back to the same site in later requests (pages, form submissions, images and
redirects).

- They are saved in `~/.local/share/ktb/cookies.txt` (Netscape format, permissions `0600`). The Python version of ktb uses the same
  file.
- To change the path, set `cookie_file` in `[http]` of the [configuration file](#configuration-file) or the environment variable
  `KTB_COOKIE_FILE`. The environment variable wins if both are set. Existing cookies are not moved; copy the file to the new
  location to keep them.
- If the value of `cookie_file` is invalid, KTB does not save to the default location either. It shows the reason and keeps
  cookies in memory until it quits.
- Session cookies without an expiry are saved too, so logins survive a restart. To clear them, quit KTB and delete the
  file. Cookies expire after 400 days at most.
- A cookie without `Domain` is sent only to the same host. A cookie whose `Domain` is a public suffix, such as `co.uk` or
  `github.io`, is refused.
- Cookies are not attached to a POST from a form on another site (to prevent CSRF), even with `SameSite=None`.
- No cookies are exchanged for images hosted on another site (to prevent tracking).
- You can run several KTBs at once. If two of them change the same cookie, the one received later is kept.
- Permissions `0600` apply to macOS, Linux and so on. On Windows, the file inherits the permissions of its folder.
- If saving keeps failing while KTB receives a very large number of cookies, some of the changes may not be saved.
- If cookies cannot be saved, KTB shows the reason in the status area and keeps them in memory until it quits. It does not
  overwrite the specified file if it is not a cookie file.

There is no feature to list or edit cookies.

## Cache

KTB caches pages and images in memory and on disk so pages open right away.

- Going back and forward keeps recent pages in memory (up to 16 pages or 32 MB in total) together with their rendered view, restoring the page, scroll position and non-password form inputs at once without network requests.
- Opening the same URL again reuses the cached response without connecting while it is fresh according to `Cache-Control` or `Expires` (5 minutes for pages and 1 hour for images when unspecified). Once expired, if `ETag` or `Last-Modified` is present, KTB sends a conditional request and skips downloading the body on `304 Not Modified`.
- Decoded and scaled images are also cached in memory so, while they are fresh, revisiting pages with the same images neither re-fetches nor re-decodes them.
- Reloading with `Ctrl+R` (`:reload`) bypasses the cache, fetches the latest response from the server and updates the cache. Submitting a form with POST also invalidates cached pages for that origin.
- Disk cache files are stored in the standard user cache directory (`~/Library/Caches/ktb` on macOS, `~/.cache/ktb` on Linux, `%LOCALAPPDATA%\ktb` on Windows, with `0700` / `0600` permissions), up to 500 entries or 64 MB. Set `KTB_CACHE_DIR` to change the directory.
- Responses with `Cache-Control: no-store` are never cached, not even for going back and forward. Responses that moved to another URL through a redirect or meta refresh are not cached either. Responses involving cookies, authentication or `Cache-Control: private`, and those for URLs you confirmed sending, are kept only in memory for the current session and are never written to disk.
- Run `:clear-cache` to delete all memory and disk cache entries, or start with `--no-cache` to disable caching completely.

## Images

In terminals that support images, each image is shown below its `[画像: description]`
label. Support is detected at startup, using one of these methods:

- the kitty graphics protocol with Unicode placeholders (kitty, Ghostty, Rex)
- Sixel (terminals that report Sixel support)

In other terminals the page is shown as text only, and images are not fetched.

- PNG, JPEG, GIF (first frame only) and WebP are supported.
- CSS [background images](#background-images) are shown too, as `[Background image]`.
- Up to 50 images are fetched per page, in the background. Images larger than 5 MB
  or 25 megapixels, or smaller than 32 pixels on either side, are not shown.
- Images are shrunk to fit the screen width (up to 200 columns) and 20 rows.
  Images in a table are shown below the table.
- Opening a page also connects to the sites that host its images. Use `Ctrl+G`, `:image off`, or
  `--no-images` to turn images off; `[Images OFF]` is then shown in the bottom bar.
- Credentials in image URLs are not sent, and image URLs that look like they
  contain credentials are not fetched.
- Inside tmux, images are shown only when tmux supports Sixel, and the terminal
  running tmux must support it too.

### Background images

Images set with `url(...)` in the CSS `background` and `background-image` properties are shown as `[Background image]` at the start of
the element, and work like other images. If the element has an `aria-label`, it is shown as `[Background image: description]`.

- The background images shown are those set in `style` attributes and in `<style>` elements in the page.
- They are not shown if the element or one of its ancestors is hidden with `display: none`. Pages that list the same photo cropped
  for several screen widths show just one of them. Text and `<img>` images are shown even with `display: none`.
- To find out what is hidden, KTB also fetches CSS in other files (`<link rel="stylesheet">`) for pages with background images: up to
  30 files and 16 MB in total per page, waiting at most 5 seconds. Files that cannot be fetched are ignored. Background images set in
  those files are not shown, since most are decoration. `@import` is not followed. Nothing is fetched while images are off,
  except that `:image-show` fetches the CSS, even with images off or on a terminal without image support, so that hidden images are not numbered.
- `@media` conditions are checked as if on a 1280×800 screen with a light color scheme, whatever the size of the terminal.
- In `<style>`, tag names, classes, ids and descendant combinations such as `main .hero` are supported. Selectors with `>`, `:hover`,
  `::before` and the like, and rules inside `@supports` and other at-rules, are ignored. If several background rules match an element,
  the last one is used.
- Up to 20 different images are shown per page, counted separately from `<img>` images. Backgrounds of tables and rows are shown above
  the table.
- The same image is shown only once per page. Images that cannot be fetched (such as `data:` URLs) are not shown. Position and size
  are ignored.
- [`:save-md`](#saving-pages) keeps them as images.

### Enlarge and save images

Type `:image-show` to put numbers such as `m1` and `m2` before the image descriptions. Press `m` `1`, or click the number, to show that
image as large as fits on the screen. Its description (`alt`) is shown below it.

| Key | Action |
| --- | --- |
| `d` | Save the image to the [download folder](#configuration-file) |
| `Esc`, `q` | Close the image and return to the same place |

- On pages with 10 or more different images, numbers are shown as `m01`, so type two digits: `m` `0` `1`.
- The numbers stay after you close the image, so you can pick another one. Press `Esc` or type `:image-show` to hide them. They also
  disappear when you move to another page.
- In terminals without image support, you can still pick an image by number to read its description or save it.
- When images are off, only the image you pick is fetched and shown.
- Up to 50 different images are numbered per page, plus up to 20 [background images](#background-images). Repeated images share one number.
- Images longer than 1,200 pixels on a side are shrunk to 1,200 pixels for display. The original image is saved.

## Display language

Messages, buttons and the help text are shown in English (`en`), Japanese (`ja`), Chinese (`zh`) or Korean (`ko`). KTB uses
the first of these that names a supported language, and English if none does:

1. `language` in the [configuration file](#configuration-file)
2. The environment variables `LANGUAGE`, `LC_ALL`, `LC_MESSAGES`, `LANG` and `LC_CTYPE`, in this order
3. The display language of Windows (on Windows only)

Error details from the operating system or the network are not translated. In every language, `y` is the key that answers yes
to a confirmation.

## Configuration file

The configuration file is `~/.config/kt-browser/config.toml`. KTB works without it, and creates it when you add the first
bookmark.

```toml
[ui]
language = "en"
FrontPage = "https://example.com"
cursor_mode = false
save_history = true
editor = "nano"
page_overlap = 1
show_ruby = true
download_dir = "~/Downloads"

[search]
default = "https://lite.duckduckgo.com/lite/?q=%s"
w = "https://en.wikipedia.org/w/index.php?search=%s"

[color]
link = "blue"
link_label_fg = "231"
link_label_bg = "26"

[http]
user_agent = "Mozilla/5.0 (compatible; ktb)"
accept_language = "ja,en;q=0.8"
timeout = 30
proxy = "http://127.0.0.1:8080"
cookie_file = "~/.local/share/ktb/cookies.txt"

[bookmark]
0 = {"title" = "example", "url" = "https://example.com", "memo" = "hoge"}
```

| Setting | Content |
| --- | --- |
| `language` in `[ui]` | [Display language](#display-language): `en`, `ja`, `zh` or `ko` |
| `FrontPage` in `[ui]` | [Front page](#front-page): a URL or a Markdown file |
| `cursor_mode` in `[ui]` | Set to `true` to start pages in [cursor mode](#select-and-copy) (default `false`) |
| `save_history` in `[ui]` | Set to `false` to keep the [browsing history](#browsing-history) out of files (default `true`) |
| `editor` in `[ui]` | Keys used when you start [editing a textarea](#editing-a-textarea): `nano` (default) or `vim` |
| `page_overlap` in `[ui]` | Lines of the previous screen kept when you [scroll one screen](#keys): a whole number from `0` to `100` (default `1`). `0` keeps none |
| `show_ruby` in `[ui]` | Set to `false` to leave out [ruby text](#ruby-text) and show only the base text (default `true`) |
| `download_dir` in `[ui]` | Folder where downloaded files are saved (default `~/Downloads`) |
| `[search]` | [Search engines](#search-engines): the default one, and others chosen by input such as `w words` |
| `[color]` | [Color settings](#color-settings): the theme and individual colors |
| `user_agent` in `[http]` | User-Agent header sent with HTTP requests (uses KTB's default when unset) |
| `accept_language` in `[http]` | `Accept-Language` header sent to sites. `"ja,en;q=0.8"` asks for Japanese first, then English (not sent when unset) |
| `timeout` in `[http]` | Time limit in seconds for fetching a page, including redirects and meta refresh: a whole number from `1` to `3600` (default `15`). It also applies to each image, but not to downloads and form submissions in `multipart/form-data` (at least 5 minutes) |
| `proxy` in `[http]` | URL of a [proxy](#proxy) |
| `cookie_file` in `[http]` | File where [cookies](#cookies) are saved (default `~/.local/share/ktb/cookies.txt`). Paths starting with `~/` and absolute paths also work; others are relative to the folder of the configuration file. Put Windows paths in single quotes, as in `'C:\Users\me\cookies.txt'` |
| `[bookmark]` | [Bookmarks](#bookmarks) |

- If the environment variable `XDG_CONFIG_HOME` is set, KTB uses `$XDG_CONFIG_HOME/kt-browser/config.toml`. To use another file,
  set its path in `KTB_CONFIG_FILE`.
- The former location, `~/.config/ktb/config.toml`, is no longer read. If you set the language there, move it to the new file.
- The location is the same on Windows (`.config` in your user folder).
- [Cookies](#cookies), the [browsing history](#browsing-history) and the [cache](#cache) are saved in other places.

### Search engines

Input that does not look like a URL is sent to a search engine, which you can change in `[search]`. Each value is the URL of the search
results, with `%s` where the search words go.

```toml
[search]
default = "https://www.bing.com/search?q=%s"
w = "https://en.wikipedia.org/w/index.php?search=%s"
gh = "https://github.com/search?q=%s"
```

- `default` is the default search engine. Without it, KTB uses DuckDuckGo Lite.
- Any other name chooses a search engine when written at the start of the input. In the example, `w whale` searches Wikipedia. Names are
  case-sensitive.
- `w` alone, and input that looks like a URL, work as before. Names can be used in the address bar, `:open`, the search box of the
  start page and the command line argument.
- Write `%s` in the path of the URL or after `?`. The words are encoded automatically, so symbols and any language can be typed as is.
- [Confirmation of possible credentials](#confirming-possible-credentials) works the same way for every search engine.
- If a value cannot be read, KTB shows an error instead of searching, so that your words are not sent to an engine you did not choose.
  URLs still open.

### Proxy

Set `proxy` in `[http]` to a URL to send all traffic (pages, images and downloads) through that proxy. `--dump` uses it too.

- `http://`, `https://`, `socks5://` and `socks5h://` are supported. The scheme is required: `127.0.0.1:8080` alone does not work.
- If the proxy needs a login, write `http://user:password@proxy.example:8080`. Write symbols in the password in encoded form, such as
  `%40` for `@`. The password stays in the configuration file as it is, so keep others from reading the file.
- When unset, KTB follows the environment variables `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY`. When set, these variables, including
  `NO_PROXY`, are not used, and requests to `localhost` also go through the proxy.
- If the setting cannot be read, KTB shows an error and does not connect, so that it never bypasses the proxy by accident.

### Color settings

Type `:theme` while browsing to switch to the next color theme, or choose one by name, as in `:theme sepia`. The theme you
choose is saved as `theme` in `[color]` in the configuration file and used the next time you start KTB. Type `:theme-list` to see the
themes and which one is in use.

Saving changes only the value of `theme`; comments and other settings are left as they are. If the configuration file cannot be read
or written, KTB shows the reason, and the theme lasts until you quit. You can also write `theme` yourself, as shown below.

| Name | Colors |
| --- | --- |
| `default` | Keeps the terminal's own text and background colors (default) |
| `light` | White background |
| `dark` | Dark background |
| `soft` | Dark gray background with reduced contrast |
| `sepia` | Paper-like sepia background |

```toml
[color]
theme = "sepia"
```

You can also change colors one by one with the settings below. They are applied on top of `theme`, and stay in effect after you switch with
`:theme`.

```toml
[color]
theme = "dark"
link = "#ffcc00"
selection_bg = "#5f87af"
```

| Setting | Content | Color in `default` |
| --- | --- | --- |
| `text_fg`, `text_bg` | Text and background of the page | terminal's colors |
| `link` | Link text | `"blue"` |
| `link_label_fg`, `link_label_bg` | Text and background of link numbers (and form field labels) | `"231"` (white), `"26"` (blue) |
| `heading_fg`, `heading_bg` | Text and background of headings. The background becomes the same for all levels | `"231"`, a color for each level |
| `top_bar_fg`, `top_bar_bg` | Text and background of the top bar | `"231"`, `"17"` (navy) |
| `bottom_bar_fg`, `bottom_bar_bg` | Text and background of the bottom bar | `"16"` (black), `"252"` (light gray) |
| `selection_fg`, `selection_bg` | Text and background of the selection | `"16"`, `"153"` (light blue) |
| `match_fg`, `match_bg` | Text and background of phrases found in the page | `"16"`, `"222"` (yellow) |
| `current_match_fg`, `current_match_bg` | Text and background of the current match | `"16"`, `"208"` (orange) |

Write each value as a string: a color name (`"blue"`, `"cyan"`, `"white"`, `"black"`, etc.), a hex color (`"#005f87"`, `"#0f8"`), a 256-color palette index (`"0"`–`"255"`), or `"default"` for the terminal's default color. Unrecognized values are ignored, and the color of the theme is used. The 16 basic colors (names such as `"blue"`, and `"0"`–`"15"`) depend on your terminal's color theme.

### Front page

`FrontPage` in `[ui]` is the page to open when KTB starts without a URL.

| Value | Action |
| --- | --- |
| `"https://example.com"` | Load that page. Going back returns to the standard start page |
| `"home.md"` | Use your own Markdown file (`.md`, `.markdown`) as the start page. Paths starting with `~/` and absolute paths also work; others are relative to the folder of the configuration file |
| not set | Show the standard start page ([docs/FrontPage.md](docs/FrontPage.md), or [docs/FrontPage-ja.md](docs/FrontPage-ja.md) in Japanese) |

You can put these variables in the Markdown file. Write each one alone on its line.

| Variable | Shows |
| --- | --- |
| `{{$searchbox}}` | Search box. It also accepts URLs |
| `{{$bookmarks}}` | The 10 newest [bookmarks](#bookmarks), without a heading |
| `{{$keys}}` | List of the main keys |
| `{{$readme}}` | Links to the READMEs |

Example:

```markdown
# My page

{{$searchbox}}

## Bookmarks

{{$bookmarks}}
```

- Supported syntax: headings, paragraphs, lists without nesting, tables, code, bold and links (`[name](URL)`). Start the URL with `https://`.
- After editing the file, press `Ctrl+R` to show the changes. It can be up to 256 KB.
- Write Windows paths in single quotes, such as `'C:\Users\me\home.md'`.
- If the setting is wrong, KTB shows the reason and the standard start page.

### Use as a Markdown viewer

Set `FrontPage` in the [configuration file](#configuration-file) to the Markdown file you want to read, and start `kt-browser`
without a URL.

```toml
[ui]
FrontPage = "~/notes/memo.md"
```

Headings and tables are formatted, and you can follow links and [search within the page](#find-in-page). While editing the file in
an editor, press `Ctrl+R` to read it again. The supported syntax and the size limit are the same as for the [front page](#front-page).
Image syntax and relative links to other Markdown files are not supported.

You cannot open a file on your computer from the command line or the address bar, as in `kt-browser memo.md`, but you can pipe it
to standard input (`cat memo.md | kt-browser -format md -`). Markdown files on the
web are not formatted: those served as `text/plain` (such as Raw on GitHub) are shown as they are.

## JSON and feeds

JSON on the web (such as `application/json`) is shown indented. Characters written like `\u65e5` are shown as readable characters (`日`).

RSS (0.9x, 1.0 and 2.0) and Atom feeds are shown as a list of articles. Each article has its title, date and an excerpt (up to 200
characters), and the title is a link to the article. Articles are headings, so [moving between headings and the table of
contents](#headings-and-table-of-contents) work too. The list shows the first 2,000 articles.

Anything that cannot be read as valid JSON or as a feed, and XML that is not a feed, is shown as it is. Use `:source` to see
the content before formatting. JSON and feeds from standard input (`-`) are shown in the same way. If KTB does not detect them, use
`-format json` or `-format feed`.

## Roadmap

| Stage | Content | Status |
| --- | --- | --- |
| 1 | Fetch and render pages, links, history, commands | **done** |
| 2 | Forms | **implemented** |
| 3 | Cookies | **implemented** |
| 4 | Images, better content extraction, table layout | **implemented** |
| 5 | i18n | **implemented** |

## Limitations

- Only `http` and `https` URLs.
- Only HTML (`text/html`, `application/xhtml+xml`), plain text (`text/plain`), JSON (`application/json`, `text/json`,
  `application/*+json`), and feeds and other XML (`application/rss+xml`, `application/atom+xml`, `application/rdf+xml`,
  `application/xml`, `text/xml`). Other content types are rejected.
- Page bodies larger than 5 MB are rejected (measured after transport decompression, both before and after charset decoding).
- The body is converted to UTF-8 using the `charset` in `Content-Type`, or,
  if absent, the BOM, `<meta charset>` in the HTML or `encoding` in the XML
  declaration (Shift_JIS, EUC-JP, etc. are supported).
- No JavaScript. `<meta http-equiv="refresh">` is followed up to 5 times
  (ignored inside `<template>`).
- Forms are sent as `application/x-www-form-urlencoded` in UTF-8, or as `multipart/form-data` when the form asks for it. Reset buttons, `type="button"` buttons
  and changing a multiple select are not supported. Fields outside a `<form>` are used only when they name a form with
  the `form` attribute.
- A form that could not be read completely (over 500 fields on a page, or over 1,000 options in a select) cannot be submitted.
  Neither can a malformed form in a table when KTB cannot tell which fields belong to it, for example because an SVG on
  the page contains input fields.
- In the simplified view and in plain text, links to a place within a page (`#...`) can only go to the top (`#` and `#top`).
- Long lines in `<pre>`, such as code, are wrapped to the screen width, with `↳` at the start of each continued line (left out when
  copying). If this breaks a drawing made of characters, turn wrapping off with `w` or `:wrap`. Horizontal scrolling is not
  supported, so the lines are then cut off at the right edge of the screen.
- Fetching a page (including redirects and meta refresh) times out after
  15 seconds in total (change it with `timeout` in the [configuration file](#configuration-file)). Rendering after the fetch is not included in this
  budget, but is bounded by fixed size limits. While loading, you can only cancel
  (`Esc`) or quit (`Ctrl+Q`).
- Very large pages are truncated at 100,000 lines; only the first 10,000 links
  are numbered.
- HTML with elements nested more than 512 levels deep is shown in a simplified,
  text-only view: links and images are not available, and content nested too deeply is
  omitted.

## License

[MIT](LICENSE)
