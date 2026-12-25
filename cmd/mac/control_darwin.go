package main

import (
	"edgehop/internal/input"
	"edgehop/internal/link"
	"errors"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"math"
	"time"
)

const edgehopEvent = 0x45484f50

type eventAPI struct {
	create            func(uintptr) uintptr
	location          func(uintptr) input.Point
	warp              func(input.Point) int32
	get               func(uintptr, uint32) int64
	getFlags          func(uintptr) uint64
	tap               func(uint32, uint32, uint32, uint64, uintptr, uintptr) uintptr
	enable            func(uintptr, bool)
	enabled           func(uintptr) bool
	buttonDown        func(int32, uint32) bool
	listen, askListen func() bool
	source            func(uintptr, uintptr, int64) uintptr
	runloop           func() uintptr
	add, remove       func(uintptr, uintptr, uintptr)
	invalidate        func(uintptr)
	modeName          func(uintptr, string, uint32) uintptr
	callback, common  uintptr
}

var native eventAPI

func initEvents() {
	h, cf := framework("CoreGraphics"), framework("CoreFoundation")
	for symbol, fn := range map[string]any{
		"CGEventCreate": &native.create, "CGEventGetLocation": &native.location,
		"CGWarpMouseCursorPosition": &native.warp, "CGEventGetIntegerValueField": &native.get,
		"CGEventGetFlags": &native.getFlags, "CGEventTapCreate": &native.tap,
		"CGEventTapEnable": &native.enable, "CGEventTapIsEnabled": &native.enabled,
		"CGEventSourceButtonState":     &native.buttonDown,
		"CGPreflightListenEventAccess": &native.listen, "CGRequestListenEventAccess": &native.askListen,
	} {
		purego.RegisterLibFunc(fn, h, symbol)
	}
	for symbol, fn := range map[string]any{
		"CFMachPortCreateRunLoopSource": &native.source, "CFRunLoopGetMain": &native.runloop,
		"CFRunLoopAddSource": &native.add, "CFRunLoopRemoveSource": &native.remove,
		"CFMachPortInvalidate": &native.invalidate, "CFStringCreateWithCString": &native.modeName,
	} {
		purego.RegisterLibFunc(fn, cf, symbol)
	}
	native.common = native.modeName(0, "kCFRunLoopCommonModes", 0x08000100)
	native.callback = purego.NewCallback(tapped)
}
func location() (input.Point, bool) {
	e := native.create(0)
	if e == 0 {
		return input.Point{}, false
	}
	defer q.release(e)
	return native.location(e), true
}

type macReceiver struct{ *input.Receiver }

var errPost = errors.New("Mac cursor did not move")

func (r *macReceiver) Apply(f link.Frame) error {
	if q.asleep.Load() {
		return errPost
	}
	q.failed = false
	if err := r.Receiver.Apply(f); err != nil {
		return err
	}
	if q.failed {
		return errPost
	}
	if f.Kind == link.Enter {
		for i := 0; i < 5; i++ {
			p, ok := location()
			if ok && math.Abs(p.X-float64(f.A)) <= 3 && math.Abs(p.Y-float64(f.B)) <= 3 {
				return nil
			}
			time.Sleep(6 * time.Millisecond)
		}
		return errPost
	}
	return nil
}

// The sending tap exists only while the PC has acknowledged a handoff.
// It runs on AppKit's main thread with the timers and buttons.
var (
	current           *link.Session
	tap, source       uintptr
	motion            input.Pointer
	edgeArmed, finish bool
	cooldown, waiting time.Time
	macWidth          int32
	previous          uint32
	warning           string
	modifiers         [128]bool
)

func installTap() bool {
	var mask uint64
	for _, k := range []uint32{1, 2, 3, 4, 5, 6, 7, 10, 11, 12, 22, 25, 26, 27} {
		mask |= 1 << k
	}
	tap = native.tap(1, 0, 0, mask, native.callback, 0)
	if tap == 0 {
		return false
	}
	source = native.source(0, tap, 0)
	if source == 0 {
		return false
	}
	native.add(native.runloop(), source, native.common)
	native.enable(tap, true)
	return native.enabled(tap)
}
func stopControl() {
	if tap != 0 {
		native.enable(tap, false)
		if source != 0 {
			native.remove(native.runloop(), source, native.common)
			q.release(source)
			source = 0
		}
		native.invalidate(tap)
		q.release(tap)
		tap = 0
		native.warp(input.Point{X: float64(macWidth - 18), Y: float64(motion.ReturnY())})
	}
	if current != nil {
		switch current.Mode() {
		case link.Sending:
			current.Send(link.Frame{Kind: link.Leave})
		case link.Requesting:
			current.Abort()
		}
	}
	modifiers = [128]bool{}
	edgeArmed = false
	finish = false
	cooldown = time.Now().Add(220 * time.Millisecond)
}
func startControl(manual bool) {
	if current == nil || current.Mode() != link.Idle || tap != 0 {
		return
	}
	size, ok := q.Display()
	if !ok {
		return
	}
	if !native.listen() {
		warning = "Enable Input Monitoring for EdgeHop on the Mac."
		return
	}
	p, ok := location()
	if !ok {
		return
	}
	for b := uint32(0); b < 5; b++ {
		if native.buttonDown(1, b) {
			return
		}
	}
	warning = ""
	macWidth = size.Width
	f := motion.StartFromMac(size.Height, int32(p.Y), current.Size)
	if manual {
		f = motion.Manual()
	}
	waiting = time.Now()
	edgeArmed = false
	current.Send(f)
}
func pollControl(_ id, _ objc.SEL, _ id) {
	s := manager.State().Live
	if current != s {
		stopControl()
		current = s
		previous = link.Idle
	}
	if s == nil || !s.Alive() || q.asleep.Load() {
		if tap != 0 {
			stopControl()
		}
		return
	}
	mode := s.Mode()
	if previous != mode {
		if mode == link.Idle {
			edgeArmed = false
			cooldown = time.Now().Add(220 * time.Millisecond)
		}
		previous = mode
	}
	if finish || (tap != 0 && mode != link.Sending) {
		stopControl()
		return
	}
	switch mode {
	case link.Sending:
		if tap == 0 {
			if !installTap() {
				warning = "Allow Accessibility and Input Monitoring. Reopen EdgeHop."
				stopControl()
				return
			}
			native.warp(input.Point{X: float64(macWidth - 64), Y: float64(motion.ReturnY())})
		} else if !native.enabled(tap) {
			warning = "Mac control stopped. Try again."
			stopControl()
		}
	case link.Requesting:
		if time.Since(waiting) > 2*time.Second {
			warning = "PC did not respond. Reconnecting."
			s.Abort()
		}
	case link.Receiving:
		edgeArmed = false
	case link.Idle:
		if time.Now().Before(cooldown) {
			return
		}
		p, ok := location()
		if !ok {
			return
		}
		bounds := q.bounds(q.mainDisplay())
		if p.Y < 0 || p.Y >= bounds.H {
			return
		}
		if p.X < bounds.W-7 {
			edgeArmed = true
		}
		if edgeArmed && p.X >= bounds.W-2 && p.X < bounds.W+1 {
			edgeArmed = false
			startControl(false)
		}
	}
}
func tapped(_ uintptr, kind uint32, e, ref uintptr) uintptr {
	if kind == 0xfffffffe || kind == 0xffffffff {
		finish = true
		return e
	}
	if e == 0 || current == nil || current.Mode() != link.Sending || finish || native.get(e, 42) == edgehopEvent {
		return e
	}
	get := func(k uint32) int32 { return int32(native.get(e, k)) }
	var f link.Frame
	switch kind {
	case 5, 6, 7, 27:
		dx, dy := get(4), get(5)
		if dx == 0 && dy == 0 {
			return 0
		}
		f = motion.Move(dx, dy)
		if f.Kind == link.Leave {
			finish = true
			return 0
		}
	case 1, 2, 3, 4, 25, 26:
		button := get(3)
		if button < 0 || button > 4 {
			return 0
		}
		f = motion.Click(button, int32(kind&1))
	case 22:
		v, h := get(96), get(97)
		if v == 0 && h == 0 {
			v = get(11) * 60
			h = get(12) * 60
		}
		f = link.Frame{Kind: link.Scroll, A: max(-19000, min(19000, 2*v)), B: max(-19000, min(19000, -2*h))}
	case 10, 11, 12:
		code := uint16(get(9))
		vk, ok := input.WindowsKey[code]
		if !ok {
			return 0
		}
		flags := native.getFlags(e)
		if code == 53 && kind == 10 && flags&(1<<18) != 0 && flags&(1<<19) != 0 {
			finish = true
			return 0
		}
		down := kind == 10
		if kind == 12 {
			if code == 57 {
				if !current.Send(link.Frame{Kind: link.Key, A: vk, B: 1}) {
					finish = true
				}
				down = false
			} else {
				mask := input.Modifier[code]
				if mask == 0 {
					return 0
				}
				down = flags&mask != 0 && !modifiers[code]
				modifiers[code] = down
			}
		}
		f = link.Frame{Kind: link.Key, A: vk}
		if down {
			f.B = 1
		}
	default:
		return e
	}
	if !current.Send(f) {
		finish = true
	}
	return 0
}
