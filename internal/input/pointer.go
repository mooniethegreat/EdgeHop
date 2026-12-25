package input

import "edgehop/internal/link"

// Top and Bottom describe the source display. Reverse enters the PC from the Mac.
type Pointer struct {
	Top, Bottom int32
	X, Y        int32
	Target      link.Size
	Reverse     bool
	Buttons     uint32
}

func scale(y, h, target int32) int32 {
	y = max(0, min(h-1, y))
	return int32((int64(y)*int64(target-1) + int64(h-1)/2) / int64(h-1))
}
func (p *Pointer) Start(top, bottom, y int32, mac link.Size) link.Frame {
	*p = Pointer{Top: top, Bottom: bottom, Target: mac, X: mac.Width - 4, Y: scale(y-top, bottom-top, mac.Height)}
	return link.Frame{Kind: link.Enter, A: p.X, B: p.Y}
}
func (p *Pointer) StartFromMac(height, y int32, pc link.Size) link.Frame {
	f := p.Start(0, height, y, pc)
	p.Reverse = true
	p.X = 12
	f.A = p.X
	return f
}
func (p *Pointer) Manual() link.Frame {
	p.X = p.Target.Width / 2
	p.Y = p.Target.Height / 2
	return link.Frame{Kind: link.Enter, A: p.X, B: p.Y}
}
func (p *Pointer) ReturnY() int32 { return p.Top + scale(p.Y, p.Target.Height, p.Bottom-p.Top) }
func (p *Pointer) Move(dx, dy int32) link.Frame {
	p.Y = max(0, min(p.Target.Height-1, p.Y+dy))
	next := p.X + dx
	if ((!p.Reverse && next >= p.Target.Width) || (p.Reverse && next < 0)) && p.Buttons == 0 {
		return link.Frame{Kind: link.Leave}
	}
	p.X = max(0, min(p.Target.Width-1, next))
	return link.Frame{Kind: link.Move, A: p.X, B: p.Y}
}
func (p *Pointer) Click(button, down int32) link.Frame {
	p.Buttons &^= 1 << button
	p.Buttons |= uint32(down) << button
	return link.Frame{Kind: link.Button, A: button, B: down}
}
