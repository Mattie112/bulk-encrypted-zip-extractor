package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Keep only a bounded prefix of 7-Zip's extraction report. Missing or
// unfamiliar metadata must never authorize removal of extra files.
type volumeReport []byte

func (r *volumeReport) Write(p []byte) (int, error) {
	const limit = 64 << 10
	*r = append(*r, p[:min(len(p), limit-len(*r))]...)
	return len(p), nil
}

func (r volumeReport) count(path string) int {
	if strings.ContainsAny(path, "\r\n") {
		return 0
	}
	text := strings.ReplaceAll(string(r), "\r\n", "\n")
	_, header, ok := strings.Cut(text, "\n--\nPath = "+path+"\nType = ")
	if !ok {
		return 0
	}
	kind, header, ok := strings.Cut(header, "\n")
	if !ok || !slices.Contains([]string{"Split", "Rar", "Rar5", "zip"}, kind) {
		return 0
	}
	count := 0
	for {
		line, rest, complete := strings.Cut(header, "\n")
		if !complete {
			return 0
		}
		if line == "" || line == "----" || line == "Everything is Ok" {
			return count
		}
		if strings.HasPrefix(line, "Comment") {
			return 0
		}
		if value, found := strings.CutPrefix(line, "Volumes = "); found {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || count != 0 {
				return 0
			}
			count = n
		}
		header = rest
	}
}

// A matching count alone cannot distinguish gaps, mixed numbering widths
// or multiple first volumes. Require the exact sequence as well.
func (a archive) canDelete(reported int) bool {
	if a.ambiguous {
		return false
	}
	if len(a.otherVolumes) == 0 {
		return reported <= 1
	}
	if reported != len(a.otherVolumes)+1 {
		return false
	}
	parts := make(map[string]bool, len(a.otherVolumes))
	for _, name := range a.otherVolumes {
		parts[name] = true
	}
	numbered := numberedVolume.FindStringSubmatch(a.name)
	rar := rarPart.FindStringSubmatch(a.name)
	for i := 1; i < reported; i++ {
		var name string
		switch {
		case numbered != nil:
			name = fmt.Sprintf("%s.%0*d", numbered[1], len(numbered[2]), i+1)
		case rar != nil:
			start := len(rar[1]) + len(".part")
			name = fmt.Sprintf("%s%0*d%s", a.name[:start], len(rar[2]), i+1, a.name[start+len(rar[2]):])
		case strings.HasSuffix(a.name, ".zip"):
			name = fmt.Sprintf("%s.z%02d", strings.TrimSuffix(a.name, ".zip"), i)
		case strings.HasSuffix(a.name, ".rar"):
			name = fmt.Sprintf("%s.r%02d", strings.TrimSuffix(a.name, ".rar"), i-1)
		default:
			return false
		}
		if !parts[name] {
			return false
		}
	}
	return true
}
