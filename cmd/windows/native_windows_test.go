package main

import (
	"edgehop/internal/link"
	"os"
	"runtime"
	"testing"
	"unsafe"
)

func TestWindowsReceiver(t *testing.T) {
	if unsafe.Sizeof(mouseInput{}) != 40 || unsafe.Sizeof(keyboardInput{}) != 40 {
		t.Fatal("invalid INPUT layout")
	}
	r := new(pcReceiver)
	if r.Apply(link.Frame{Kind: link.Key, A: 65, B: 1}) == nil {
		t.Fatal("idle input accepted")
	}
	if r.Apply(link.Frame{Kind: link.Enter, A: -1, B: 50}) == nil {
		t.Fatal("invalid coordinates")
	}
	r.Release()
}

// Explicit interactive smoke test. Shift by a few pixels and restore. No
// keyboard, click, wheel, clipboard, network or background sharing.
func TestNativeCursorRoundTrip(t *testing.T) {
	if os.Getenv("EDGEHOP_CURSOR_TEST") != "1" {
		t.Skip("opt-in native cursor test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p, ok := cursor()
	if !ok {
		t.Fatal("no desktop")
	}
	rx := new(pcReceiver)
	size, ok := rx.Display()
	if !ok || p.X < 0 || p.X >= size.Width || p.Y < 0 || p.Y >= size.Height {
		t.Fatal("use the primary screen")
	}
	dx := int32(6)
	if p.X+12 >= size.Width {
		dx = -6
	}
	defer place(p)
	for i, k := range []uint32{link.Enter, link.Move} {
		target := point{p.X + dx*int32(i+1), p.Y}
		if err := rx.Apply(link.Frame{Kind: k, A: target.X, B: target.Y}); err != nil {
			t.Fatal(err)
		}
		if got, ok := cursor(); !ok || got != target {
			t.Fatal("native cursor did not follow")
		}
	}
	if err := rx.Apply(link.Frame{Kind: link.Leave}); err != nil {
		t.Fatal(err)
	}
	if !place(p) {
		t.Fatal("cursor restore failed")
	}
}
