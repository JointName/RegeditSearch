package main

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestAllRootsCoverage checks that the same named entry is found under all four roots:
// HKLM, HKCU, HKCR (physically HKLM\SOFTWARE\Classes) and HKU.
func TestAllRootsCoverage(t *testing.T) {
	locs := []string{
		`HKEY_LOCAL_MACHINE\SOFTWARE\ZZRFCov`,
		`HKEY_CURRENT_USER\Software\ZZRFCov`,
		`HKEY_CLASSES_ROOT\.zzrfcov`,
		`HKEY_USERS\.DEFAULT\Software\ZZRFCov`,
	}
	cleanup := func() {
		for _, k := range locs {
			_ = exec.Command("reg", "delete", k, "/f").Run()
		}
	}
	cleanup()
	for _, k := range locs {
		if out, err := exec.Command("reg", "add", k, "/v", "zzrfcov9", "/t", "REG_SZ", "/d", "cov", "/f").CombinedOutput(); err != nil {
			cleanup()
			t.Fatalf("failed to create %s: %v %s", k, err, out)
		}
	}
	defer cleanup()

	cfg := Config{
		Keyword: "zzrfcov9", Mode: "contains",
		MatchValName: true,
		Roots:        rootList, Views: []uint32{KEY_WOW64_64KEY}, MaxResults: 200,
	}
	wants := []string{
		`hkey_local_machine\software\zzrfcov`,
		`hkey_current_user\software\zzrfcov`,
		`hkey_users\.default\software\zzrfcov`,
	}
	var hits []Result
	for attempt := 1; attempt <= 2; attempt++ {
		hits = runCfg2(cfg)
		if pathsContainAll(hits, wants) {
			break
		}
		// HKU enumeration can fail transiently while other hives are busy: retry once before failing the build
		time.Sleep(300 * time.Millisecond)
	}
	if len(hits) < 4 {
		t.Fatalf("four-root scan returned %d hits, want >= 4: %+v", len(hits), hits)
	}
	joined := ""
	for _, h := range hits {
		joined += strings.ToLower(h.Path) + "\n"
	}
	for _, w := range wants {
		if !strings.Contains(joined, w) {
			t.Fatalf("root not covered: %s, actual hits:\n%s", w, joined)
		}
	}
	// HKCR content lives physically under HKLM\SOFTWARE\Classes, so that spelling is the hit
	if !strings.Contains(joined, `classes\.zzrfcov`) {
		t.Fatalf("HKCR entry not covered, actual hits:\n%s", joined)
	}
	if len(hits) != 4 {
		t.Logf("note: %d hits (the merged HKCR view may duplicate entries), paths:\n%s", len(hits), joined)
	}
}

// pathsContainAll reports whether every wanted path fragment appears in the hit list
func pathsContainAll(hits []Result, wants []string) bool {
	joined := ""
	for _, h := range hits {
		joined += strings.ToLower(h.Path) + "\n"
	}
	for _, w := range wants {
		if !strings.Contains(joined, w) {
			return false
		}
	}
	return true
}
