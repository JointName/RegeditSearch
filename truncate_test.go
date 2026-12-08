package main

import (
	"sync/atomic"
	"testing"
	"time"
)

// TestTruncate20000: very broad keyword with a 20000 limit, the engine must stop and return normally
func TestTruncate20000(t *testing.T) {
	cfg := Config{
		Keyword:      "a",
		Mode:         "contains",
		MatchKey:     true,
		MatchValName: true,
		MatchValData: true,
		Roots:        rootList,
		Views:        []uint32{KEY_WOW64_64KEY},
		MaxResults:   20000,
	}
	var stop int32
	var scanned int64
	n := 0
	s, err := NewSearch(cfg, &stop, &scanned, func(r Result) bool { n++; return true })
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t0 := time.Now()
	go func() { s.Run(); close(done) }()
	select {
	case <-done:
		t.Logf("ok elapsed=%v hits=%d scanned=%d truncated=%v", time.Since(t0), s.Hits(), atomic.LoadInt64(&scanned), s.Truncated())
	case <-time.After(60 * time.Second):
		t.Fatalf("Run 未返回：hits=%d scanned=%d (疑似卡死)", s.Hits(), atomic.LoadInt64(&scanned))
	}
}
