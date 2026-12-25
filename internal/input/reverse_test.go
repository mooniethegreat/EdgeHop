package input

import (
	"edgehop/internal/link"
	"testing"
)

func TestMacToPC(t *testing.T) {
	var p Pointer
	f := p.StartFromMac(900, 450, link.Size{Width: 3840, Height: 1080})
	if f.A != 12 || f.B != 540 || p.ReturnY() != 450 {
		t.Fatal(f)
	}
	if p.Move(114, 7).A != 126 {
		t.Fatal("wrong direction")
	}
	p.Click(0, 1)
	if p.Move(-250, 0).Kind != link.Move {
		t.Fatal("drag crossed")
	}
	p.Click(0, 0)
	if p.Move(-1, 0).Kind != link.Leave {
		t.Fatal("couldn't return")
	}
	if p.Manual().A != 1920 || p.Y != 540 {
		t.Fatal("manual switch")
	}
	for k, v := range Keys {
		if WindowsKey[v] != k {
			t.Fatal("key map", k, v)
		}
	}
}
