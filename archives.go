package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	numberedVolume = regexp.MustCompile(`(?i)^(.+\.(?:zip|7z|rar)\.)(\d{3,})()$`) // a.7z.001
	rarPart        = regexp.MustCompile(`(?i)^(.+\.part)(\d+)(\.rar)$`)           // a.part1.rar
	oldVolume      = regexp.MustCompile(`(?i)^.+\.[rz]\d{2}$`)                    // a.r00, a.z01
)

// splitNumber splits a.part01.rar into a.part, 01 and .rar. It returns nil for a
// name without a volume number.
func splitNumber(name string) []string {
	if m := numberedVolume.FindStringSubmatch(name); m != nil {
		return m[1:]
	}
	if m := rarPart.FindStringSubmatch(name); m != nil {
		return m[1:]
	}
	return nil
}

// classify tells whether a file belongs to an archive, and whether it is the one to
// open. 7zz reads the other volumes by itself when it is given the first.
func classify(name string) (isArchive, first bool) {
	if m := splitNumber(name); m != nil {
		n, err := strconv.Atoi(m[1])
		return true, err == nil && n == 1
	}
	if oldVolume.MatchString(name) {
		return true, false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".rar", ".zip", ".7z":
		return true, true
	}
	return false, false
}

// volumes returns the files of an archive: the first volume and the ones that follow
// it, up to the first missing number.
func volumes(first string) []string {
	files := []string{first}
	ext := filepath.Ext(first)
	stem := strings.TrimSuffix(first, ext)
	m := splitNumber(first)
	for i := 1; ; i++ {
		var next string
		switch {
		case m != nil:
			next = fmt.Sprintf("%s%0*d%s", m[0], len(m[1]), i+1, m[2])
		case strings.EqualFold(ext, ".rar"): // a.rar, a.r00, a.r01
			next = fmt.Sprintf("%s%s%02d", stem, ext[:2], i-1)
		case strings.EqualFold(ext, ".zip"): // a.zip, a.z01, a.z02
			next = fmt.Sprintf("%s%s%02d", stem, ext[:2], i)
		}
		if !isFile(next) {
			return files
		}
		files = append(files, next)
	}
}
