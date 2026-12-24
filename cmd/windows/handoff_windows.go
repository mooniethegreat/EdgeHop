package main

import (
	"edgehop/internal/input"
	"edgehop/internal/link"
	"golang.org/x/sys/windows"
	"time"
	"unsafe"
)

// All hook and UI state lives on the message loop's locked OS thread.
// The network worker owns the socket. No network or disk I/O inside hooks.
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
	mouseProc                       = windows.NewCallback(onMouse)
	keyProc                         = windows.NewCallback(onKey)
	next                            = user.NewProc("CallNextHookEx")
	setHook                         = user.NewProc("SetWindowsHookExW")
	unhook                          = user.NewProc("UnhookWindowsHookEx")
	keyState                        = user.NewProc("GetAsyncKeyState")
	getCursor                       = user.NewProc("GetCursorPos")
	setCursor                       = user.NewProc("SetCursorPos")
	mouseHook, keyboardHook         uintptr
	live                            *link.Session
	remote, armed, locked, changing bool
	blockedUntil                    time.Time
	left                            int32
	pointer                         input.Pointer
	held                            [256]bool
)

func setLive(s *link.Session) {
	if s == live {
		return
	}
	leave()
	if mouseHook != 0 {
		unhook.Call(mouseHook)
		mouseHook = 0
	}
	live = nil
	armed = false
	if s == nil || !s.Alive() {
		return
	}
	mouseHook, _, _ = setHook.Call(14, mouseProc, instance, 0)
	if mouseHook == 0 {
		s.Abort()
		return
	}
	live = s
}
func leave() {
	if !remote {
		return
	}
	remote = false
	armed = false
	changing = true
	if keyboardHook != 0 {
		unhook.Call(keyboardHook)
		keyboardHook = 0
	}
	held = [256]bool{}
	if live != nil {
		live.Send(link.Frame{Kind: link.Leave})
	}
	win("ShowWindow", badge, 0)
	setCursor.Call(uintptr(left+14), uintptr(pointer.ReturnY()))
	changing = false
	blockedUntil = time.Now().Add(150 * time.Millisecond)
}
func send(f link.Frame) {
	if !live.Send(f) {
		leave()
	}
}
func enter(m rect, y int32) {
	// Do not split a local chord, click or drag across two computers.
	for vk := uintptr(1); vk <= 254; vk++ {
		if down, _, _ := keyState.Call(vk); down&0x8000 != 0 {
			return
		}
	}
	keyboardHook, _, _ = setHook.Call(13, keyProc, instance, 0)
	if keyboardHook == 0 {
		return
	}
	armed = false
	left = m.Left
	changing = true
	defer func() { changing = false }()
	if !live.Send(pointer.Start(m.Top, m.Bottom, y, live.Size)) {
		unhook.Call(keyboardHook)
		keyboardHook = 0
		return
	}
	remote = true
	// Put the PC cursor inside our own non-activating banner. Suppressing the
	// physical moves keeps the pointer here, away from the desktop boundaries.
	x := m.Left + int32(px(14))
	cy := (m.Top + m.Bottom) / 2
	win("SetWindowPos", badge, ^uintptr(0), uintptr(x), uintptr(cy-int32(px(28))), px(284), px(56), 0x50)
	if ok, _, _ := setCursor.Call(uintptr(x+int32(px(142))), uintptr(cy)); ok == 0 {
		leave()
	}
}
func onMouse(code int32, msg uintptr, d *mouseData) uintptr {
	if code < 0 || changing || d.Flags&1 != 0 || live == nil {
		r, _, _ := next.Call(0, uintptr(code), msg, uintptr(unsafe.Pointer(d)))
		return r
	}
	if !live.Alive() {
		leave()
	} else if !remote && msg == 0x200 && !locked {
		x, y := d.Pt.X, d.Pt.Y
		minX := int32(win("GetSystemMetrics", 76))
		if x > minX+6 {
			armed = true
		}
		if armed && x <= minX && time.Now().After(blockedUntil) {
			armed = false
			packed := uintptr(uint32(minX)) | uintptr(uint32(y))<<32
			monitor := win("MonitorFromPoint", packed, 0)
			mi := monitorInfo{Size: 40}
			if monitor != 0 && win("GetMonitorInfoW", monitor, uintptr(unsafe.Pointer(&mi))) != 0 {
				enter(mi.Screen, y)
				if remote {
					return 1
				}
			}
		}
	} else if remote {
		switch msg {
		case 0x200:
			var here point
			ok, _, _ := getCursor.Call(uintptr(unsafe.Pointer(&here)))
			if ok == 0 {
				leave()
				return 1
			}
			dx, dy := d.Pt.X-here.X, d.Pt.Y-here.Y
			if dx == 0 && dy == 0 {
				return 1
			}
			f := pointer.Move(dx, dy)
			if f.Kind == link.Leave {
				leave()
			} else {
				send(f)
			}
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
		case 0x20a, 0x20e:
			delta := int32(int16(d.Data >> 16))
			f := link.Frame{Kind: link.Scroll}
			if msg == 0x20a {
				f.A = delta
			} else {
				f.B = delta
			}
			send(f)
		}
		return 1
	}
	r, _, _ := next.Call(0, uintptr(code), msg, uintptr(unsafe.Pointer(d)))
	return r
}
func onKey(code int32, msg uintptr, d *keyData) uintptr {
	if code < 0 || !remote || d.Flags&16 != 0 {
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
		leave()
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
