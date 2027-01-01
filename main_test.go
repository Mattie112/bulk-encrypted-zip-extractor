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
