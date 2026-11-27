package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// verbs lists the format verbs of a message, in order (%% excluded).
var verbRe = regexp.MustCompile(`%[-+# 0]*[0-9]*(\.[0-9]+)?[a-zA-Z]`)

func verbs(s string) []string {
	s = strings.ReplaceAll(s, "%%", "")
	return verbRe.FindAllString(s, -1)
}

// sourceMessages returns every literal passed as first argument to T or Errf in the Go sources.
func sourceMessages(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{} // message -> file
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		node, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		ast.Inspect(node, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			id, ok := call.Fun.(*ast.Ident)
			if !ok || (id.Name != "T" && id.Name != "Errf") {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Errorf("%s: %s(...) must take a string literal (translations are keyed by it)", fset.Position(call.Pos()), id.Name)
				return true
			}
			msg, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Errorf("%s: %v", fset.Position(call.Pos()), err)
				return true
			}
			found[msg] = f
			return true
		})
	}
	return found
}

func TestEveryMessageIsTranslated(t *testing.T) {
	msgs := sourceMessages(t)
	if len(msgs) < 50 {
		t.Fatalf("only %d messages found in the sources: the extraction is probably broken", len(msgs))
	}
	var missing []string
	for m, f := range msgs {
		if _, ok := frMessages[m]; !ok {
			missing = append(missing, f+": "+m)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("no French translation for %s", m)
	}
}

func TestNoStaleTranslation(t *testing.T) {
	msgs := sourceMessages(t)
	for k := range frMessages {
		if _, ok := msgs[k]; !ok {
			t.Errorf("French translation of a message that is no longer in the code: %q", k)
		}
	}
}

func TestTranslationsKeepFormatVerbs(t *testing.T) {
	for en, fr := range frMessages {
		if strings.TrimSpace(fr) == "" {
			t.Errorf("empty translation for %q", en)
			continue
		}
		a, b := verbs(en), verbs(fr)
		if strings.Join(a, " ") != strings.Join(b, " ") {
			t.Errorf("format verbs differ: %q %v / %q %v", en, a, fr, b)
		}
	}
}

func TestTAndLanguages(t *testing.T) {
	defer setLang(curLang())

	setLang("en")
	if got := T("Quit"); got != "Quit" {
		t.Errorf("English: %q", got)
	}
	if got := T("%s: done", "X"); got != "X: done" {
		t.Errorf("English with args: %q", got)
	}
	if err := Errf("mode %q not found", "m"); err.Error() != `mode "m" not found` {
		t.Errorf("English error: %v", err)
	}

	setLang("fr")
	if got := T("Quit"); got != "Quitter" {
		t.Errorf("French: %q", got)
	}
	if got := T("%s: done", "X"); got != "X : terminé" {
		t.Errorf("French with args: %q", got)
	}
	// A message without a translation falls back to English.
	if got := T("not translated %d", 3); got != "not translated 3" {
		t.Errorf("fallback: %q", got)
	}

	setLang("de") // anything but "fr" means English
	if got := T("Quit"); got != "Quit" {
		t.Errorf("unknown language: %q", got)
	}
}

func TestResolveLang(t *testing.T) {
	if resolveLang("fr") != "fr" || resolveLang("FR") != "fr" || resolveLang(" en ") != "en" {
		t.Error("an explicit setting must be honoured")
	}
	// "auto" and anything else follows the system language, which is "en" or "fr".
	for _, s := range []string{"", "auto", "xx"} {
		if l := resolveLang(s); l != "en" && l != "fr" {
			t.Errorf("resolveLang(%q) = %q", s, l)
		}
	}
}

func TestDefaultConfigLanguages(t *testing.T) {
	en, fr := defaultConfig("en"), defaultConfig("fr")
	if en.Modes[0].Name == fr.Modes[0].Name {
		t.Error("default mode names must be localized")
	}
	if len(en.Modes) != len(fr.Modes) || en.Modes[1].ID != fr.Modes[1].ID {
		t.Error("identifiers must not depend on the language")
	}
	for _, c := range []Config{en, fr} {
		comps, err := validateComputers(c.Computers)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := validateModes(c.Modes, comps); err != nil {
			t.Fatal(err)
		}
	}
}
