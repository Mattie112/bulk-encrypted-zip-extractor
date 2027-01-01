# bulk-encrypted-zip-extractor

A small script that uses 7Z binary to extract multiple zip/rar/7z files getting passwords from a passwords.txt file

# Download

Get the binary for your system from the [releases page](https://github.com/Mattie112/bulk-encrypted-zip-extractor/releases).

# Requirements

- `7zz` binary from https://www.7-zip.org/download.html

# Usage:

- `./bulk-encrypted-zip-extractor <dir_with_archives> <path_to_7zz> <path_to_passwords.txt> [true|false]`

The last argument is optional: `true` deletes each archive, with all its volumes, after it was extracted.

- `passwords.txt` holds one password per line. The last line is tried first, and no password is tried last.
- Files are extracted into `<dir_with_archives>`. A file that already exists there is replaced, but only once an archive was extracted completely.
- Split archives (`.7z.001`, `.part1.rar`, `.r00`, `.z01`) are extracted once, starting at the first volume.
- An archive that takes longer than 5 minutes is skipped.
- Passwords are printed, so you can see which one belongs to which archive.

The exit code is `0` if everything was extracted, `1` if something failed and `2` for wrong arguments.

# Compile:

Requires Go 1.27.5 or newer (Go 1.21+ downloads the right toolchain automatically).

- `go build -trimpath .`

# Releasing

Releases are made by [release-please](https://github.com/googleapis/release-please), based on the titles of merged pull requests. Use `fix: ...` for a bug fix and `feat: ...` for a new feature; other titles, such as `chore: ...` or `ci: ...`, do not cause a release. Merging the release pull request publishes the version and its binaries.
