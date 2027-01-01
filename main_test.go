package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := map[string]struct {
		args    []string
		wantDel bool
		wantErr bool
	}{
		"delete is optional": {args: []string{"d", "7zz", "p"}},
		"delete off":         {args: []string{"d", "7zz", "p", "false"}},
		"delete on":          {args: []string{"d", "7zz", "p", "true"}, wantDel: true},
		"only true deletes":  {args: []string{"d", "7zz", "p", "1"}},
		"too few":            {args: []string{"d", "7zz"}, wantErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			cfg, err := parseArgs(tt.args)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tt.wantErr)
			}
			if cfg.del != tt.wantDel {
				t.Errorf("del = %v, want %v", cfg.del, tt.wantDel)
			}
		})
	}
}

func TestReadPasswords(t *testing.T) {
	file := write(t, t.TempDir(), "p.txt", "first\r\nwith space \nlast")
	got, err := readPasswords(file)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"last", "with space ", "first", ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestFindBinary(t *testing.T) {
	t.Setenv("PATH", "")
	dir := t.TempDir()
	if _, err := findBinary("missing", dir); err == nil {
		t.Error("expected an error when there is no 7zz")
	}

	inDir := write(t, dir, "7zz", "")
	if got, err := findBinary("missing", dir); err != nil || got != inDir {
		t.Errorf("got %q, %v, want %q", got, err, inDir)
	}

	t.Chdir(dir)
	if got, err := findBinary("7zz", t.TempDir()); err != nil || !filepath.IsAbs(got) {
		t.Errorf("got %q, %v, want an absolute path", got, err)
	}
}

func TestRun(t *testing.T) {
	setup := func(t *testing.T) (dir, bin, passwords string) {
		e := newFakeExtractor(t)
		return e.dir, e.binPath, write(t, t.TempDir(), "p.txt", "right\nwrong\n")
	}
	exists := func(dir, name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return !errors.Is(err, os.ErrNotExist)
	}

	t.Run("deletes every volume of what it extracted", func(t *testing.T) {
		dir, bin, passwords := setup(t)
		write(t, dir, "a.7z.001", "data.txt")
		write(t, dir, "a.7z.002", "")
		write(t, dir, "b.7z.002", "")
		if code := run([]string{dir, bin, passwords, "true"}); code != exitOK {
			t.Errorf("exit code = %d, want %d", code, exitOK)
		}
		assertContent(t, dir, "data.txt", "extracted")
		if exists(dir, "a.7z.001") || exists(dir, "a.7z.002") {
			t.Error("volumes were not deleted")
		}
		if !exists(dir, "b.7z.002") {
			t.Error("deleted a volume of another archive")
		}
	})

	t.Run("keeps the archive by default", func(t *testing.T) {
		dir, bin, passwords := setup(t)
		write(t, dir, "a.zip", "data.txt")
		if code := run([]string{dir, bin, passwords}); code != exitOK {
			t.Errorf("exit code = %d, want %d", code, exitOK)
		}
		if !exists(dir, "a.zip") {
			t.Error("archive was deleted")
		}
	})

	t.Run("one failure does not stop the rest", func(t *testing.T) {
		dir, bin, passwords := setup(t)
		write(t, dir, "data.txt/keep", "")
		write(t, dir, "a.zip", "data.txt") // conflicts with the directory
		write(t, dir, "b.zip", "b.txt")
		if code := run([]string{dir, bin, passwords, "true"}); code != exitFailed {
			t.Errorf("exit code = %d, want %d", code, exitFailed)
		}
		if !exists(dir, "a.zip") {
			t.Error("failed archive was deleted")
		}
		assertContent(t, dir, "b.txt", "extracted")
	})

	t.Run("bad input", func(t *testing.T) {
		dir, bin, passwords := setup(t)
		missing := filepath.Join(dir, "missing")
		for name, tt := range map[string]struct {
			args []string
			want int
		}{
			"no arguments":     {nil, exitUsage},
			"no directory":     {[]string{missing, bin, passwords}, exitFailed},
			"no password file": {[]string{dir, bin, missing}, exitFailed},
		} {
			if code := run(tt.args); code != tt.want {
				t.Errorf("%s: exit code = %d, want %d", name, code, tt.want)
			}
		}
	})
}

func TestProtectInputs(t *testing.T) {
	for _, target := range []string{"b.zip", "a.7z.002", "orphan.r00", "config/passwords.txt"} {
		t.Run(target, func(t *testing.T) {
			e := newFakeExtractor(t)
			passwords := write(t, e.dir, "config/passwords.txt", "right")
			write(t, e.dir, "a.7z.001", "0.txt "+target)
			write(t, e.dir, "a.7z.002", "volume")
			write(t, e.dir, "orphan.r00", "orphan")
			write(t, e.dir, "b.zip", "next.txt")
			if code := run([]string{e.dir, e.binPath, passwords}); code != exitFailed {
				t.Fatalf("exit code = %d, want failure", code)
			}
			assertContent(t, e.dir, "config/passwords.txt", "right")
			assertContent(t, e.dir, "a.7z.002", "volume")
			assertContent(t, e.dir, "orphan.r00", "orphan")
			assertContent(t, e.dir, "b.zip", "next.txt")
			assertContent(t, e.dir, "next.txt", "extracted")
			if _, err := os.Stat(filepath.Join(e.dir, "0.txt")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unexpected partial output: %v", err)
			}
			assertNoTempDirs(t, e.dir)
		})
	}
}

func TestKeepAmbiguousVolumes(t *testing.T) {
	e := newFakeExtractor(t)
	passwords := write(t, t.TempDir(), "passwords.txt", "right")
	files := []string{
		"b.part1.rar", "b.part01.rar", "b.part02.rar",
		"c.7z.001", "c.7z.003",
		"d.part01.rar", "d.part2.rar",
	}
	for _, name := range files {
		write(t, e.dir, name, "data.txt")
	}
	if code := run([]string{e.dir, e.binPath, passwords, "true"}); code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	for _, name := range files {
		assertContent(t, e.dir, name, "data.txt")
	}
	assertContent(t, e.dir, "data.txt", "extracted")
}

func TestDeleteMultipartArchives(t *testing.T) {
	e := newFakeExtractor(t)
	passwords := write(t, t.TempDir(), "passwords.txt", "right")
	parts := []string{
		"a.part1.rar", "a.part2.rar", "a.part3.rar",
		"b.rar", "b.r00", "b.r01",
		"c.zip", "c.z01",
	}
	for _, part := range parts {
		write(t, e.dir, part, "data.txt")
	}
	if code := run([]string{e.dir, e.binPath, passwords, "true"}); code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	assertContent(t, e.dir, "data.txt", "extracted")
	for _, part := range parts {
		if _, err := os.Stat(filepath.Join(e.dir, part)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected removal of %s, got %v", part, err)
		}
	}
}

func TestDeleteArchivesWithSharedOutput(t *testing.T) {
	e := newFakeExtractor(t)
	passwords := write(t, t.TempDir(), "passwords.txt", "right")
	for _, name := range []string{"a.zip", "b.zip", "c.zip", "d.zip", "e.zip", "f.zip"} {
		write(t, e.dir, name, "readme.txt")
	}
	if code := run([]string{e.dir, e.binPath, passwords, "true"}); code != exitOK {
		t.Fatalf("exit code = %d", code)
	}
	assertContent(t, e.dir, "readme.txt", "extracted")
	entries, err := os.ReadDir(e.dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected only readme.txt, got %v, %v", entries, err)
	}
}

func TestDanglingSymlinkOnlyFailsThatArchive(t *testing.T) {
	e := newFakeExtractor(t)
	passwords := write(t, t.TempDir(), "passwords.txt", "right")
	broken := filepath.Join(e.dir, "broken.zip")
	if err := os.Symlink("missing.zip", broken); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	write(t, e.dir, "good.zip", "readme.txt")
	if code := run([]string{e.dir, e.binPath, passwords, "true"}); code != exitFailed {
		t.Fatalf("exit code = %d, want failure", code)
	}
	assertContent(t, e.dir, "readme.txt", "extracted")
	if _, err := os.Readlink(broken); err != nil {
		t.Fatalf("expected broken link to remain: %v", err)
	}
	assertNoTempDirs(t, e.dir)
}
