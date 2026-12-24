package main

import (
	"edgehop/internal/link"
	"golang.org/x/sys/windows"
	"runtime"
	"testing"
	"unsafe"
)

// Create only hidden controls. The test does not start networking, register
// startup entries, install hooks, move the pointer or deliver input.
func TestWindowsControls(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var err error
	manager, err = link.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	if !createControls() {
		t.Fatal("failed to create Windows controls")
	}
	defer win("DestroyWindow", mainWindow)
	defer win("DestroyWindow", badge)
	update()
	label(address, "192.168.1.42")
	command(2)
	if manager.State().Address != "192.168.1.42" {
		t.Fatal("edit control round trip failed")
	}
	if err = manager.Pause(true); err != nil {
		t.Fatal(err)
	}
	update()
	var buf [32]uint16
	win("GetWindowTextW", connect, uintptr(unsafe.Pointer(&buf[0])), 32)
	if windows.UTF16ToString(buf[:]) != "Resume" {
		t.Fatal("pause/resume control")
	}
	if mouseHook != 0 || keyboardHook != 0 || remote {
		t.Fatal("unexpected input capture")
	}
	win("SendMessageW", mainWindow, 0xf, 0, 0)
}
