# bulk-encrypted-zip-extractor

[![CI](https://github.com/Mattie112/bulk-encrypted-zip-extractor/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Mattie112/bulk-encrypted-zip-extractor/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2FMattie112%2Fbulk-encrypted-zip-extractor%2Fbadges%2Fcoverage.json)](https://github.com/Mattie112/bulk-encrypted-zip-extractor/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Mattie112/bulk-encrypted-zip-extractor)](https://github.com/Mattie112/bulk-encrypted-zip-extractor/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/Mattie112/bulk-encrypted-zip-extractor/total)](https://github.com/Mattie112/bulk-encrypted-zip-extractor/releases)
[![Go version](https://img.shields.io/github/go-mod/go-version/Mattie112/bulk-encrypted-zip-extractor)](go.mod)
[![License](https://img.shields.io/github/license/Mattie112/bulk-encrypted-zip-extractor)](LICENSE)

A small script that uses 7Z binary to extract multiple zip/rar/7z files getting passwords from a passwords.txt file

# Download

Get the binary for your system from the [releases page](https://github.com/Mattie112/bulk-encrypted-zip-extractor/releases).

# Requirements

- `7zz` binary from https://www.7-zip.org/download.html

# Usage:

- `./bulk-encrypted-zip-extractor <dir_with_archives> <path_to_7zz> <path_to_passwords.txt> [true|false]`

The last argument is optional: `true` deletes successfully extracted archives. Multipart cleanup uses filenames only. For `.7z.001` and `.part1.rar` style sets, duplicate starts, gaps or inconsistent padding cause the tool to keep the set and print a warning. For legacy `.rar` and `.zip` archives, all matching `.rNN` or `.zNN` files are deleted too, even if they are leftovers from another download.

- If `<path_to_7zz>` does not exist, `7zz` is looked up in your `PATH` and then in `<dir_with_archives>`.
- `passwords.txt` holds one password per line. The last line is tried first, and no password is tried last.
- Files are extracted into `<dir_with_archives>`. An output that would overwrite an existing input archive, volume, password file or 7-Zip binary fails the entire archive before any files are moved. Any other file that already exists there is replaced, but only once an archive was extracted completely.
- Split archives (`.7z.001`, `.part1.rar`, `.r00`, `.z01`) are extracted once, starting at the first volume.
- An archive that takes longer than 5 minutes is skipped.
- Passwords are printed, so you can see which one belongs to which archive.
- `./bulk-encrypted-zip-extractor --version` prints the version.

The exit code is `0` if everything was extracted, `1` if something failed and `2` for wrong arguments.

# Compile:

Requires Go 1.27.5 or newer (Go 1.21+ downloads the right toolchain automatically).

- `go build -trimpath .`

# Releasing

On GitHub: **Releases**, *Draft a new release*, create a tag such as `v0.1.0`, Publish. The workflow builds the binaries with the version from the tag and attaches them to the release.

A tag with a suffix, such as `v0.1.0-rc1`, is marked as a pre-release.
