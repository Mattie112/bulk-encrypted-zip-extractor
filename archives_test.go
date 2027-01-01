package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	type result struct{ isArchive, first bool }
	var (
		open  = result{true, true}
		other = result{true, false}
		none  = result{false, false}
	)
	tests := map[string]result{
		"a.zip": open, "b.RAR": open, "c.7z": open, "x.zip.7z": open,
		"a.7z.001": open, "a.7z.002": other, "a.zip.010": other,
		"a.part1.rar": open, "a.part01.rar": open, "a.part2.rar": other, "a.part10.rar": other,
		"a.r00": other, "a.z01": other,
		"n.zip.txt": none, "zip": none, "a.zipx": none, "photo.jpg": none,
	}
	for name, want := range tests {
		isArchive, first := classify(name)
		if got := (result{isArchive, first}); got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
}

func TestVolumes(t *testing.T) {
	// The first file is the one to open
	tests := map[string]struct{ files, want string }{
		"single file":       {"a.7z a.r00 a.z01", "a.7z"},
		"numbered":          {"a.7z.001 a.7z.002 a.7z.003", "a.7z.001 a.7z.002 a.7z.003"},
		"rar parts":         {"a.part1.rar a.part2.rar", "a.part1.rar a.part2.rar"},
		"old rar":           {"a.rar a.r00 a.r01 a.z01", "a.rar a.r00 a.r01"},
		"split zip":         {"a.zip a.z01 a.z02 a.r00", "a.zip a.z01 a.z02"},
		"upper case":        {"A.RAR A.R00", "A.RAR A.R00"},
		"percent in name":   {"100%d.7z.001 100%d.7z.002", "100%d.7z.001 100%d.7z.002"},
		"more digits":       {"a.part1.rar a.part01.rar a.part02.rar", "a.part1.rar"},
		"fewer digits":      {"a.part01.rar a.part02.rar a.part1.rar", "a.part01.rar a.part02.rar"},
		"gap":               {"a.7z.001 a.7z.003", "a.7z.001"},
		"gap in old rar":    {"a.rar a.r00 a.r05", "a.rar a.r00"},
		"grows to 2 digits": {"a.part1.rar a.part2.rar a.part3.rar a.part4.rar a.part5.rar a.part6.rar a.part7.rar a.part8.rar a.part9.rar a.part10.rar", "a.part1.rar a.part2.rar a.part3.rar a.part4.rar a.part5.rar a.part6.rar a.part7.rar a.part8.rar a.part9.rar a.part10.rar"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			files := strings.Fields(tt.files)
			for _, file := range files {
				write(t, dir, file, "")
			}
			var got []string
			for _, file := range volumes(filepath.Join(dir, files[0])) {
				got = append(got, filepath.Base(file))
			}
			if want := strings.Fields(tt.want); !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}
