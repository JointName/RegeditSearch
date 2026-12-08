package main

// boundary_test.go covers inputs that are easy to get wrong: invalid patterns, a stop request that
// arrives before the search starts, and an absurdly long keyword that must not hang the worker pool.

import (
	"strings"
	"testing"
	"time"
)

func smallCfg(kw, mode string) Config {
	return Config{
		Keyword:      kw,
		Mode:         mode,
		MatchKey:     true,
		MatchValName: true,
		MatchValData: true,
		Roots:        []RootDef{{HKey: HKEY_CURRENT_USER, Name: "HKEY_CURRENT_USER"}},
		Views:        []uint32{KEY_WOW64_64KEY},
		MaxResults:   100,
	}
}

func TestSearchInvalidRegex(t *testing.T) {
	stop := int32(0)
	var scanned int64
	if _, err := NewSearch(smallCfg("[", "regex"), &stop, &scanned, func(Result) bool { return true }); err == nil {
		t.Fatal("an invalid regular expression must return an error, not start a search")
	}
}

// TestWildcardPatternsNeverPanic: every wildcard pattern must either compile or be rejected, never crash
func TestWildcardPatternsNeverPanic(t *testing.T) {
	patterns := []string{"*", "?", "[", "]", "\\", "a*b?c", "***", "?", strings.Repeat("*?", 100), "^$.*+(){}"}
	for _, p := range patterns {
		stop := int32(0)
		var scanned int64
		s, err := NewSearch(smallCfg(p, "wildcard"), &stop, &scanned, func(Result) bool { return true })
		if err != nil {
			continue // rejecting a pattern is fine
		}
		atomic := &stop
		*atomic = 1 // stop at once: only the construction path is under test here
		s.Run()
	}
}

// TestSearchStopBeforeStart: a stop flag set before Run must end the walk immediately
func TestSearchStopBeforeStart(t *testing.T) {
	stop := int32(1)
	var scanned int64
	s, err := NewSearch(smallCfg("ZZNoSuchKeyword", "contains"), &stop, &scanned, func(Result) bool { return true })
	if err != nil {
		t.Fatalf("NewSearch: %v", err)
	}
	start := time.Now()
	s.Run()
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("stop flag ignored: Run took %v", d)
	}
	if s.Hits() != 0 {
		t.Fatalf("stopped search reported %d hits", s.Hits())
	}
}

// TestSearchHugeKeywordNoHang: an 8000-character keyword that never matches must finish, not spin forever
func TestSearchHugeKeywordNoHang(t *testing.T) {
	kw := strings.Repeat("zq", 4000)
	stop := int32(0)
	var scanned int64
	hits := 0
	s, err := NewSearch(smallCfg(kw, "contains"), &stop, &scanned, func(Result) bool { hits++; return true })
	if err != nil {
		t.Fatalf("NewSearch: %v", err)
	}
	done := make(chan struct{})
	go func() { s.Run(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatalf("a huge keyword hung the search (scanned %d keys)", scanned)
	}
	if hits != 0 {
		t.Fatalf("expected no hits, got %d", hits)
	}
}
