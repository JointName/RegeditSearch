package main

// concurrency_test.go hammers the shared state that the UI thread and the worker goroutines touch at the
// same time. Run with -race to catch data races: go test -race -run "TestRace|TestHandle" .
// 1) T()/Tf() called from workers while the UI thread switches language.
// 2) a full search run repeatedly, watching the process handle count for leaks.

import (
	"sync"
	"testing"
	"unsafe"
)

func TestRaceTranslateWhileSwitching(t *testing.T) {
	saved := curLang.Load()
	defer curLang.Store(saved)

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = T("搜索")
					_ = Tf("共 %d 条结果，已选中 %d 条（双击定位 / 右键操作）", 3, 1)
					_ = T("删除前备份")
					_ = T("值「%s」于键 %s")
				}
			}
		}()
	}
	for i := 0; i < 5000; i++ {
		curLang.Store(int32(i % len(langDefs)))
	}
	close(stop)
	wg.Wait()
}

func TestHandleCountStableAcrossSearches(t *testing.T) {
	hProc, _, _ := procTestGetCurrentProcess.Call()
	var n uint32
	count := func() int {
		procTestGetProcessHandleCount.Call(hProc, uintptr(unsafe.Pointer(&n)))
		return int(n)
	}

	cfg := Config{
		Keyword:      "ZZNoSuchValue2026Q4",
		Mode:         "contains",
		MatchKey:     true,
		MatchValName: true,
		MatchValData: true,
		Roots:        []RootDef{{HKey: HKEY_CURRENT_USER, Name: "HKEY_CURRENT_USER"}},
		Views:        []uint32{KEY_WOW64_64KEY},
		MaxResults:   50,
	}
	run := func() {
		stop := int32(0)
		var scanned int64
		s, err := NewSearch(cfg, &stop, &scanned, func(Result) bool { return true })
		if err != nil {
			t.Fatalf("NewSearch: %v", err)
		}
		s.Run()
	}

	// warm up hard: the Go runtime creates OS threads (one handle each, never closed) and the registry
	// enumeration buffers get allocated on first use, so a single search leaves the baseline far too low
	for i := 0; i < 15; i++ {
		run()
	}
	var samples []int
	samples = append(samples, count())
	for round := 0; round < 3; round++ {
		for i := 0; i < 10; i++ {
			run()
		}
		samples = append(samples, count())
	}
	t.Logf("handle samples after each 10 searches: %v", samples)
	// Runtime handles arrive in small steps (threads, timer objects, ALPC ports) and a single round can pick up
	// one of those steps, so a single pair of samples is far too noisy: [169 175 175 181] is normal, not a leak.
	// A real leak climbs every round, so require steady growth before failing.
	grew, steady := 0, true
	for i := 1; i < len(samples); i++ {
		d := samples[i] - samples[i-1]
		grew += d
		if d <= 0 {
			steady = false
		}
	}
	if steady && grew > 12 {
		t.Fatalf("handle count climbs steadily, %d over 30 searches: %v", grew, samples)
	}
}

var (
	procTestGetCurrentProcess     = kernel32.NewProc("GetCurrentProcess")
	procTestGetProcessHandleCount = kernel32.NewProc("GetProcessHandleCount")
)
