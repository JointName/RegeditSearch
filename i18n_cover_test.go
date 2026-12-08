package main

// i18n_cover_test.go guards the dictionaries against silent gaps: every Chinese string literal in the
// non-test sources must have an English entry, otherwise an English UI would show raw Chinese.
// It complements i18n_scan_test.go, which only checks that a literal is wrapped in T()/Tf(); a wrapped
// string that is missing from the dictionary still falls back to the original Chinese text.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// i18nCoverSkip lists the literals that must stay Chinese on purpose.
var i18nCoverSkip = map[string]string{
	"项名":                   "Hit tag, internal identifier",
	"值名":                   "Hit tag, internal identifier",
	"值数据":                  "Hit tag, internal identifier",
	"键":                    "Kind tag, internal identifier",
	"值":                    "Kind tag, internal identifier",
	"路径无法解析：%s":            "console output of --diag",
	"无法读取安全描述符：rc=%d":      "console output of --diag",
	"owner SID 无法转换":       "console output of --diag",
	"WARN: 仍然可访问，deny 未生效": "console output of --diag",
	"before take: open rc=%d (预期 5=拒绝访问)": "console output of --diag",
	"计算机\\":   "regedit path prefix, must not be translated",
	"离线 Hive": "RootDef.Label of the offline hive, never rendered in the UI",
}

func TestI18nChineseLiteralsHaveEnglish(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	fset := token.NewFileSet()
	var miss []string
	for _, f := range files {
		// skip tests and the dictionary files themselves: their literals are translations, not keys
		if strings.HasSuffix(f, "_test.go") || strings.HasPrefix(f, "i18n_") {
			continue
		}
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil || !hasHanLiteral(s) {
				return true
			}
			if _, skip := i18nCoverSkip[s]; skip {
				return true
			}
			if _, ok := dicts["en"][s]; ok {
				return true
			}
			p := fset.Position(lit.Pos())
			miss = append(miss, filepath.Base(p.Filename)+":"+strconv.Itoa(p.Line)+" "+strconv.Quote(s))
			return true
		})
	}
	if len(miss) > 0 {
		sort.Strings(miss)
		t.Errorf("%d Chinese literals have no English entry:\n%s", len(miss), strings.Join(miss, "\n"))
	}
}

// hasHanLiteral reports whether s contains a CJK unified ideograph
func hasHanLiteral(s string) bool {
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}
