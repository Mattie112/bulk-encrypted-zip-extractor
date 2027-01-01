package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as a fake 7zz, so the tests need no real one.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_7ZZ") == "1" {
		os.Exit(fake7zz(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fake7zz accepts the password "right". Like the real one, it leaves an empty
// file behind when the password is wrong. The archive's text lists the files in it.
func fake7zz(args []string) int {
	password := strings.TrimPrefix(args[1], "-p")
	out := strings.TrimPrefix(args[2], "-o")
	content, err := os.ReadFile(args[4])
	if err != nil {
		return 2
	}
	if string(content) == "slow" {
		time.Sleep(time.Minute)
	}
	for _, name := range strings.Fields(string(content)) {
		target := filepath.Join(out, name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return 2
		}
		data := "extracted"
		if password != "right" {
			data = ""
		}
		if err := os.WriteFile(target, []byte(data), 0o644); err != nil {
			return 2
		}
	}
	if password != "right" {
		return 2
	}
	if strings.HasSuffix(args[4], ".7z.001") {
		fmt.Printf("\n--\nPath = %s\nType = Split\nVolumes = 2\n----\n", args[4])
	}
	return 0
}

func newFakeExtractor(t *testing.T, passwords ...string) extractor {
	t.Helper()
	t.Setenv("FAKE_7ZZ", "1")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return extractor{binPath: self, dir: t.TempDir(), passwords: passwords, timeout: 30 * time.Second}
}

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func assertContent(t *testing.T, dir, name, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s contains %q, want %q", name, got, want)
	}
}

func assertNoTempDirs(t *testing.T, dir string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(dir, ".extracting-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) > 0 {
		t.Errorf("temporary directories left behind: %v", left)
	}
}

func TestExtractFindsPassword(t *testing.T) {
	e := newFakeExtractor(t, "wrong", "right", "unused")
	archive := write(t, e.dir, "a.zip", "data.txt sub/new.txt")
	write(t, e.dir, "data.txt", "old")
	write(t, e.dir, "sub/existing.txt", "keep")

	result, err := e.extract(context.Background(), archive)
	if err != nil {
		t.Fatal(err)
	}
	if result.password != "right" {
		t.Errorf("password = %q, want %q", result.password, "right")
	}
	assertContent(t, e.dir, "data.txt", "extracted")
	assertContent(t, e.dir, "sub/new.txt", "extracted")
	assertContent(t, e.dir, "sub/existing.txt", "keep")
	assertNoTempDirs(t, e.dir)
}

func TestWrongPasswordKeepsExistingFiles(t *testing.T) {
	e := newFakeExtractor(t, "wrong", "also wrong")
	archive := write(t, e.dir, "a.zip", "data.txt")
	write(t, e.dir, "data.txt", "precious")

	if _, err := e.extract(context.Background(), archive); !errors.Is(err, errNoPassword) {
		t.Errorf("err = %v, want %v", err, errNoPassword)
	}
	assertContent(t, e.dir, "data.txt", "precious")
	assertNoTempDirs(t, e.dir)
}

func TestTimeoutOnlyFailsThatArchive(t *testing.T) {
	e := newFakeExtractor(t, "wrong", "right")
	slow := write(t, e.dir, "slow.zip", "slow")
	next := write(t, e.dir, "next.zip", "data.txt")

	impatient := e
	impatient.timeout = 200 * time.Millisecond
	if _, err := impatient.extract(context.Background(), slow); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want a timeout", err)
	}
	assertNoTempDirs(t, e.dir)

	if _, err := e.extract(context.Background(), next); err != nil {
		t.Errorf("next archive failed: %v", err)
	}
}

func TestConflictsMoveNothing(t *testing.T) {
	tests := map[string]struct{ contents, existing string }{
		"directory over file":     {"a.txt sub/b.txt", "sub"},
		"file over directory":     {"a.txt sub", "sub/b.txt"},
		"archive contains itself": {"a.txt z.zip", "other.txt"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			e := newFakeExtractor(t, "right")
			archive := write(t, e.dir, "z.zip", tt.contents)
			write(t, e.dir, tt.existing, "keep")

			if _, err := e.extract(context.Background(), archive); err == nil {
				t.Fatal("expected an error")
			}
			assertContent(t, e.dir, "z.zip", tt.contents)
			assertContent(t, e.dir, tt.existing, "keep")
			if _, err := os.Stat(filepath.Join(e.dir, "a.txt")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("a.txt was moved despite the conflict (err = %v)", err)
			}
			assertNoTempDirs(t, e.dir)
		})
	}
}

func TestMissingBinaryIsReported(t *testing.T) {
	dir := t.TempDir()
	e := extractor{binPath: filepath.Join(dir, "missing"), dir: dir, passwords: []string{""}, timeout: time.Second}
	_, err := e.extract(context.Background(), write(t, dir, "a.zip", ""))
	if err == nil || errors.Is(err, errNoPassword) {
		t.Errorf("err = %v, want an error about the binary", err)
	}
}

func TestReal7zip(t *testing.T) {
	bin, err := exec.LookPath("7zz")
	if err != nil {
		if bin, err = exec.LookPath("7z"); err != nil {
			t.Skip("no 7zz or 7z in PATH")
		}
	}
	for _, ext := range []string{"zip", "7z"} {
		t.Run(ext, func(t *testing.T) {
			source := write(t, t.TempDir(), "data.txt", "from archive")
			dir := t.TempDir()
			archive := filepath.Join(dir, "a."+ext)
			if out, err := exec.Command(bin, "a", "-pright", archive, source).CombinedOutput(); err != nil {
				t.Fatalf("creating archive: %v\n%s", err, out)
			}
			write(t, dir, "data.txt", "precious")

			e := extractor{binPath: bin, dir: dir, passwords: []string{"wrong"}, timeout: 30 * time.Second}
			if _, err := e.extract(context.Background(), archive); !errors.Is(err, errNoPassword) {
				t.Errorf("err = %v, want %v", err, errNoPassword)
			}
			assertContent(t, dir, "data.txt", "precious")

			e.passwords = []string{"wrong", "right"}
			if _, err := e.extract(context.Background(), archive); err != nil {
				t.Fatal(err)
			}
			assertContent(t, dir, "data.txt", "from archive")
		})
	}
}

func TestRealSplitArchive(t *testing.T) {
	bin, err := exec.LookPath("7zz")
	if err != nil {
		bin, err = exec.LookPath("7z")
		if err != nil {
			t.Skip("no 7zz or 7z in PATH")
		}
	}
	dir := t.TempDir()
	data := strings.Repeat("data", 1024)
	source := write(t, t.TempDir(), "payload.txt", data)
	archive := filepath.Join(dir, "split.7z")
	if out, err := exec.Command(bin, "a", "-mx=0", "-v1k", archive, source).CombinedOutput(); err != nil {
		t.Fatalf("creating split archive: %v\n%s", err, out)
	}
	parts, err := filepath.Glob(archive + ".*")
	if err != nil || len(parts) < 2 {
		t.Fatalf("expected multiple volumes, got %v, %v", parts, err)
	}
	passwords := write(t, t.TempDir(), "p.txt", "unused")
	if code := run([]string{dir, bin, passwords, "true"}); code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	assertContent(t, dir, "payload.txt", data)
	for _, part := range parts {
		if _, err := os.Stat(part); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected removal of %s, got %v", part, err)
		}
	}
}
