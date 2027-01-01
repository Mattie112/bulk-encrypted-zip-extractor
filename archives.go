package main

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	numberedVolume = regexp.MustCompile(`(?i)^(.+\.(?:zip|7z|rar))\.(\d{3,})$`) // a.7z.001
	rarPart        = regexp.MustCompile(`(?i)^(.+)\.part(\d+)\.rar$`)           // a.part1.rar
	oldVolume      = regexp.MustCompile(`(?i)^(.+)\.([rz])\d{2}$`)              // a.r00, a.z01
)

// archive is one archive to extract. 7zz reads the other volumes by itself when it
// is given the first.
type archive struct {
	name         string
	otherVolumes []string
	ambiguous    bool
}

// findArchives picks the archives out of a list of file names. Volumes of a set
// whose first one is missing are left out.
func findArchives(names []string) []archive {
	var archives []archive
	var sets []string
	starts := map[string]int{}
	others := map[string][]string{}

	for _, name := range names {
		set, first := classify(name)
		switch {
		case set == "":
		case first:
			archives = append(archives, archive{name: name})
			sets = append(sets, set)
			starts[set]++
		default:
			others[set] = append(others[set], name)
		}
	}
	for i := range archives {
		archives[i].ambiguous = starts[sets[i]] > 1
		archives[i].otherVolumes = others[sets[i]]
	}
	return archives
}

// classify tells which set of volumes a file belongs to, and whether it is the one
// to open. The set is empty for anything that is not an archive.
func classify(name string) (set string, first bool) {
	if m := numberedVolume.FindStringSubmatch(name); m != nil {
		n, err := strconv.Atoi(m[2])
		return m[1] + "|numbered", err == nil && n == 1
	}
	if m := rarPart.FindStringSubmatch(name); m != nil {
		n, err := strconv.Atoi(m[2])
		return m[1] + "|part", err == nil && n == 1
	}
	if m := oldVolume.FindStringSubmatch(name); m != nil {
		return m[1] + "|" + strings.ToLower(m[2]), false
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	switch strings.ToLower(ext) {
	case ".rar":
		return stem + "|r", true
	case ".zip":
		return stem + "|z", true
	case ".7z":
		return stem + "|7z", true
	}
	return "", false
}
