package i18n

import "syscall"

func systemLanguage() string {
	// Compare PRIMARYLANGID, which covers Simplified and Traditional Chinese.
	id, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	if id&0x3ff == 0x04 {
		return "zh"
	}
	return "en"
}
