package main

import (
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The web UI (ui/index.html) has its own dictionary: texts are written in English, passed through
// t(...) or marked data-i18n, and the FR object maps them to French. These tests keep the two in sync.

var (
	jsStr         = `"((?:[^"\\]|\\.)*)"`
	uiUsedRe      = regexp.MustCompile(`\bt\(` + jsStr)
	uiStaticRe    = regexp.MustCompile(`data-i18n="([^"]*)"`)
	uiFrEntryRe   = regexp.MustCompile(`(?s)` + jsStr + `\s*:\s*` + jsStr)
	uiPlaceholder = regexp.MustCompile(`\{\d+\}`)
)

func jsUnquote(t *testing.T, s string) string {
	t.Helper()
	u, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		t.Fatalf("cannot unquote %q: %v", s, err)
	}
	return u
}

// uiTexts returns the texts used by the UI and the entries of its French dictionary.
func uiTexts(t *testing.T) (used map[string]bool, fr map[string]string) {
	t.Helper()
	b, err := os.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	// A checkout on Windows may have CRLF line endings (git's autocrlf): compare on LF only.
	html := strings.ReplaceAll(string(b), "\r\n", "\n")

	start := strings.Index(html, "const FR = {")
	end := strings.Index(html, "\n};\n")
	if start < 0 || end < start {
		t.Fatal("the FR dictionary was not found in ui/index.html")
	}
	block := html[start+len("const FR = {") : end]

	fr = map[string]string{}
	for _, m := range uiFrEntryRe.FindAllStringSubmatch(block, -1) {
		fr[jsUnquote(t, m[1])] = jsUnquote(t, m[2])
	}

	used = map[string]bool{}
	rest := html[:start] + html[end:]
	for _, m := range uiUsedRe.FindAllStringSubmatch(rest, -1) {
		used[jsUnquote(t, m[1])] = true
	}
	for _, m := range uiStaticRe.FindAllStringSubmatch(html, -1) {
		used[m[1]] = true
	}
	return used, fr
}

func placeholders(s string) string {
	p := uiPlaceholder.FindAllString(s, -1)
	sort.Strings(p)
	return strings.Join(p, " ")
}

func TestUITextsAreTranslated(t *testing.T) {
	used, fr := uiTexts(t)
	if len(used) < 60 || len(fr) < 60 {
		t.Fatalf("too few texts found (%d used, %d translated): the extraction is probably broken", len(used), len(fr))
	}
	var missing []string
	for k := range used {
		if _, ok := fr[k]; !ok {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	for _, k := range missing {
		t.Errorf("ui/index.html: no French translation for %q", k)
	}
}

func TestUINoStaleTranslation(t *testing.T) {
	used, fr := uiTexts(t)
	for k := range fr {
		if !used[k] {
			t.Errorf("ui/index.html: French translation of a text that is no longer used: %q", k)
		}
	}
}

func TestUITranslationsKeepPlaceholders(t *testing.T) {
	_, fr := uiTexts(t)
	for en, f := range fr {
		if strings.TrimSpace(f) == "" {
			t.Errorf("empty translation for %q", en)
			continue
		}
		if placeholders(en) != placeholders(f) {
			t.Errorf("placeholders differ: %q / %q", en, f)
		}
	}
}
