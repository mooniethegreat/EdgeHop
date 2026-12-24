package main

import "unsafe"

type paintStruct struct {
	DC                   uintptr
	Erase                int32
	Invalid              rect
	Restore, Incremental int32
	Reserved             [32]byte
}

func rgb(color uintptr) uintptr { return (color&255)<<16 | color&0xff00 | color>>16 }
func fill(dc uintptr, x, y, w, h int, color uintptr) {
	b := draw("CreateSolidBrush", rgb(color))
	r := rect{int32(px(x)), int32(px(y)), int32(px(x + w)), int32(px(y + h))}
	win("FillRect", dc, uintptr(unsafe.Pointer(&r)), b)
	draw("DeleteObject", b)
}
func text(dc uintptr, x, y, w, h, i int, color uintptr, s string, center bool) {
	draw("SetTextColor", dc, rgb(color))
	draw("SelectObject", dc, fonts[i])
	r := rect{int32(px(x)), int32(px(y)), int32(px(x + w)), int32(px(y + h))}
	flags := uintptr(0x8824)
	if center {
		flags++
	}
	win("DrawTextW", dc, uintptr(unsafe.Pointer(wide(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
}
func paint(hwnd uintptr, small bool) {
	var ps paintStruct
	dc := win("BeginPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
	defer win("EndPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
	draw("SetBkMode", dc, 1)
	const (
		amber = 0xffc591
		ink   = 0x171715
		muted = 0x56534e
		white = 0xedeae1
	)
	if small {
		fill(dc, 0, 0, 284, 56, ink)
		fill(dc, 0, 0, 4, 56, amber)
		text(dc, 0, 5, 284, 23, 3, amber, "Controlling Mac", true)
		text(dc, 0, 27, 284, 22, 1, white, "Ctrl + Alt + Esc to return", true)
		return
	}
	fill(dc, 0, 0, 488, 446, 0xf0f0f0)
	fill(dc, 0, 0, 488, 134, ink)
	win("DrawIconEx", dc, px(24), px(6), icon, px(30), px(30), 0, 0, 3)
	text(dc, 61, 6, 252, 30, 5, white, "M U N A R L A B S", false)
	text(dc, 388, 6, 80, 30, 5, amber, "EDGEHOP", false)
	fill(dc, 26, 40, 436, 1, 0x403e3b)
	for i, s := range []string{"Mac", "Windows"} {
		x := 67 + 226*i
		color := uintptr(0x958e82)
		if i == 1 || state.Live != nil {
			color = amber
		}
		fill(dc, x, 53, 128, 58, color)
		fill(dc, x+2, 55, 124, 54, ink)
		fill(dc, x+61, 111, 6, 7, color)
		fill(dc, x+44, 118, 40, 2, color)
		text(dc, x, 55, 128, 54, 3, white, s, true)
	}
	text(dc, 194, 55, 100, 52, 4, amber, "⇄", true)
	heading := "Connect your Mac"
	msg := state.Message
	if state.Address == "" {
		msg = "Open EdgeHop on the Mac and enter its address below."
	}
	if state.Paired {
		heading = "Waiting for Mac"
	}
	if state.Live != nil {
		heading = "Ready to switch"
		msg = "Move off the PC’s left edge. Move right on the Mac to return."
	}
	if state.Paused {
		heading = "Sharing paused"
		msg = "Resume to reconnect to this Mac."
	}
	if state.Pending != nil {
		heading = "Pairing number     " + state.Pending.Code
		msg = "Choose Match only if the Mac shows the same number."
	}
	text(dc, 25, 146, 439, 36, 2, ink, heading, false)
	text(dc, 26, 184, 438, 25, 0, muted, msg, false)
	text(dc, 26, 219, 438, 26, 1, ink, "MAC IPv4 ADDRESS", false)
	text(dc, 26, 291, 440, 30, 0, muted, "Ctrl + Alt + Esc brings control straight back to Windows.", false)
	fill(dc, 26, 330, 436, 1, 0xd8d5cc)
	fill(dc, 0, 392, 488, 54, 0xe7e4db)
	text(dc, 25, 392, 295, 54, 1, muted, "Close to keep EdgeHop in the system tray.", false)
}
