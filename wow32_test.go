package main

// wow32_test.go covers the 32-bit view backup rewrite: reg.exe writes the plain key path even with /reg:32,
// so importing such a backup would restore the data into the 64-bit view. fixWOW32RegFile rewrites the path.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWOW32FixLine(t *testing.T) {
	cases := []struct{ in, want string }{
		{`[HKEY_LOCAL_MACHINE\SOFTWARE\Foo]`, `[HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Foo]`},
		{`[HKEY_LOCAL_MACHINE\SOFTWARE\Foo\Bar]`, `[HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Foo\Bar]`},
		{`[HKEY_CURRENT_USER\Software\Foo]`, `[HKEY_CURRENT_USER\Software\WOW6432Node\Foo]`},
		{`[HKEY_LOCAL_MACHINE\SOFTWARE\Classes\CLSID\{ABC}]`, `[HKEY_LOCAL_MACHINE\SOFTWARE\Classes\WOW6432Node\CLSID\{ABC}]`},
		{`[HKEY_CURRENT_USER\Software\Classes\txtfile]`, `[HKEY_CURRENT_USER\Software\Classes\WOW6432Node\txtfile]`},
		// already rewritten: must stay untouched
		{`[HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Foo]`, `[HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Foo]`},
		// hives WOW64 does not redirect
		{`[HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\X]`, `[HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\X]`},
		{`[HKEY_CLASSES_ROOT\CLSID\{ABC}]`, `[HKEY_CLASSES_ROOT\CLSID\{ABC}]`},
		{`[HKEY_USERS\S-1-5-21\Software\Foo]`, `[HKEY_USERS\S-1-5-21\Software\Foo]`},
		// parent key itself: no safe rewrite
		{`[HKEY_LOCAL_MACHINE\SOFTWARE]`, `[HKEY_LOCAL_MACHINE\SOFTWARE]`},
		// value lines and comments are not key lines
		{`"Value"="data"`, `"Value"="data"`},
		{`; comment`, `; comment`},
	}
	for _, c := range cases {
		if got := wow32FixLine(c.in); got != c.want {
			t.Errorf("wow32FixLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestBackupWOW32RoundTrip exports a key created in the 32-bit view, checks the rewritten path and
// verifies that importing the file puts the value back into the 32-bit view (not the 64-bit one).
func TestBackupWOW32RoundTrip(t *testing.T) {
	sub := `SOFTWARE\ZZBackupW32_2026`
	full := `HKEY_LOCAL_MACHINE\` + sub
	cli := `HKLM\` + sub
	cleanup := func() { runRegCmd("delete", cli, "/f", "/reg:32") }
	cleanup()
	defer cleanup()

	if rc, msg := runRegCmd("add", cli, "/v", "Probe", "/t", "REG_SZ", "/d", "hello32", "/f", "/reg:32"); rc != 0 {
		t.Fatalf("reg add failed: %s", msg)
	}

	out := filepath.Join(t.TempDir(), "backup32.reg")
	if err := exportKey(full, out, KEY_WOW64_32KEY); err != nil {
		t.Fatalf("exportKey: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	body := strings.Join(regFileBody(b), "\n")
	want := `[HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\ZZBackupW32_2026]`
	if !strings.Contains(body, want) {
		t.Fatalf("backup key line not rewritten to the 32-bit view:\n%s", body)
	}
	if !strings.Contains(body, `"Probe"="hello32"`) {
		t.Fatalf("backup lost the value data:\n%s", body)
	}

	// delete the key, then restore it from the backup and verify it lands in the 32-bit view
	cleanup()
	if valueExists(HKEY_LOCAL_MACHINE, sub, "Probe", KEY_WOW64_32KEY) {
		t.Fatalf("key still present after delete")
	}
	if rc, msg := runRegCmd("import", out); rc != 0 {
		t.Fatalf("reg import failed: %s", msg)
	}
	if !valueExists(HKEY_LOCAL_MACHINE, sub, "Probe", KEY_WOW64_32KEY) {
		t.Fatalf("restored value is missing in the 32-bit view")
	}
	if valueExists(HKEY_LOCAL_MACHINE, sub, "Probe", KEY_WOW64_64KEY) {
		t.Fatalf("restored value went into the 64-bit view instead of the 32-bit one")
	}
}
