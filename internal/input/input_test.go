package input

import (
	"edgehop/internal/link"
	"testing"
)

func TestEdgeMapping(t *testing.T) {
	var p Pointer
	mac := link.Size{Width: 1512, Height: 982}
	for _, test := range [][2]int32{{-200, 0}, {879, 981}, {340, 491}} {
		f := p.Start(-200, 880, test[0], mac)
		if f.A != 1508 || f.B != test[1] || p.ReturnY() != test[0] {
			t.Fatalf("entry %+v, return %d", f, p.ReturnY())
		}
	}
	if p.Move(-20, -9999).Kind != link.Move || p.Y != 0 {
		t.Fatal("upper bound")
	}
	p.Click(0, 1)
	if p.Move(6000, 4000).Kind == link.Leave || p.X != 1511 || p.ReturnY() != 879 {
		t.Fatal("drag escaped")
	}
	p.Click(0, 0)
	if p.Move(1, 0).Kind != link.Leave {
		t.Fatal("didn't return")
	}
}

type mock struct {
	mouse  uint32
	count  int64
	keys   map[uint16]bool
	flags  uint64
	repeat bool
}

func (m *mock) Display() (link.Size, bool) { return link.Size{Width: 1400, Height: 900}, true }
func (m *mock) Mouse(kind, b uint32, p Point, x, y, c int64, flags uint64) {
	m.mouse = kind
	m.count = c
}
func (m *mock) Key(code uint16, down, repeat bool, flags uint64) {
	m.keys[code] = down
	m.flags = flags
	m.repeat = repeat
}
func (m *mock) Scroll(v, h int32, p Point, flags uint64) {}
func TestReleaseAndModifiers(t *testing.T) {
	screen := &mock{keys: map[uint16]bool{}}
	r := Receiver{Events: screen}
	send := func(k uint32, a, b int32) {
		t.Helper()
		if err := r.Apply(link.Frame{Kind: k, A: a, B: b}); err != nil {
			t.Fatal(err)
		}
	}
	if r.Apply(link.Frame{Kind: link.Key, A: 65, B: 1}) == nil {
		t.Fatal("unfocused input")
	}
	send(link.Enter, 1390, 10)
	send(link.Key, 0x5b, 1)
	send(link.Key, 'C', 1)
	send(link.Key, 'C', 1)
	if !screen.keys[8] || !screen.repeat || screen.flags != 1<<20 {
		t.Fatal("Command+C")
	}
	send(link.Button, 0, 1)
	send(link.Button, 0, 0)
	send(link.Button, 0, 1)
	if screen.count != 2 {
		t.Fatal("double click")
	}
	send(link.Move, 880, 812)
	if screen.mouse != 6 {
		t.Fatal("drag")
	}
	r.Release()
	r.Release()
	if screen.mouse != 2 || screen.flags != 0 || screen.keys[8] || screen.keys[55] || r.Engaged.Load() {
		t.Fatal("input stuck")
	}
	send(link.Enter, 1, 2)
	if r.Apply(link.Frame{Kind: link.Move, A: -1}) == nil || r.Apply(link.Frame{Kind: link.Button, A: 9}) == nil {
		t.Fatal("invalid packet")
	}
	send(link.Leave, 0, 0)
}
