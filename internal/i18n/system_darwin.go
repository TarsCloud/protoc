package i18n

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func systemLanguage() string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(string(out), ",")
	return strings.Trim(first, "() \t\r\n\"")
}
