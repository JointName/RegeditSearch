package main

import (
	"sync/atomic"
	"testing"
	"time"
)

// TestScanBench is the full-scan timing baseline: a keyword that never matches, measuring traversal cost only
func TestScanBench(t *testing.T) {
	cfg := Config{
		Keyword:      "zzqqxx99",
		Mode:         "contains",
		MatchKey:     true,
		MatchValName: true,
		MatchValData: true,
		Roots:        rootList,
		Views:        []uint32{KEY_WOW64_64KEY, KEY_WOW64_32KEY},
		MaxResults:   800000,
	}
	for _, n := range []int{4, 5, 6} {
		var stop int32
		var scanned int64
		s, err := NewSearch(cfg, &stop, &scanned, func(r Result) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		s.skipPrefixes = nil
		if sid := currentUserSID(); sid != "" {
			s.skipPrefixes = append(s.skipPrefixes, "HKEY_USERS\\"+sid)
		}
		roots, views := s.plan()
		var seeds []scanTask
		for _, root := range roots {
			for _, wow := range views {
				seeds = append(seeds, scanTask{h: root.HKey, path: root.Name, wow: wow})
			}
		}
		t0 := time.Now()
		s.runParallel(seeds, n)
		t.Logf("workers=%d seeds=%d elapsed=%v scanned=%d notes=%v", n, len(seeds), time.Since(t0), atomic.LoadInt64(&scanned), s.notes)
	}
}
