package locale

import "syscall"

func systemChinese() bool {
	lang, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	return lang&0x3ff == 4
}
