package i18n

import (
	"errors"
	"fmt"
)

// Of carries the UI locale through optional diagnostic sinks. Library callers
// without a localized sink retain the original English diagnostics.
func Of(sink any) Language {
	if s, ok := sink.(interface{ Language() Language }); ok {
		return s.Language()
	}
	return English
}

type message struct {
	original error
	zh       string
}

func (m *message) Error() string { return m.original.Error() }
func (m *message) Unwrap() error { return m.original }

// Errorf keeps the original error (including %w) for callers and translates
// only the template. Filenames, identifiers and plugin output stay verbatim.
func Errorf(en, zh string, args ...any) error {
	original := fmt.Errorf(en, args...)
	translated := append([]any(nil), args...)
	for i, arg := range translated {
		if m, ok := arg.(*message); ok {
			translated[i] = errors.New(m.zh)
		}
	}
	return &message{original, fmt.Errorf(zh, translated...).Error()}
}

func (l Language) Error(err error) string {
	if m, ok := err.(*message); ok && l == Chinese {
		return m.zh
	}
	return err.Error()
}
