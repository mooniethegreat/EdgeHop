package input

import (
	"edgehop/internal/link"
	"errors"
	"sync/atomic"
	"time"
)

type Point struct{ X, Y float64 }
type Events interface {
	Display() (link.Size, bool)
	Mouse(kind, button uint32, where Point, dx, dy int64, clicks int64, flags uint64)
	Key(code uint16, down, repeat bool, flags uint64)
	Scroll(vertical, horizontal int32, where Point, flags uint64)
}
type Receiver struct {
	Events
	Engaged    atomic.Bool
	size       link.Size
	pos        Point
	held       map[uint16]bool
	buttons    [5]bool
	last       Point
	lastTime   time.Time
	lastButton int
	count      int64
	caps       bool
}

var errFrame = errors.New("invalid input frame")

func (r *Receiver) flags() uint64 {
	var flags uint64
	for code := range r.held {
		flags |= Modifier[code]
	}
	if r.caps {
		flags |= 1 << 16
	}
	return flags
}
func (r *Receiver) Apply(f link.Frame) error {
	if f.Kind == link.Enter {
		size, ok := r.Display()
		if !ok || r.Engaged.Load() {
			return errFrame
		}
		r.size = size
		r.held = make(map[uint16]bool)
		r.Engaged.Store(true)
	}
	if !r.Engaged.Load() {
		return errFrame
	}
	switch f.Kind {
	case link.Enter, link.Move:
		if f.A < 0 || f.B < 0 || f.A >= r.size.Width || f.B >= r.size.Height {
			return errFrame
		}
		next := Point{float64(f.A), float64(f.B)}
		if f.Kind == link.Enter {
			r.pos = next
		}
		kind, button := uint32(5), uint32(0)
		for i, b := range r.buttons {
			if b {
				kind = []uint32{6, 7, 27, 27, 27}[i]
				button = uint32(i)
				break
			}
		}
		r.Mouse(kind, button, next, int64(next.X-r.pos.X), int64(next.Y-r.pos.Y), r.count, r.flags())
		r.pos = next
	case link.Button:
		if f.A < 0 || f.A >= int32(len(r.buttons)) || (f.B != 0 && f.B != 1) {
			return errFrame
		}
		r.button(int(f.A), f.B == 1)
	case link.Scroll:
		if f.A < -20000 || f.A > 20000 || f.B < -20000 || f.B > 20000 {
			return errFrame
		}
		r.Scroll(f.A, f.B, r.pos, r.flags())
	case link.Key:
		code, ok := Keys[f.A]
		if !ok || (f.B != 0 && f.B != 1) {
			return errFrame
		}
		r.key(code, f.B == 1)
	case link.Leave:
		r.Release()
	default:
		return errFrame
	}
	return nil
}
func (r *Receiver) key(code uint16, down bool) {
	repeat := r.held[code]
	if down {
		if code == 57 && !repeat {
			r.caps = !r.caps
		}
		r.held[code] = true
	} else {
		delete(r.held, code)
	}
	r.Key(code, down, down && repeat, r.flags())
}
func (r *Receiver) button(b int, down bool) {
	if down {
		dx, dy := r.pos.X-r.last.X, r.pos.Y-r.last.Y
		if time.Since(r.lastTime) < 450*time.Millisecond && b == r.lastButton && dx*dx+dy*dy <= 25 {
			r.count++
		} else {
			r.count = 1
		}
		r.lastTime = time.Now()
		r.lastButton = b
		r.last = r.pos
	}
	r.buttons[b] = down
	kind := []uint32{1, 3, 25, 25, 25}[b]
	if !down {
		kind++
	}
	r.Mouse(kind, uint32(b), r.pos, 0, 0, r.count, r.flags())
}
func (r *Receiver) Release() {
	if !r.Engaged.Swap(false) {
		return
	}
	for i, b := range r.buttons {
		if b {
			r.button(i, false)
		}
	}
	for code := range r.held {
		if Modifier[code] == 0 {
			r.key(code, false)
		}
	}
	for code := range r.held {
		r.key(code, false)
	}
	r.lastTime = time.Time{}
	r.caps = false
}
