package main

import (
	"os"
	"syscall"
)

// GUI builds need to attach to the caller's console for --scan. Preserve
// redirected handles so the list can also be piped or written to a file.
func attachConsole() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	kernel32.NewProc("AttachConsole").Call(^uintptr(0))
	kernel32.NewProc("SetConsoleOutputCP").Call(65001)
	for _, stream := range []**os.File{&os.Stdout, &os.Stderr} {
		if _, err := (*stream).Stat(); err == nil {
			continue
		}
		if console, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			*stream = console
		}
	}
}
