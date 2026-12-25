package main

import (
	"edgehop/internal/input"
	"edgehop/internal/link"
	"errors"
	"time"
	"unsafe"
)

// Native x64 INPUT layout. The private desktop is never switched. Windows
// may reject injection into elevated apps and the secure desktop.
type mouseInput struct {
	Kind, Pad         uint32
	X, Y              int32
	Data, Flags, Time uint32
	Extra             uintptr
}
type keyboardInput struct {
	Kind, Pad     uint32
	VK, Scan      uint16
	Flags, Time   uint32
	Extra, Unused uintptr
}

var sendInput = user.NewProc("SendInput")
var errInjection = errors.New("Windows blocked input. Check the active desktop")

type pcReceiver struct {
	size    link.Size
	engaged bool
	held    map[int32]bool
	buttons [5]bool
}

func (*pcReceiver) Display() (link.Size, bool) {
	w, h := int32(win("GetSystemMetrics", 0)), int32(win("GetSystemMetrics", 1))
	return link.Size{Width: w, Height: h}, w >= 32 && h >= 32 && !suspended.Load()
}
func press(vk int32, down bool) error {
	var flags uint32
	switch vk {
	case 0x10d:
		vk = 13
		flags = 1
	case 0xa3, 0xa5, 0x5b, 0x5c, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2d, 0x2e, 0x6f, 0x90:
		flags = 1
	}
	if !down {
		flags |= 2
	}
	k := keyboardInput{Kind: 1, VK: uint16(vk), Flags: flags}
	ok, _, _ := sendInput.Call(1, uintptr(unsafe.Pointer(&k)), unsafe.Sizeof(k))
	if ok != 1 {
		return errInjection
	}
	return nil
}
func mouseEvent(flags uint32, data int32) error {
	m := mouseInput{Flags: flags, Data: uint32(data)}
	ok, _, _ := sendInput.Call(1, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m))
	if ok != 1 {
		return errInjection
	}
	return nil
}
func click(i int32, down bool) error {
	flag := [...]uint32{2, 8, 32, 128, 128}[i]
	if !down {
		flag *= 2
	}
	return mouseEvent(flag, max(0, i-2))
}
func (r *pcReceiver) Release() {
	for k := range r.held {
		_ = press(k, false)
	}
	for i, b := range r.buttons {
		if b {
			_ = click(int32(i), false)
		}
	}
	*r = pcReceiver{}
}
func (r *pcReceiver) Apply(f link.Frame) error {
	if suspended.Load() {
		return errInjection
	}
	if f.Kind == link.Enter {
		size, ok := r.Display()
		if !ok || r.engaged {
			return errInjection
		}
		r.size = size
		r.engaged = true
		r.held = map[int32]bool{}
	}
	if !r.engaged {
		return errInjection
	}
	switch f.Kind {
	case link.Enter, link.Move:
		if f.A < 0 || f.B < 0 || f.A >= r.size.Width || f.B >= r.size.Height {
			return errInjection
		}
		if !place(point{f.A, f.B}) {
			return errInjection
		}
		if f.Kind == link.Enter {
			// Read back the native cursor before granting the other end control.
			for i := 0; i < 4; i++ {
				if p, ok := cursor(); ok && p.X >= f.A-2 && p.X <= f.A+2 && p.Y >= f.B-2 && p.Y <= f.B+2 {
					return nil
				}
				time.Sleep(4 * time.Millisecond)
			}
			return errInjection
		}
	case link.Button:
		if f.A < 0 || f.A >= 5 || (f.B != 0 && f.B != 1) {
			return errInjection
		}
		if err := click(f.A, f.B == 1); err != nil {
			return err
		}
		r.buttons[f.A] = f.B == 1
	case link.Key:
		if _, ok := input.Keys[f.A]; !ok || (f.B != 0 && f.B != 1) {
			return errInjection
		}
		if err := press(f.A, f.B == 1); err != nil {
			return err
		}
		if f.B == 1 {
			r.held[f.A] = true
		} else {
			delete(r.held, f.A)
		}
	case link.Scroll:
		if f.A < -20000 || f.A > 20000 || f.B < -20000 || f.B > 20000 {
			return errInjection
		}
		if f.A != 0 {
			if err := mouseEvent(0x800, f.A); err != nil {
				return err
			}
		}
		if f.B != 0 {
			return mouseEvent(0x1000, f.B)
		}
	case link.Leave:
		r.Release()
	default:
		return errInjection
	}
	return nil
}
