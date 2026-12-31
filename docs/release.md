# Releasing a new version

[日本語](release-ja.md)

When `scripts/release.sh` pushes a tag, GitHub Actions builds the binaries and publishes them on
[GitHub Releases](https://github.com/kujirahand/kt-browser/releases).
Once published, the installer downloads that version as the latest one.

## Steps

### 1. Get the changes into main

Merge everything you want to release into main and check that CI has passed. Then update your local copy.

```sh
git switch main
git pull --ff-only
```

### 2. Choose the version

Use the form `v0.1.0`. The leading `v` is required.

| Change | Example |
| --- | --- |
| Bug fixes only | `v0.1.0` → `v0.1.1` |
| New features, or changes to how it is used | `v0.1.0` → `v0.2.0` |
| A version to try before the final release | `v0.2.0-rc1` |

The version is embedded from the tag at build time, so you do not need to edit the source code.

### 3. Publish

```sh
scripts/release.sh v0.1.1     # or: just release v0.1.1
```

The script checks the following. If any check fails, it stops without creating a tag.

- You are on the main branch, with no uncommitted changes, and it matches `origin/main`
- The tag does not exist yet
- gofmt, vet, test, race and the builds for every OS pass

Finally it shows the commit to be released and asks for confirmation. Answer `y` to push the tag.
Any other answer cancels.

### 4. Check the release

Publishing takes about 3 minutes after the tag is pushed. You can follow it in the
[Release workflow on Actions](https://github.com/kujirahand/kt-browser/actions/workflows/release.yml).

When it is published, check that the release has these 7 files:

- `kt-browser_darwin_amd64.tar.gz`, `kt-browser_darwin_arm64.tar.gz`
- `kt-browser_linux_amd64.tar.gz`, `kt-browser_linux_arm64.tar.gz`
- `kt-browser_windows_amd64.zip`, `kt-browser_windows_arm64.zip`
- `checksums.txt`

Then install it by following [the README](../README.md#install) and check the version.

```sh
kt-browser --version
```

### 5. Edit the release notes (if needed)

The release notes are generated from the list of merged PRs. You can edit them on the release page on GitHub.

## Trying a pre-release first

When you change the installer or the way binaries are built, it is safer to publish a pre-release first.
Versions containing `-`, such as `-rc1`, are published as a "Pre-release" and do not become the latest version.

```sh
scripts/release.sh v0.2.0-rc1
```

To install a pre-release, specify its version.

```sh
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.sh | KTB_VERSION=v0.2.0-rc1 sh
```

```powershell
# Windows (PowerShell)
$env:KTB_VERSION = 'v0.2.0-rc1'
irm https://raw.githubusercontent.com/kujirahand/kt-browser/main/install.ps1 | iex
Remove-Item Env:KTB_VERSION
```

## When something goes wrong

**`release.sh` stopped at a check:** No tag exists yet. Fix the reported problem and run it again.

**GitHub Actions failed:** The tag has been pushed, but the release has not been published.

- If the cause is temporary, such as a network error, re-run the failed job from the Actions page.
  If a draft is left on the releases page, delete it first.
- If the code needs a fix, fix it on main and publish it as the next version.

**A published version has a problem:** Change it to a pre-release, and the latest version goes back to the previous
final release. Then publish the fix as the next version.

```sh
gh release edit v0.1.1 --prerelease
```

Never move or reuse a published tag. That would produce different binaries with the same version.

## Notes

`install.sh`, `install.ps1`, `scripts/uninstall.sh` and `scripts/uninstall.ps1` are used directly from the main branch,
not from a release. Changes to them reach users as soon as they are merged into main.

To build the distribution files without publishing, run the following. They are written to `dist/`.

```sh
scripts/build-release.sh v0.0.0-dev     # or: just dist v0.0.0-dev
```
