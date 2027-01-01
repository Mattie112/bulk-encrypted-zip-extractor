package main

import (
	"strings"
	"testing"
)

func TestDeletionRequiresExactSet(t *testing.T) {
	for _, tt := range []struct {
		names []string
		count int
		want  bool
	}{
		{[]string{"a.zip"}, 0, true},
		{[]string{"a.zip", "a.z01"}, 0, false},
		{[]string{"a.zip", "a.z01"}, 1, false},
		{[]string{"a.zip", "a.z01"}, 2, true},
		{[]string{"a.rar", "a.r00", "a.r01"}, 3, true},
		{[]string{"a.part01.rar", "a.part02.rar"}, 2, true},
		{[]string{"a.part01.rar", "a.part2.rar"}, 2, false},
		{[]string{"a.part1.rar", "a.part01.rar", "a.part02.rar"}, 2, false},
		{[]string{"a.7z.001", "a.7z.002", "a.7z.003"}, 2, false},
		{[]string{"a.7z.001", "a.7z.003"}, 2, false},
		{[]string{"a.7z.001", "a.7z.002"}, 2, true},
	} {
		for _, a := range findArchives(tt.names) {
			if got := a.canDelete(tt.count); got != tt.want {
				t.Errorf("%v with count %d: canDelete(%s) = %v", tt.names, tt.count, a.name, got)
			}
		}
	}
}

func TestVolumeReport(t *testing.T) {
	const header = "\n--\nPath = a.7z.001\nType = Split\n"
	for _, tt := range []struct {
		text string
		want int
	}{
		{header + "Volumes = 2\n----\n", 2},
		{strings.ReplaceAll(header+"Volumes = 3\n\n", "\n", "\r\n"), 3},
		{"Volumes = 2\n\n", 0},
		{header + "Comment = text\nVolumes = 2\n\n", 0},
		{header + "Volumes = 2\nVolumes = 3\n\n", 0},
		{header + "Volumes = 2", 0},
		{strings.Repeat("x", 65536) + header + "Volumes = 2\n\n", 0},
	} {
		var report volumeReport
		if n, err := report.Write([]byte(tt.text)); err != nil || n != len(tt.text) {
			t.Fatalf("Write = %d, %v", n, err)
		}
		if got := report.count("a.7z.001"); got != tt.want {
			t.Errorf("count = %d, want %d", got, tt.want)
		}
	}
}
