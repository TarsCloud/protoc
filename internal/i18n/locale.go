// Package i18n selects the language of human-readable compiler output.
package i18n

import (
	"fmt"
	"os"
	"strings"
)

type Language string

const (
	English Language = "en"
	Chinese Language = "zh"
)

func (l Language) Text(en, zh string) string {
	if l == Chinese {
		return zh
	}
	return en
}

func Detect() Language { return detect(os.Getenv, systemLanguage) }

func detect(getenv func(string) string, system func() string) Language {
	for _, key := range []string{"TARSC_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := strings.TrimSpace(getenv(key)); value != "" {
			return fromLocale(value)
		}
	}
	return fromLocale(system())
}

func fromLocale(s string) Language {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexAny(s, "_-.@"); i >= 0 {
		s = s[:i]
	}
	if s == "zh" {
		return Chinese
	}
	return English
}

// Extract removes only the UI option, leaving generator options and
// positional arguments following -- intact.
func (l Language) Extract(args []string) (Language, []string, error) {
	var out []string
	start := 0
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			break
		}
		key, value, inline := strings.Cut(args[i], "=")
		if key != "--lang" {
			continue
		}
		out = append(out, args[start:i]...)
		if !inline && i+1 < len(args) {
			i++
			value = args[i]
		}
		switch strings.ToLower(value) {
		case "en":
			l = English
		case "zh":
			l = Chinese
		default:
			return l, nil, fmt.Errorf(l.Text("invalid --lang %q (expected en or zh)", "无效的 --lang 值 %q，请指定 en 或 zh"), value)
		}
		start = i + 1
	}
	if start == 0 {
		return l, args, nil
	}
	return l, append(out, args[start:]...), nil
}
