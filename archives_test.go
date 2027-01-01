package main

import (
	"reflect"
	"testing"
)

func TestFindArchives(t *testing.T) {
	tests := map[string]struct {
		names []string
		want  []archive
	}{
		"plain, any case":    {[]string{"a.zip", "b.RAR", "c.7z"}, []archive{{name: "a.zip"}, {name: "b.RAR"}, {name: "c.7z"}}},
		"two extensions":     {[]string{"x.zip.7z"}, []archive{{name: "x.zip.7z"}}},
		"not an archive":     {[]string{"n.zip.txt", "zip", "a.zipx", "photo.jpg"}, nil},
		"numbered volumes":   {[]string{"a.7z.001", "a.7z.002", "a.7z.010"}, []archive{{name: "a.7z.001", otherVolumes: []string{"a.7z.002", "a.7z.010"}}}},
		"rar parts":          {[]string{"a.part01.rar", "a.part02.rar"}, []archive{{name: "a.part01.rar", otherVolumes: []string{"a.part02.rar"}}}},
		"old rar volumes":    {[]string{"a.r00", "a.r01", "a.rar"}, []archive{{name: "a.rar", otherVolumes: []string{"a.r00", "a.r01"}}}},
		"split zip":          {[]string{"a.z01", "a.zip"}, []archive{{name: "a.zip", otherVolumes: []string{"a.z01"}}}},
		"first is missing":   {[]string{"a.7z.002", "b.part2.rar", "c.r00"}, nil},
		"same name, no mix":  {[]string{"a.7z", "a.r00", "a.zip"}, []archive{{name: "a.7z"}, {name: "a.zip"}}},
		"plain and numbered": {[]string{"a.zip", "a.zip.001", "a.zip.002"}, []archive{{name: "a.zip"}, {name: "a.zip.001", otherVolumes: []string{"a.zip.002"}}}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := findArchives(tt.names); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
