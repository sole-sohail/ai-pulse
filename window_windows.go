package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows/registry"
)

var (
	user32, shell32, kernel32 = syscall.NewLazyDLL("user32.dll"), syscall.NewLazyDLL("shell32.dll"), syscall.NewLazyDLL("kernel32.dll")
	sendMessage, postMessage  = user32.NewProc("SendMessageW"), user32.NewProc("PostMessageW")
	toFront, showIt           = user32.NewProc("SetForegroundWindow"), user32.NewProc("ShowWindow")
	addToMenu, notify         = user32.NewProc("AppendMenuW"), shell32.NewProc("Shell_NotifyIconW")
)

func wide(text string) *uint16 {
	found, _ := syscall.UTF16PtrFromString(text)
	return found
}

func tell(text string) {
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide("AI Pulse"))), 0x30)
}

// screen is the window while it is open. Closing it leaves the tray icon and its alerts; Quit there ends the program.
var screen struct {
	sync.Mutex
	view webview.WebView
}

var wanted = make(chan string, 1) // the page to open the window at

const trayClass = "AIPulseTray"

// showWindow shows the page in the web engine that comes with Windows, and keeps an icon in the tray.
func showWindow() {
	if first, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(wide(trayClass))), 0); first != 0 { // already running
		var owner uint32
		user32.NewProc("GetWindowThreadProcessId").Call(first, uintptr(unsafe.Pointer(&owner)))
		user32.NewProc("AllowSetForegroundWindow").Call(uintptr(owner))
		postMessage.Call(first, showYourself, 0, 0)
		os.Exit(0)
	}
	address := "http://127.0.0.1:" + *port + "/"
	for range 50 {
		if answer, err := http.Get(address); err == nil {
			answer.Body.Close()
			if answer.Header.Get("Server") != "dashboard" {
				tell(T("Another program is using this page's address (port {0}). Close it, then try again.", *port))
				os.Exit(1)
			}
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	user32.NewProc("SetProcessDpiAwarenessContext").Call(^uintptr(3)) // sharp on every screen, rather than enlarged by Windows
	go tray()
	scale := uint(96)
	if dots, _, _ := user32.NewProc("GetDpiForSystem").Call(); dots > 0 {
		scale = uint(dots)
	}
	cache, _ := os.UserCacheDir()
	page := "#"
	if *quiet {
		page = <-wanted
	}
	for ; ; page = <-wanted {
		view := webview.NewWithOptions(webview.WebViewOptions{
			AutoFocus:     true,
			DataPath:      filepath.Join(cache, "AI Pulse", "window"),
			WindowOptions: webview.WindowOptions{Title: "AI Pulse", Width: 1240 * scale / 96, Height: 860 * scale / 96, Center: true},
		})
		if view == nil {
			tell(T("AI Pulse needs Microsoft Edge WebView2, which is part of Windows 11. Install it from Microsoft, then open AI Pulse again."))
			os.Exit(1)
		}
		for size := range uintptr(2) {
			sendMessage.Call(uintptr(view.Window()), 0x80, size, iconOf(0)) // WM_SETICON
		}
		bar := func(dark uint32) { // the title bar follows the page
			syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(view.Window()), 20, uintptr(unsafe.Pointer(&dark)), 4)
		}
		bar(1 - setting(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme", 1))
		view.Bind("darkWindow", func(dark bool) {
			if dark {
				bar(1)
			} else {
				bar(0)
			}
		})
		view.Bind("allowAlerts", func() {
			shell32.NewProc("ShellExecuteW").Call(0, 0, uintptr(unsafe.Pointer(wide("ms-settings:notifications"))), 0, 0, 1)
		})
		view.Navigate(address + page)
		screen.Lock()
		screen.view = view
		windowOpen.Store(true)
		screen.Unlock()
		view.Run() // until the window is closed
		screen.Lock()
		screen.view = nil
		windowOpen.Store(false)
		screen.Unlock()
	}
}

// setting reads a number from this person's part of the registry, or gives the other one.
func setting(path, name string, otherwise uint32) uint32 {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return otherwise
	}
	defer key.Close()
	if value, _, err := key.GetIntegerValue(name); err == nil {
		return uint32(value)
	}
	return otherwise
}

// muted says whether the person switched off notifications, all of them or this program's.
func muted() bool {
	const all, icons = `Software\Microsoft\Windows\CurrentVersion\`, `Control Panel\NotifyIconSettings`
	if setting(all+"PushNotifications", "ToastEnabled", 1) == 0 {
		return true
	}
	list, err := registry.OpenKey(registry.CURRENT_USER, icons, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	defer list.Close()
	me, _ := os.Executable()
	numbers, _ := list.ReadSubKeyNames(-1) // Windows gives every tray icon a number, and its notifications the same one
	for _, number := range numbers {
		if setting(all+`Notifications\Settings\NotifyIconGeneratedAumid_`+number, "Enabled", 1) != 0 {
			continue
		}
		if key, err := registry.OpenKey(registry.CURRENT_USER, icons+`\`+number, registry.QUERY_VALUE); err == nil {
			program, _, _ := key.GetStringValue("ExecutablePath")
			key.Close()
			if strings.EqualFold(program, me) {
				return true
			}
		}
	}
	return false
}

// tellPage lets an open window say when notifications are off.
func tellPage() {
	screen.Lock()
	defer screen.Unlock()
	if view := screen.view; view != nil {
		off := strconv.FormatBool(muted())
		view.Dispatch(func() { view.Eval("window.alertsOff?.(" + off + ")") })
	}
}

// bring opens the window at a page, or brings the open one there.
func bring(page string) {
	screen.Lock()
	defer screen.Unlock()
	view := screen.view
	if view == nil {
		select {
		case wanted <- page:
		default: // it is already opening
		}
		return
	}
	if page != "" {
		place, _ := json.Marshal(page)
		view.Dispatch(func() { view.Eval("location.hash = " + string(place)) })
	}
	showIt.Call(uintptr(view.Window()), 9) // SW_RESTORE
	toFront.Call(uintptr(view.Window()))
}

// ---- The tray ----

const (
	clicked      = 0x8001 // our own messages: something happened to the icon, and a second start asks for the window
	showYourself = 0x8002
)

type trayIcon struct { // NOTIFYICONDATAW
	size              uint32
	window            uintptr
	id, has, callback uint32
	icon              uintptr
	tip               [128]uint16
	state, stateMask  uint32
	text              [256]uint16
	version           uint32
	title             [64]uint16
	kind              uint32
	item              [16]byte
	large             uintptr
}

var _ = [1]struct{}{}[unsafe.Sizeof(trayIcon{})-976] // what 64-bit Windows expects

var leaveTray = func() {} // takes the icon away

var icons = map[int]uintptr{}

func iconOf(count int) uintptr {
	screen.Lock() // the window and the tray both ask
	defer screen.Unlock()
	if icons[count] == 0 {
		file := drawIcon(count)
		icons[count], _, _ = user32.NewProc("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&file[0])), uintptr(len(file)), 1, 0x30000, 32, 32, 0)
	}
	return icons[count]
}

func fit(into []uint16, text string) {
	clear(into)
	copy(into[:len(into)-1], syscall.StringToUTF16(text))
}

func tray() {
	runtime.LockOSThread() // a window's messages arrive on the thread that made it
	var (
		icon    trayIcon
		alerts  []Alert
		told    = now()
		last    string // the page of the newest notification
		remade  uintptr
		install = func() { notify.Call(0, uintptr(unsafe.Pointer(&icon))) }
	)
	refresh := func() {
		alerts = watch.now()
		count := len(alerts)
		icon.has, icon.icon = 7, iconOf(min(count, 99)) // icon, tooltip and callback
		fit(icon.tip[:], "AI Pulse")
		if count > 0 {
			fit(icon.tip[:], "AI Pulse · "+T("Alerts: {0}", count))
		}
		notify.Call(1, uintptr(unsafe.Pointer(&icon)))
		newest := told
		for _, a := range alerts {
			if a.NewAt > told {
				icon.has = 7 | 0x10 // and a notification
				icon.kind = 1
				fit(icon.title[:], a.Title)
				fit(icon.text[:], a.Text)
				last, newest = a.Page, max(newest, a.NewAt)
				notify.Call(1, uintptr(unsafe.Pointer(&icon)))
			}
		}
		told = newest
	}
	menu := func(window uintptr) {
		list, _, _ := user32.NewProc("CreatePopupMenu").Call()
		defer user32.NewProc("DestroyMenu").Call(list)
		row := func(flags, id uintptr, text string) {
			addToMenu.Call(list, flags, id, uintptr(unsafe.Pointer(wide(strings.ReplaceAll(text, "&", "&&")))))
		}
		shown := alerts[:min(8, len(alerts))]
		for i, a := range shown {
			row(0, uintptr(10+i), a.Title)
		}
		if len(shown) == 0 {
			row(1, 9, T("Nothing needs you"))
		}
		row(0x800, 0, "")
		row(0, 1, T("Open AI Pulse"))
		row(0x800, 0, "")
		row(0, 2, T("Quit AI Pulse"))
		var at struct{ x, y int32 }
		user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&at)))
		toFront.Call(window) // or the menu would not close on a click elsewhere
		picked, _, _ := user32.NewProc("TrackPopupMenu").Call(list, 0x100|0x20, uintptr(at.x), uintptr(at.y), 0, window, 0)
		switch {
		case picked == 1:
			bring("")
		case picked == 2:
			leaveTray()
			os.Exit(0)
		case picked >= 10:
			bring(shown[picked-10].Page)
		}
	}
	remade, _, _ = user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	otherwise := user32.NewProc("DefWindowProcW")
	handle := syscall.NewCallback(func(window, message, w, l uintptr) uintptr {
		switch message {
		case 0x113: // the timer
			refresh()
			tellPage()
		case showYourself:
			bring("")
		case remade: // the taskbar was restarted and forgot every icon
			install()
		case clicked:
			switch l & 0xffff {
			case 0x202: // left button
				bring("")
			case 0x205: // right button
				menu(window)
			case 0x405: // the notification
				bring(last)
			}
		default:
			result, _, _ := otherwise.Call(window, message, w, l)
			return result
		}
		return 0
	})
	module, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	class := struct { // WNDCLASSEXW
		size, style                uint32
		handle                     uintptr
		extra, more                int32
		module, icon, cursor, back uintptr
		menu, name                 *uint16
		small                      uintptr
	}{handle: handle, module: module, name: wide(trayClass)}
	class.size = uint32(unsafe.Sizeof(class))
	user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
	window, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide(trayClass))), 0, 0, 0, 0, 0, 0, 0, 0, module, 0)
	icon = trayIcon{window: window, id: 1, has: 7, callback: clicked, icon: iconOf(0)}
	icon.size = uint32(unsafe.Sizeof(icon))
	fit(icon.tip[:], "AI Pulse")
	install()
	leaveTray = func() { notify.Call(2, uintptr(unsafe.Pointer(&icon))) }
	user32.NewProc("SetTimer").Call(window, 1, 5000, 0)
	var message struct {
		window       uintptr
		message      uint32
		w, l         uintptr
		time         uint32
		x, y, unused int32
	}
	next, send := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	for {
		if more, _, _ := next.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0); int32(more) <= 0 {
			return
		}
		send.Call(uintptr(unsafe.Pointer(&message)))
	}
}
