package main

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Localisation. Every user-visible message in the Go code is written in English and passed through
// T (or Errf for errors). The French translations live in i18n_fr.go, keyed by the English text; a
// message with no translation is shown in English. The web UI has its own dictionary (ui/index.html).
//
// Supported languages: "en" and "fr". The setting in the configuration is "auto" (follow the Windows
// display language, English if it is neither), "en" or "fr".

var currentLang atomic.Value // string: "en" or "fr"

func init() { currentLang.Store("en") }

// setLang selects the language used by T. Anything other than "fr" means English.
func setLang(l string) {
	if l != "fr" {
		l = "en"
	}
	currentLang.Store(l)
}

func curLang() string { return currentLang.Load().(string) }

// resolveLang turns the configured setting into "en" or "fr".
func resolveLang(setting string) string {
	switch strings.ToLower(strings.TrimSpace(setting)) {
	case "fr":
		return "fr"
	case "en":
		return "en"
	}
	return systemLang()
}

// tr returns the translation of an English message (a format string, if it has verbs).
func tr(msg string) string {
	if curLang() == "fr" {
		if s, ok := frMessages[msg]; ok {
			return s
		}
	}
	return msg
}

// T translates an English message and formats it with args.
func T(msg string, args ...any) string {
	s := tr(msg)
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// Errf is fmt.Errorf with a translated format string (it supports %w).
func Errf(msg string, args ...any) error {
	return fmt.Errorf(tr(msg), args...)
}
