package main

import (
	"edgehop/internal/input"
	"edgehop/internal/link"
	"github.com/ebitengine/purego"
	"sync/atomic"
)

type rect struct{ X, Y, W, H float64 }

func framework(name string) uintptr {
	h, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	return h
}

type quartz struct {
	failed             bool // accessed by the receive loop only
	mainDisplay        func() uint32
	bounds             func(uint32) rect
	preflight, request func() bool
	mouse              func(uintptr, uint32, input.Point, uint32) uintptr
	key                func(uintptr, uint16, bool) uintptr
	scroll             func(uintptr, uint32, uint32, int32, int32, int32) uintptr
	setInt             func(uintptr, uint32, int64)
	setFlags           func(uintptr, uint64)
	setPosition        func(uintptr, input.Point)
	post               func(uint32, uintptr)
	release            func(uintptr)
	asleep             atomic.Bool
}

func initQuartz() *quartz {
	q := new(quartz)
	h := framework("CoreGraphics")
	for name, fn := range map[string]any{
		"CGMainDisplayID": &q.mainDisplay, "CGDisplayBounds": &q.bounds,
		"CGPreflightPostEventAccess": &q.preflight, "CGRequestPostEventAccess": &q.request,
		"CGEventCreateMouseEvent": &q.mouse, "CGEventCreateKeyboardEvent": &q.key,
		"CGEventCreateScrollWheelEvent2": &q.scroll, "CGEventSetIntegerValueField": &q.setInt,
		"CGEventSetFlags": &q.setFlags, "CGEventSetLocation": &q.setPosition, "CGEventPost": &q.post,
	} {
		purego.RegisterLibFunc(fn, h, name)
	}
	purego.RegisterLibFunc(&q.release, framework("CoreFoundation"), "CFRelease")
	return q
}
func (q *quartz) Display() (link.Size, bool) {
	if q.asleep.Load() || !q.preflight() {
		return link.Size{}, false
	}
	b := q.bounds(q.mainDisplay())
	return link.Size{Width: int32(b.W), Height: int32(b.H)}, b.W >= 32 && b.H >= 32
}
func (q *quartz) send(e uintptr, flags uint64) {
	q.setInt(e, 42, edgehopEvent)
	q.setFlags(e, flags)
	q.post(0, e)
	q.release(e)
}
func (q *quartz) Mouse(kind, button uint32, p input.Point, dx, dy, count int64, flags uint64) {
	if native.warp(p) != 0 {
		q.failed = true
		return
	}
	e := q.mouse(0, kind, p, button)
	if e == 0 {
		q.failed = true
		return
	}
	q.setInt(e, 4, dx)
	q.setInt(e, 5, dy) // kCGMouseEventDeltaX/Y
	if kind != 5 {
		q.setInt(e, 1, count)
	}
	q.send(e, flags)
}
func (q *quartz) Key(code uint16, down, repeat bool, flags uint64) {
	e := q.key(0, code, down)
	if e == 0 {
		q.failed = true
		return
	}
	if repeat {
		q.setInt(e, 8, 1)
	}
	q.send(e, flags)
}
func (q *quartz) Scroll(v, h int32, p input.Point, flags uint64) {
	// Windows uses 120 units per detent. Quartz pixel scrolling also supports trackpads.
	e := q.scroll(0, 0, 2, v/2, -h/2, 0)
	if e == 0 {
		q.failed = true
		return
	}
	q.setPosition(e, p)
	q.send(e, flags)
}
