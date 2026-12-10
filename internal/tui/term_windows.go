//go:build windows

package tui

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode     = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode     = kernel32.NewProc("SetConsoleMode")
	enableProcessedInput   = uint32(0x0001)
	enableLineInput        = uint32(0x0002)
	enableEchoInput        = uint32(0x0004)
	enableVirtualTermInput = uint32(0x0200)
)

func enterRawMode() (func(), error) {
	h := syscall.Handle(os.Stdin.Fd())
	var mode uint32
	r1, _, _ := procGetConsoleMode.Call(uintptr(h), uintptr(unsafe.Pointer(&mode)))
	if r1 == 0 {
		return func() {}, nil
	}
	next := (mode &^ (enableLineInput | enableEchoInput)) | enableProcessedInput | enableVirtualTermInput
	r2, _, _ := procSetConsoleMode.Call(uintptr(h), uintptr(next))
	if r2 == 0 {
		return func() {}, nil
	}
	return func() {
		_, _, _ = procSetConsoleMode.Call(uintptr(h), uintptr(mode))
	}, nil
}
