package main

import (
	"edgehop/internal/input"
	"edgehop/internal/link"
	"golang.org/x/sys/windows"
	"sync/atomic"
	"time"
	"unsafe"
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type mouseData struct {
	Pt                point
	Data, Flags, Time uint32
	Extra             uintptr
}
type keyData struct {
	VK, Scan, Flags, Time uint32
	Extra                 uintptr
}
type monitorInfo struct {
	Size         uint32
	Screen, Work rect
	Flags        uint32
}

var (
	mouseProc                            = windows.NewCallback(onMouse)
	keyProc                              = windows.NewCallback(onKey)
	next                                 = user.NewProc("CallNextHookEx")
	setHook                              = user.NewProc("SetWindowsHookExW")
	unhook                               = user.NewProc("UnhookWindowsHookEx")
	keyState                             = user.NewProc("GetAsyncKeyState")
	getCursor                            = user.NewProc("GetCursorPos")
	setCursor                            = user.NewProc("SetCursorPos")
	mouseHook, keyboardHook              uintptr
	live                                 *link.Session
	remote, armed, locked, exitRequested bool
	suspended                            atomic.Bool
	blockedUntil, requested              time.Time
	left                                 int32
	park                                 point
	pointer                              input.Pointer
	held                                 [256]bool
	lastMode                             uint32
	problem                              string
)

func cursor() (point, bool) {
	var p point
	ok, _, _ := getCursor.Call(uintptr(unsafe.Pointer(&p)))
	return p, ok != 0
}
func place(p point) bool { ok, _, _ := setCursor.Call(uintptr(p.X), uintptr(p.Y)); return ok != 0 }
func setLive(s *link.Session) {
	if s == live {
		return
	}
	leave()
	live = s
	armed = false
	lastMode = link.Idle
	blockedUntil = time.Now().Add(180 * time.Millisecond)
}
func leave() {
	was := remote
	remote = false
	armed = false
	exitRequested = false
	if keyboardHook != 0 {
		unhook.Call(keyboardHook)
		keyboardHook = 0
	}
	if mouseHook != 0 {
		unhook.Call(mouseHook)
		mouseHook = 0
	}
	held = [256]bool{}
	if live != nil {
		switch live.Mode() {
		case link.Sending:
			live.Send(link.Frame{Kind: link.Leave})
		case link.Requesting:
			live.Abort()
		}
	}
	if was {
		win("ShowWindow", badge, 0)
		place(point{left + 18, pointer.ReturnY()})
	}
	blockedUntil = time.Now().Add(220 * time.Millisecond)
}
func requestControl(p point, manual bool) {
	if live == nil || !live.Alive() || live.Mode() != link.Idle || locked {
		return
	}
	packed := uintptr(uint32(p.X)) | uintptr(uint32(p.Y))<<32
	m := win("MonitorFromPoint", packed, 2)
	mi := monitorInfo{Size: 40}
	if m == 0 || win("GetMonitorInfoW", m, uintptr(unsafe.Pointer(&mi))) == 0 {
		problem = "Cannot read the PC display."
		return
	}
	area := mi.Screen
	left = area.Left
	// Suppress crossing during a drag or a shortcut, without testing unrelated
	// toggles and reserved virtual keys on every mouse move.
	for _, vk := range []uintptr{1, 2, 4, 5, 6, 16, 17, 18, 91, 92} {
		if v, _, _ := keyState.Call(vk); v&0x8000 != 0 {
			return
		}
	}
	start := pointer.Start(area.Top, area.Bottom, p.Y, live.Size)
	if manual {
		start = pointer.Manual()
	} else {
		pointer.X = live.Size.Width - 13
		start.A = pointer.X
	}
	park = point{left + int32(px(164)), (area.Top + area.Bottom) / 2}
	problem = ""
	armed = false
	requested = time.Now()
	live.Send(start)
}
func beginCapture() {
	if remote {
		return
	}
	var e error
	mouseHook, _, e = setHook.Call(14, mouseProc, instance, 0)
	if mouseHook != 0 {
		keyboardHook, _, e = setHook.Call(13, keyProc, instance, 0)
	}
	if mouseHook == 0 || keyboardHook == 0 {
		problem = "Windows could not start controls. " + e.Error()
		leave()
		return
	}
	remote = true
	win("SetWindowPos", badge, ^uintptr(0), uintptr(park.X-int32(px(142))), uintptr(park.Y-int32(px(28))), px(284), px(56), 0x50)
	if !place(park) {
		problem = "Windows blocked the cursor."
		leave()
	}
}
func send(f link.Frame) {
	if live == nil || !live.Send(f) {
		exitRequested = true
	}
}

// Observe the actual desktop cursor on the UI thread. The old hook canceled
// WM_MOUSEMOVE before Windows could reliably update the cursor position.
func pump() {
	if live == nil || !live.Alive() || locked {
		if remote {
			leave()
		}
		return
	}
	mode := live.Mode()
	if mode != lastMode {
		if mode == link.Idle {
			armed = false
			blockedUntil = time.Now().Add(220 * time.Millisecond)
		}
		lastMode = mode
	}
	if exitRequested {
		leave()
		return
	}
	if mode != link.Sending && remote {
		leave()
		return
	}
	switch mode {
	case link.Receiving:
		armed = false
	case link.Requesting:
		if time.Since(requested) > 2*time.Second {
			problem = "No reply from Mac. Reconnecting."
			live.Abort()
		}
	case link.Sending:
		if !remote {
			beginCapture()
			return
		}
		p, ok := cursor()
		if !ok {
			problem = "Lost Windows cursor access."
			leave()
			return
		}
		if p == park {
			return
		}
		f := pointer.Move(p.X-park.X, p.Y-park.Y)
		if f.Kind == link.Leave {
			leave()
			return
		}
		if !place(park) {
			leave()
			return
		}
		send(f)
	case link.Idle:
		p, ok := cursor()
		if !ok {
			return
		}
		x := int32(win("GetSystemMetrics", 76))
		if p.X > x+6 {
			armed = true
		}
		if armed && p.X <= x+1 && time.Now().After(blockedUntil) {
			armed = false
			requestControl(p, false)
		}
	}
}
func onMouse(code int32, msg uintptr, d *mouseData) uintptr {
	// Let physical motion reach the desktop. Only clicks and scrolling need
	// suppression. Never echo synthetic input received from the other end.
	if code >= 0 && remote && d.Flags&1 == 0 && live.Mode() == link.Sending {
		switch msg {
		case 0x201, 0x202, 0x204, 0x205, 0x207, 0x208, 0x20b, 0x20c:
			b := int32((msg - 0x201) / 3)
			down := int32(1 - (msg-0x201)%3)
			if msg >= 0x20b {
				b = 2 + int32(d.Data>>16)
				down = int32(0x20c - msg)
				if b < 3 || b > 4 {
					return 1
				}
			}
			send(pointer.Click(b, down))
			return 1
		case 0x20a, 0x20e:
			delta := int32(int16(d.Data >> 16))
			f := link.Frame{Kind: link.Scroll}
			if msg == 0x20a {
				f.A = delta
			} else {
				f.B = delta
			}
			send(f)
			return 1
		}
	}
	r, _, _ := next.Call(0, uintptr(code), msg, uintptr(unsafe.Pointer(d)))
	return r
}
func onKey(code int32, msg uintptr, d *keyData) uintptr {
	if code < 0 || !remote || d.Flags&16 != 0 || live.Mode() != link.Sending {
		r, _, _ := next.Call(0, uintptr(code), msg, uintptr(unsafe.Pointer(d)))
		return r
	}
	vk := int32(d.VK)
	if vk < 0 || vk >= 256 {
		return 1
	}
	down := d.Flags&128 == 0
	held[vk] = down
	if down && vk == 27 && (held[0xa2] || held[0xa3] || held[17]) && (held[0xa4] || held[0xa5] || held[18]) {
		exitRequested = true
		return 1
	}
	if vk == 13 && d.Flags&1 != 0 {
		vk = 0x10d
	}
	if _, ok := input.Keys[vk]; ok {
		f := link.Frame{Kind: link.Key, A: vk}
		if down {
			f.B = 1
		}
		send(f)
	}
	return 1
}
