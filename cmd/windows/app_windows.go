package main

import (
	"context"
	"edgehop/internal/link"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

var (
	user                                                                     = windows.NewLazySystemDLL("user32.dll")
	kernel                                                                   = windows.NewLazySystemDLL("kernel32.dll")
	shell                                                                    = windows.NewLazySystemDLL("shell32.dll")
	gdi                                                                      = windows.NewLazySystemDLL("gdi32.dll")
	wts                                                                      = windows.NewLazySystemDLL("wtsapi32.dll")
	instance, mainWindow, badge, address, connect, forget, login, quit, icon uintptr
	scale                                                                    = 96
	className                                                                = wide("EdgeHopControllerV1")
	badgeName                                                                = wide("EdgeHopBadgeV1")
	taskbarCreated                                                           uintptr
	manager                                                                  *link.Manager
	state                                                                    link.State
	fonts                                                                    [6]uintptr
)

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

//go:uintptrescapes
func win(name string, a ...uintptr) uintptr { r, _, _ := user.NewProc(name).Call(a...); return r }

//go:uintptrescapes
func draw(name string, a ...uintptr) uintptr { r, _, _ := gdi.NewProc(name).Call(a...); return r }
func px(v int) uintptr                       { return uintptr(v * scale / 96) }
func info(s string) {
	win("MessageBoxW", mainWindow, uintptr(unsafe.Pointer(wide(s))), uintptr(unsafe.Pointer(wide("EdgeHop"))), 0x40)
}
func check(err error) {
	if err != nil {
		info(err.Error())
	}
}

type windowClass struct {
	Style                                          uint32
	Callback                                       uintptr
	ClassExtra, WindowExtra                        int32
	Instance, Icon, Cursor, Background, Menu, Name uintptr
}
type message struct {
	Hwnd, Msg, W, L uintptr
	Time            uint32
	Point           point
	Private         uint32
}
type notifyData struct {
	Size                uint32
	Wnd                 uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, Mask         uint32
	Info                [256]uint16
	Timeout             uint32
	Title               [64]uint16
	InfoFlags           uint32
	Guid                windows.GUID
	Balloon             uintptr
}

const (
	trayEvent = 0x8001
	runKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
)

func tray(command uintptr) {
	data := notifyData{Wnd: mainWindow, ID: 1, Flags: 7, Callback: trayEvent, Icon: icon}
	data.Size = uint32(unsafe.Sizeof(data))
	copy(data.Tip[:], windows.StringToUTF16("EdgeHop by MunarLabs  •  Mouse and keyboard sharing"))
	shell.NewProc("Shell_NotifyIconW").Call(command, uintptr(unsafe.Pointer(&data)))
}
func toggleLogin(update bool) {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		check(err)
		return
	}
	defer key.Close()
	_, _, err = key.GetStringValue("EdgeHop")
	enabled := err == nil
	if update {
		if enabled {
			err = key.DeleteValue("EdgeHop")
		} else {
			exe, e := os.Executable()
			if e != nil {
				check(e)
				return
			}
			err = key.SetStringValue("EdgeHop", `"`+exe+`" --login`)
		}
		if err == nil {
			enabled = !enabled
		} else {
			check(err)
		}
	}
	v := uintptr(0)
	if enabled {
		v = 1
	}
	win("SendMessageW", login, 0xf1, v, 0)
}
func show() {
	win("ShowWindow", mainWindow, 9)
	win("SetForegroundWindow", mainWindow)
}
func child(kind, title string, id, style, x, y, w, h int) uintptr {
	extra := uintptr(0)
	if kind == "EDIT" {
		extra = 0x200
	}
	c := win("CreateWindowExW", extra, uintptr(unsafe.Pointer(wide(kind))), uintptr(unsafe.Pointer(wide(title))), uintptr(0x50010000|style), px(x), px(y), px(w), px(h), mainWindow, uintptr(id), instance, 0)
	win("SendMessageW", c, 0x30, fonts[0], 1)
	return c
}
func label(hwnd uintptr, s string) { win("SetWindowTextW", hwnd, uintptr(unsafe.Pointer(wide(s)))) }

var controlButton uintptr
var nextPaint time.Time
var panel link.Panel
var shownMode uint32

func update() {
	s := manager.State()
	session := s.Live
	if locked || s.Paused {
		session = nil
	}
	setLive(session)
	pump()
	nextPanel := s.Panel(false)
	if problem != "" && s.Live != nil && s.Pending == nil && s.Live.Mode() == link.Idle {
		nextPanel.Detail = problem
	}
	mode := s.Live.Mode()
	if mode == link.Receiving && shownMode == mode && s == state && time.Now().Before(nextPaint) {
		return
	}
	if s == state && panel == nextPanel && shownMode == mode {
		return
	}
	old := state
	state = s
	panel = nextPanel
	shownMode = mode
	nextPaint = time.Now().Add(180 * time.Millisecond)
	if s.Pending != nil && s.Pending != old.Pending {
		show()
	}
	commandText, alt := "Connect", "Forget Mac"
	if s.Live != nil {
		commandText = "Pause"
	}
	if s.Paused {
		commandText = "Resume"
	}
	if s.Pending != nil {
		commandText = "Approve PIN"
		alt = "Decline"
		if s.Mine {
			commandText = "Approved"
		}
	}
	label(connect, commandText)
	label(forget, alt)
	enable := func(h uintptr, b bool) {
		var n uintptr
		if b {
			n = 1
		}
		win("EnableWindow", h, n)
	}
	enable(connect, !s.Mine)
	enable(forget, s.Paired || s.Pending != nil)
	enable(address, s.Live == nil && s.Pending == nil)
	if s.Live != nil {
		label(controlButton, panel.Action)
		win("ShowWindow", controlButton, 5)
		win("ShowWindow", address, 0)
	} else {
		win("ShowWindow", controlButton, 0)
		win("ShowWindow", address, 5)
	}
	win("InvalidateRect", mainWindow, 0, 0)
}
func command(cmd uintptr) {
	switch cmd {
	case 2:
		if state.Pending != nil {
			if !state.Mine {
				state.Pending.Decide(true)
			}
			return
		}

		if state.Live != nil {
			setLive(nil)
			check(manager.Pause(true))
			return
		}
		var b [128]uint16
		win("GetWindowTextW", address, uintptr(unsafe.Pointer(&b[0])), 128)
		check(manager.Connect(strings.TrimSpace(windows.UTF16ToString(b[:]))))
	case 3:
		if state.Pending != nil {
			state.Pending.Decide(false)
			check(manager.Pause(true))
			return
		}
		if win("MessageBoxW", mainWindow, uintptr(unsafe.Pointer(wide("Forget this Mac and stop sharing?"))), uintptr(unsafe.Pointer(wide("EdgeHop"))), 0x124) == 6 {
			setLive(nil)
			check(manager.Forget())
			label(address, "")
		}
	case 4:
		toggleLogin(true)
	case 7:
		if live == nil {
			return
		}
		switch live.Mode() {
		case link.Idle:
			if p, ok := cursor(); ok {
				requestControl(p, true)
			}
		case link.Sending:
			leave()
		default:
			live.Abort()
		}
	case 5:
		win("DestroyWindow", mainWindow)
	case 6:
		// The site opens in the user's default browser only on an explicit click.
		result, _, _ := shell.NewProc("ShellExecuteW").Call(mainWindow, uintptr(unsafe.Pointer(wide("open"))), uintptr(unsafe.Pointer(wide("https://munarlabs.com/"))), 0, 0, 1)
		if result <= 32 {
			info("Visit https://munarlabs.com in your browser.")
		}
	}
}
func wndProc(hwnd, msg, w, l uintptr) uintptr {
	if msg == taskbarCreated && msg != 0 {
		tray(0)
		return 0
	}
	switch msg {
	case 0x10:
		win("ShowWindow", hwnd, 0)
		return 0
	case 0x02:
		setLive(nil)
		tray(2)
		wts.NewProc("WTSUnRegisterSessionNotification").Call(hwnd)
		win("PostQuitMessage", 0)
		return 0
	case 0xf:
		paint(hwnd, false)
		return 0
	case 0x14:
		return 1
	case 0x111:
		if w>>16 == 0 {
			command(w & 0xffff)
		}
		return 0
	case 0x113:
		update()
		return 0
	case 0x7e:
		leave()
		armed = false
	case 0x2b1: // WTS session lock/unlock
		if w == 7 || w == 4 || w == 2 {
			locked = true
			suspended.Store(true)
			if live != nil {
				live.Abort()
			}
			setLive(nil)
		}
		if w == 8 || w == 3 || w == 1 {
			locked = false
			suspended.Store(false)
		}
	case 0x218:
		if w == 4 {
			setLive(nil)
			if state.Live != nil {
				state.Live.Abort()
			}
		}
	case trayEvent:
		if l == 0x202 || l == 0x205 {
			show()
		}
		return 0
	case 0x8002:
		show()
		return 0
	}
	return win("DefWindowProcW", hwnd, msg, w, l)
}
func badgeProc(hwnd, msg, w, l uintptr) uintptr {
	switch msg {
	case 0x20:
		win("SetCursor", 0)
		return 1
	case 0xf:
		paint(hwnd, true)
		return 0
	case 0x14:
		return 1
	}
	return win("DefWindowProcW", hwnd, msg, w, l)
}
func main() {
	runtime.LockOSThread()
	win("SetProcessDPIAware")
	instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	mutex, e := windows.CreateMutex(nil, false, wide("Local\\EdgeHop.Controller.v1"))
	if e == windows.ERROR_ALREADY_EXISTS {
		h := win("FindWindowW", uintptr(unsafe.Pointer(className)), 0)
		if h != 0 {
			win("PostMessageW", h, 0x8002, 0, 0)
		}
		return
	}
	if e != nil {
		check(e)
		return
	}
	defer windows.CloseHandle(mutex)
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		info("Local application data is unavailable.")
		return
	}
	manager, e = link.New(base)
	if e != nil {
		check(e)
		return
	}
	if !createControls() {
		info("Could not create the EdgeHop controls.")
		return
	}
	toggleLogin(false)
	update()
	taskbarCreated = win("RegisterWindowMessageW", uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	tray(0)
	wts.NewProc("WTSRegisterSessionNotification").Call(mainWindow, 0)
	win("SetTimer", mainWindow, 1, 10, 0)
	if len(os.Args) < 2 || os.Args[1] != "--login" || !manager.State().Paired {
		show()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go manager.Run(ctx, link.Endpoint{Receiver: &pcReceiver{}})
	var msg message
	for int32(win("GetMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0)) > 0 {
		if msg.Msg == 0x100 && msg.W == 13 && msg.Hwnd == address && state.Pending == nil && msg.L&(1<<30) == 0 {
			command(2)
			continue
		}
		if win("IsDialogMessageW", mainWindow, uintptr(unsafe.Pointer(&msg))) != 0 {
			continue
		}
		win("TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		win("DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
}

func createControls() bool {
	scale = int(win("GetDpiForSystem"))
	icon = win("LoadIconW", instance, 2)
	if icon == 0 {
		icon = win("LoadIconW", 0, 32512)
	}
	for i, f := range [][2]int{{15, 400}, {13, 600}, {24, 600}, {16, 600}, {30, 600}, {15, 700}} {
		family := "Segoe UI"
		if i == 5 {
			family = "Courier New"
		}
		fonts[i] = draw("CreateFontW", -px(f[0]), 0, 0, 0, uintptr(f[1]), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide(family))))
	}
	wc := windowClass{Callback: windows.NewCallback(wndProc), Instance: instance, Icon: icon, Cursor: win("LoadCursorW", 0, 32512), Name: uintptr(unsafe.Pointer(className))}
	win("RegisterClassW", uintptr(unsafe.Pointer(&wc)))
	wc.Name = uintptr(unsafe.Pointer(badgeName))
	wc.Callback = windows.NewCallback(badgeProc)
	wc.Cursor = 0
	win("RegisterClassW", uintptr(unsafe.Pointer(&wc)))
	const style = 0x02ca0000 // clip children, fixed caption, system menu, minimize
	box := rect{Right: int32(px(488)), Bottom: int32(px(446))}
	win("AdjustWindowRectEx", uintptr(unsafe.Pointer(&box)), style, 0, 0)
	width, height := uintptr(box.Right-box.Left), uintptr(box.Bottom-box.Top)
	mainWindow = win("CreateWindowExW", 0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(wide("EdgeHop 0.2.0  •  MunarLabs"))), style, (win("GetSystemMetrics", 0)-width)/2, (win("GetSystemMetrics", 1)-height)/2, width, height, 0, 0, instance, 0)
	badge = win("CreateWindowExW", 0x08000088, uintptr(unsafe.Pointer(badgeName)), uintptr(unsafe.Pointer(wide("Controlling Mac"))), 0x80000000, 0, 0, 0, 0, 0, 0, instance, 0)
	if mainWindow == 0 || badge == 0 {

		return false
	}
	controlButton = child("BUTTON", "Control Mac", 7, 0, 25, 247, 305, 40)
	win("ShowWindow", controlButton, 0)
	address = child("EDIT", manager.State().Address, 1, 0x80, 26, 249, 304, 36)
	win("SendMessageW", address, 0xc5, 64, 0)
	connect = child("BUTTON", "Connect", 2, 1, 338, 248, 124, 38)
	forget = child("BUTTON", "Forget Mac", 3, 0, 25, 341, 127, 34)
	login = child("BUTTON", "Start at sign-in", 4, 3, 174, 341, 162, 34)
	quit = child("BUTTON", "Quit", 5, 0, 364, 341, 98, 34)
	site := child("BUTTON", "munarlabs.com", 6, 0, 326, 402, 136, 32)
	return controlButton != 0 && site != 0 && address != 0 && connect != 0 && login != 0 && quit != 0 && forget != 0
}
