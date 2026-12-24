// EdgeHop for macOS. All AppKit calls stay on the process's initial thread.
package main

import (
	"context"
	"edgehop/internal/input"
	"edgehop/internal/link"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/ebitengine/purego/objc"
)

type id = objc.ID

var sel = objc.RegisterName

func cls(s string) id                 { return id(objc.GetClass(s)) }
func say(o id, s string, a ...any) id { return o.Send(sel(s), a...) }
func str(s string) id                 { return say(cls("NSString"), "stringWithUTF8String:", s) }
func alloc(kind string) id            { return say(cls(kind), "alloc") }
func init()                           { runtime.LockOSThread() }

var (
	app, window, handler, service, bar, button                                               id
	heading, detail, addresses, number, compare, allow, reject, access, pause, forget, login id
	q                                                                                        *quartz
	manager                                                                                  *link.Manager
	pending                                                                                  *link.Request
	lastAddress                                                                              time.Time
	lastReq                                                                                  *link.Request
)

func dialog(title, body, action string) bool {
	say(app, "activateIgnoringOtherApps:", true)
	a := say(cls("NSAlert"), "new")
	defer say(a, "release")
	say(a, "setMessageText:", str(title))
	say(a, "setInformativeText:", str(body))
	say(a, "addButtonWithTitle:", str(action))
	if action != "OK" {
		say(a, "addButtonWithTitle:", str("Cancel"))
	}
	return say(a, "runModal") == 1000
}
func warn(err error) {
	if err != nil {
		dialog("EdgeHop needs attention", err.Error(), "OK")
	}
}
func install(home string) bool {
	src := objc.Send[string](say(say(cls("NSBundle"), "mainBundle"), "bundlePath"), sel("UTF8String"))
	dest := filepath.Join(home, "Applications", "EdgeHop.app")
	if src == dest || src == "/Applications/EdgeHop.app" {
		return true
	}
	if !strings.HasSuffix(src, ".app") {
		warn(errors.New("Open the EdgeHop.app bundle."))
		return false
	}
	if _, err := os.Stat(dest); err == nil {
		if dialog("EdgeHop is already installed", "Open your copy in ~/Applications. To update, quit it and replace the app in that folder.", "Open EdgeHop") {
			warn(exec.Command("/usr/bin/open", dest).Run())
		}
		return false
	}
	if !dialog("Install EdgeHop by MunarLabs?", "EdgeHop will copy itself to your Applications folder, open now and register to open at login. You can switch that off in EdgeHop.", "Install & Open") {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		warn(err)
		return false
	}
	stage, err := os.MkdirTemp(filepath.Dir(dest), ".edgehop-install-")
	if err != nil {
		warn(err)
		return false
	}
	defer os.RemoveAll(stage)
	tempApp := filepath.Join(stage, "EdgeHop.app")
	if err = exec.Command("/usr/bin/ditto", src, tempApp).Run(); err == nil {
		err = os.Rename(tempApp, dest)
	}
	if err == nil {
		err = exec.Command("/usr/bin/open", "-n", dest).Run()
	}
	warn(err)
	return false
}
func setLogin(on bool) bool {
	if service == 0 {
		return false
	}
	action := "unregisterAndReturnError:"
	if on {
		action = "registerAndReturnError:"
	}
	return objc.Send[bool](service, sel(action), uintptr(0))
}
func show() {
	say(app, "activateIgnoringOtherApps:", true)
	say(window, "makeKeyAndOrderFront:", id(0))
}
func address() string {
	var list []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ip, _, err := net.ParseCIDR(a.String())
		if err == nil && ip.To4() != nil && (ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
			list = append(list, ip.String())
		}
	}
	if len(list) == 0 {
		return "Connect to Wi-Fi or Ethernet"
	}
	return strings.Join(list, "     /     ")
}
func label(x, y, w, h, size float64, bold bool, text string) id {
	f := say(cls("NSTextField"), "labelWithString:", str(text))
	say(f, "setFrame:", rect{x, y, w, h})
	font := "systemFontOfSize:"
	if bold {
		font = "boldSystemFontOfSize:"
	}
	say(f, "setFont:", say(cls("NSFont"), font, size))
	say(f, "setLineBreakMode:", uintptr(4))
	say(say(window, "contentView"), "addSubview:", f)
	return f
}
func control(x, y, w float64, text string, tag int) id {
	b := say(cls("NSButton"), "buttonWithTitle:target:action:", str(text), handler, sel("action:"))
	say(b, "setFrame:", rect{x, y, w, 36})
	say(b, "setTag:", tag)
	say(say(window, "contentView"), "addSubview:", b)
	return b
}
func makeWindow() {
	window = say(alloc("NSWindow"), "initWithContentRect:styleMask:backing:defer:", rect{0, 0, 520, 504}, uintptr(3), uintptr(2), false)
	say(window, "setTitle:", str("EdgeHop   •   MunarLabs"))
	say(window, "setReleasedWhenClosed:", false)
	say(window, "center")
	// A dark masthead carries the same mark and lettering as munarlabs.com.
	content := say(window, "contentView")
	band := say(alloc("NSBox"), "initWithFrame:", rect{0, 448, 520, 56})
	say(band, "setBoxType:", uintptr(4))
	say(band, "setBorderWidth:", 0.0)
	say(band, "setTitlePosition:", uintptr(0))
	color := func(r, g, b float64) id {
		return say(cls("NSColor"), "colorWithSRGBRed:green:blue:alpha:", r/255, g/255, b/255, 1.0)
	}
	say(band, "setFillColor:", color(23, 23, 21))
	say(content, "addSubview:", band)
	logo := say(alloc("NSImageView"), "initWithFrame:", rect{24, 457, 38, 38})
	say(logo, "setImage:", say(app, "applicationIconImage"))
	say(logo, "setImageScaling:", uintptr(3))
	say(content, "addSubview:", logo)
	wordmark := label(72, 464, 240, 22, 15, true, "M U N A R L A B S")
	say(wordmark, "setFont:", say(cls("NSFont"), "monospacedSystemFontOfSize:weight:", 14.0, 0.4))
	say(wordmark, "setTextColor:", color(237, 234, 225))
	site := control(344, 457, 154, "munarlabs.com", 9)
	say(site, "setBordered:", false)
	say(site, "setContentTintColor:", color(255, 197, 145))
	heading = label(28, 394, 464, 40, 27, true, "Connect your PC")
	detail = label(28, 366, 470, 26, 14, false, "")
	label(28, 322, 456, 20, 12, true, "MAC IPv4 ADDRESS   •   ENTER ON WINDOWS")
	addresses = label(28, 287, 468, 32, 19, true, "")
	say(addresses, "setSelectable:", true)
	number = label(28, 224, 464, 46, 30, true, "")
	compare = label(28, 196, 470, 26, 14, false, "")
	allow = control(20, 149, 156, "Numbers Match", 1)
	reject = control(177, 149, 104, "Decline", 2)
	access = control(284, 149, 214, "Allow Accessibility…", 3)
	pause = control(20, 83, 154, "Pause Sharing", 4)
	forget = control(174, 83, 134, "Forget PC", 5)
	login = control(307, 83, 191, "Open at Login", 6)
	label(28, 30, 350, 23, 13, false, "Move right past this screen to return to Windows.")
	control(406, 22, 94, "Quit", 7)
	bar = say(say(cls("NSStatusBar"), "systemStatusBar"), "statusItemWithLength:", float64(-1))
	say(bar, "retain")
	button = say(bar, "button")
	say(button, "setTarget:", handler)
	say(button, "setAction:", sel("action:"))
	say(button, "setTag:", 8)
}
func title(o id, s string) { say(o, "setTitle:", str(s)) }
func value(o id, s string) { say(o, "setStringValue:", str(s)) }
func tick(_ id, _ objc.SEL, _ id) {
	s := manager.State()
	if time.Since(lastAddress) > 4*time.Second {
		a := address()
		value(addresses, a)
		say(addresses, "setToolTip:", str(a))
		lastAddress = time.Now()
	}
	granted := q.preflight()
	pending = s.Pending
	text := "Connect your PC"
	status := "EdgeHop"
	msg := s.Message
	code := "Mac   ⇄   PC"
	hint := "Enter the address above on your PC to start pairing."
	if s.Paired {
		text = "Waiting for your PC"
		hint = "Your paired PC will reconnect automatically."
	}
	if !granted {
		msg = "Allow Accessibility so this Mac can receive clicks and keys."
	}
	if s.Live != nil {
		text = "Ready to switch"
		hint = "Move off the left edge of your PC to control this Mac."
		if s.Remote {
			text = "PC controls this Mac"
			status = "● EdgeHop"
			hint = "Press Ctrl + Alt + Esc on the PC to return immediately."
		}
	}
	if s.Paused {
		text = "Sharing paused"
		status = "EdgeHop Ⅱ"
		hint = "Resume to allow input from your paired PC."
	}
	if pending != nil {
		text = "Check both screens"
		code = pending.Code
		hint = "Only approve if this number also appears on " + pending.Peer + "."
		if pending != lastReq {
			show()
		}
	}
	lastReq = pending
	title(button, status)
	value(heading, text)
	value(detail, msg)
	value(number, code)
	value(compare, hint)
	say(allow, "setHidden:", pending == nil)
	say(reject, "setHidden:", pending == nil)
	say(access, "setHidden:", granted)
	say(forget, "setEnabled:", s.Paired)
	if s.Paused {
		title(pause, "Resume Sharing")
	} else {
		title(pause, "Pause Sharing")
	}
	switch say(service, "status") {
	case 1:
		title(login, "Open at Login  ✓")
	case 2:
		title(login, "Approve Login Item…")
	default:
		title(login, "Open at Login  Off")
	}
}
func action(_ id, _ objc.SEL, sender id) {
	switch say(sender, "tag") {
	case 1, 2:
		if pending != nil {
			pending.Decide(say(sender, "tag") == 1)
		}
	case 3:
		if !q.request() {
			warn(exec.Command("/usr/bin/open", "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility").Run())
		}
	case 4:
		warn(manager.Pause(!manager.State().Paused))
	case 5:
		if dialog("Forget the paired PC?", "Both devices will need to confirm a number to reconnect.", "Forget PC") {
			warn(manager.Forget())
		}
	case 6:
		current := say(service, "status")
		if current == 2 || !setLogin(current != 1) {
			say(cls("SMAppService"), "openSystemSettingsLoginItems")
		}
	case 7:
		stopNetwork()
		select {
		case <-finished:
		case <-time.After(time.Second):
		}
		say(app, "terminate:", id(0))
	case 8:
		show()
	case 9:
		warn(exec.Command("/usr/bin/open", "https://munarlabs.com/").Run())
	}
}
func sleepNow(_ id, _ objc.SEL, _ id) {
	q.asleep.Store(true)
	if s := manager.State().Live; s != nil {
		s.Abort()
	}
}
func awake(_ id, _ objc.SEL, _ id) { q.asleep.Store(false) }

var stopNetwork context.CancelFunc
var finished = make(chan struct{})

func main() {
	framework("Cocoa")
	framework("ServiceManagement")
	pool := say(cls("NSAutoreleasePool"), "new")
	defer say(pool, "drain")
	app = say(cls("NSApplication"), "sharedApplication")
	say(app, "setActivationPolicy:", 1)
	home, err := os.UserHomeDir()
	if err != nil {
		warn(err)
		return
	}
	if !install(home) {
		return
	}
	base := filepath.Join(home, "Library", "Application Support")
	folder := filepath.Join(base, "EdgeHop")
	if err = os.MkdirAll(folder, 0700); err != nil {
		warn(err)
		return
	}
	lock, err := os.OpenFile(filepath.Join(folder, "running"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		warn(err)
		return
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return
	}
	manager, err = link.New(base)
	if err != nil {
		warn(err)
		return
	}
	q = initQuartz()
	service = say(cls("SMAppService"), "mainAppService")
	say(service, "retain")
	c, err := objc.RegisterClass("EdgeHopActions", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("action:"), Fn: action}, {Cmd: sel("refresh:"), Fn: tick},
		{Cmd: sel("sleepNow:"), Fn: sleepNow}, {Cmd: sel("awake:"), Fn: awake},
	})
	if err != nil {
		warn(err)
		return
	}
	handler = say(id(c), "new")
	center := say(say(cls("NSWorkspace"), "sharedWorkspace"), "notificationCenter")
	for name, fn := range map[string]string{
		"NSWorkspaceWillSleepNotification": "sleepNow:", "NSWorkspaceDidWakeNotification": "awake:",
		"NSWorkspaceSessionDidResignActiveNotification": "sleepNow:", "NSWorkspaceSessionDidBecomeActiveNotification": "awake:",
	} {
		say(center, "addObserver:selector:name:object:", handler, sel(fn), str(name), id(0))
	}
	makeWindow()
	marker := filepath.Join(folder, "login-configured")
	if _, err = os.Stat(marker); os.IsNotExist(err) {
		if say(service, "status") == 0 && !setLogin(true) {
			dialog("Set up Open at Login", "macOS could not register EdgeHop automatically. Add EdgeHop in System Settings → General → Login Items & Extensions.", "OK")
		}
		warn(os.WriteFile(marker, []byte("1"), 0600))
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopNetwork = cancel
	go func() { defer close(finished); manager.Run(ctx, &input.Receiver{Events: q}) }()
	tick(0, 0, 0)
	if !manager.State().Paired || !q.preflight() {
		show()
	}
	say(cls("NSTimer"), "scheduledTimerWithTimeInterval:target:selector:userInfo:repeats:", 0.35, handler, sel("refresh:"), id(0), true)
	say(app, "run")
}
