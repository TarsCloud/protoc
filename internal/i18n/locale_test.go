package i18n

import (
	"reflect"
	"testing"
)

func TestPriority(t *testing.T) {
	for _, tc := range []struct {
		override, all, messages, lang, system string
		want                                  Language
	}{
		{"en", "zh", "zh", "zh", "zh", English},
		{"zh", "C", "", "", "", Chinese},
		{"", "C.UTF-8", "zh", "zh", "zh", English},
		{"", "", "zh_TW.Big5", "en", "", Chinese},
		{"", "", "", "ZH-hk", "", Chinese},
		{"", "", "", "fr_FR", "zh", English},
		{"", "", "", "POSIX", "zh", English},
		{"", "", "", "", "zh-Hans-CN", Chinese},
		{"", "", "", "", "", English},
	} {
		env := map[string]string{"TARSC_LANG": tc.override, "LC_ALL": tc.all, "LC_MESSAGES": tc.messages, "LANG": tc.lang}
		if got := detect(func(k string) string { return env[k] }, func() string { return tc.system }); got != tc.want {
			t.Errorf("%+v: got %s", tc, got)
		}
	}
}

func TestExtract(t *testing.T) {
	args := []string{"--lang=zh", "--cpp_out=.", "--lang", "en", "--", "--lang=zh"}
	original := append([]string(nil), args...)
	l, rest, err := Chinese.Extract(args)
	if err != nil || l != English || !reflect.DeepEqual(args, original) || !reflect.DeepEqual(rest, []string{"--cpp_out=.", "--", "--lang=zh"}) {
		t.Fatal(l, rest, err)
	}
	for _, bad := range []string{"--lang", "--lang=", "--lang=de"} {
		if _, _, err := English.Extract([]string{bad}); err == nil {
			t.Fatal(bad)
		}
	}
}
