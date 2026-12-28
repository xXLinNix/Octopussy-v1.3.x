//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")
)

func utf16(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		p, _ = windows.UTF16PtrFromString("")
	}
	return p
}

// attachConsole connects the windowed build to the terminal it was started
// from, so the command-line flags can print. It reports whether output is
// visible to the user.
func attachConsole() bool {
	if h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE); err == nil && h != 0 {
		return true
	}
	if r, _, _ := kernel32.NewProc("AttachConsole").Call(uintptr(^uint32(0))); r == 0 {
		return false
	}
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	os.Stdout, os.Stderr = out, out
	return true
}

func messageBox(title, text string) {
	windows.MessageBox(0, utf16(text), utf16(title), windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}

func shellOpen(verb, file, args string) error {
	var a *uint16
	if args != "" {
		a = utf16(args)
	}
	return windows.ShellExecute(0, utf16(verb), utf16(file), a, nil, windows.SW_SHOWNORMAL)
}

type openFileName struct {
	size          uint32
	owner         windows.HWND
	instance      windows.Handle
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved      uintptr
	reserved2     uint32
	flagsEx       uint32
}

// browseForExe shows the Windows file dialog. It returns "" when cancelled.
func browseForExe(current string) (string, error) {
	const (
		explorer      = 0x00080000
		pathMustExist = 0x00000800
		fileMustExist = 0x00001000
		noChangeDir   = 0x00000008
	)
	buf := make([]uint16, 4096)
	filter := windows.StringToUTF16("007FirstLight.exe|007FirstLight.exe|Programs (*.exe)|*.exe|")
	for i, c := range filter {
		if c == '|' {
			filter[i] = 0
		}
	}
	ofn := openFileName{
		owner:   windows.GetForegroundWindow(),
		filter:  &filter[0],
		file:    &buf[0],
		maxFile: uint32(len(buf)),
		title:   utf16("Select 007FirstLight.exe"),
		flags:   explorer | pathMustExist | fileMustExist | noChangeDir,
	}
	if dir := filepath.Dir(current); current != "" {
		if _, err := os.Stat(dir); err == nil {
			ofn.initialDir = utf16(dir)
		}
	}
	ofn.size = uint32(unsafe.Sizeof(ofn))
	if r, _, _ := comdlg32.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&ofn))); r != 0 {
		return windows.UTF16ToString(buf), nil
	}
	if code, _, _ := comdlg32.NewProc("CommDlgExtendedError").Call(); code != 0 {
		return "", errors.New("The file dialog could not be opened. Type the path instead.")
	}
	return "", nil
}

// edgePath returns msedge.exe, or "" when Edge is not installed.
func edgePath() string {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		p := regString(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`, "")
		if _, err := os.Stat(p); p != "" && err == nil {
			return p
		}
	}
	return ""
}

const (
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "Octopussy"
)

// startupShortcut is what installers before the launcher UI created.
func startupShortcut() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Startup\Octopussy Server.lnk`)
}

func autostartEnabled() bool {
	_, err := os.Stat(startupShortcut())
	return err == nil || regString(registry.CURRENT_USER, runKey, runValue) != ""
}

func setAutostart(on bool, launcher string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		err = k.SetStringValue(runValue, `"`+launcher+`" -start-server`)
	} else {
		err = k.DeleteValue(runValue)
	}
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	if err := os.Remove(startupShortcut()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type notifyIconData struct {
	size            uint32
	hwnd            windows.HWND
	id              uint32
	flags           uint32
	callbackMessage uint32
	icon            windows.Handle
	tip             [128]uint16
	state           uint32
	stateMask       uint32
	info            [256]uint16
	version         uint32
	infoTitle       [64]uint16
	infoFlags       uint32
	guid            windows.GUID
	balloonIcon     windows.Handle
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   windows.Handle
	icon       windows.Handle
	cursor     windows.Handle
	background windows.Handle
	menuName   *uint16
	className  *uint16
	iconSm     windows.Handle
}

type winMsg struct {
	hwnd    windows.HWND
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
}

type trayItem struct {
	label string // "" is a separator
	run   func()
}

const (
	wmApp       = 0x8000
	wmTray      = wmApp + 1
	wmTrayShow  = wmApp + 2
	wmLUp       = 0x0202
	wmRUp       = 0x0205
	nimAdd      = 0
	nimDelete   = 2
	trayClass   = "OctopussyTray"
	trayTooltip = "Octopussy"
)

// tray is the notification area icon. Its window lives on its own thread;
// show and hide may be called from anywhere.
type tray struct {
	hwnd    windows.HWND
	icon    windows.Handle
	visible bool
	open    func()
	menu    func() []trayItem
}

// newTray creates the (initially hidden) icon and blocks in its message loop;
// ready is called once show can be used. The caller must lock the OS thread.
func newTray(iconPNG []byte, open func(), menu func() []trayItem, ready func(*tray)) error {
	t := &tray{open: open, menu: menu}
	h, _, _ := user32.NewProc("CreateIconFromResourceEx").Call(
		uintptr(unsafe.Pointer(&iconPNG[0])), uintptr(len(iconPNG)), 1, 0x00030000, 32, 32, 0)
	t.icon = windows.Handle(h)

	taskbarCreated, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))
	defProc := user32.NewProc("DefWindowProcW")
	proc := syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
		switch {
		case msg == wmTray && lParam&0xffff == wmLUp:
			go t.open()
		case msg == wmTray && lParam&0xffff == wmRUp:
			t.popup()
		case msg == wmTrayShow:
			t.set(wParam != 0)
		case msg == taskbarCreated && t.visible: // Explorer restarted
			t.visible = false
			t.set(true)
		default:
			r, _, _ := defProc.Call(hwnd, msg, wParam, lParam)
			return r
		}
		return 0
	})
	wc := wndClassEx{wndProc: proc, className: utf16(trayClass)}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return err
	}
	w, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(utf16(trayClass))),
		uintptr(unsafe.Pointer(utf16(trayTooltip))), 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if w == 0 {
		return err
	}
	t.hwnd = windows.HWND(w)
	ready(t)

	getMessage, dispatch := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	var m winMsg
	for {
		if r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return nil
		}
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// setVisible waits for the change, so the icon is gone before the process ends.
func (t *tray) setVisible(on bool) {
	var w uintptr
	if on {
		w = 1
	}
	user32.NewProc("SendMessageW").Call(uintptr(t.hwnd), wmTrayShow, w, 0)
}

func (t *tray) set(on bool) {
	if on == t.visible {
		return
	}
	d := notifyIconData{hwnd: t.hwnd, id: 1, flags: 1 | 2 | 4, callbackMessage: wmTray, icon: t.icon}
	d.size = uint32(unsafe.Sizeof(d))
	copy(d.tip[:], windows.StringToUTF16(trayTooltip))
	op := uintptr(nimDelete)
	if on {
		op = nimAdd
	}
	if r, _, _ := shell32.NewProc("Shell_NotifyIconW").Call(op, uintptr(unsafe.Pointer(&d))); r != 0 {
		t.visible = on
	}
}

func (t *tray) popup() {
	menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
	defer user32.NewProc("DestroyMenu").Call(menu)
	items := t.menu()
	appendMenu := user32.NewProc("AppendMenuW")
	for i, it := range items {
		if it.label == "" {
			appendMenu.Call(menu, 0x800, 0, 0)
			continue
		}
		appendMenu.Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(utf16(it.label))))
	}
	var pt struct{ x, y int32 }
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	// Without this the menu stays open when the user clicks elsewhere.
	user32.NewProc("SetForegroundWindow").Call(uintptr(t.hwnd))
	const returnCmd, rightButton = 0x100, 0x2
	id, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, returnCmd|rightButton,
		uintptr(pt.x), uintptr(pt.y), 0, uintptr(t.hwnd), 0)
	if id > 0 && int(id) <= len(items) {
		go items[id-1].run()
	}
}
