//go:build windows

package tray

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// --- Win32 constants this package needs. golang.org/x/sys/windows wraps
// none of the window/shell APIs below (only the DLL loader and a few
// primitive types), so both the constants and the DLL bindings are
// defined here by hand, verified against the documented values at
// https://learn.microsoft.com/windows/win32/api/. ---

const (
	wsOverlapped = 0x00000000

	wmDestroy      = 0x0002
	wmClose        = 0x0010
	wmCommand      = 0x0111
	wmApp          = 0x8000
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205
	wmContextMenu  = 0x007B
	wmNull         = 0x0000
	wmTrayCallback = wmApp + 1 // this package's own NIF_MESSAGE id

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	niifInfo    = 0x00000001
	niifWarning = 0x00000002
	niifError   = 0x00000003

	mfString    = 0x00000000
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100

	imageIcon       = 1
	lrDefaultColor  = 0x00000000
	lrDefaultSize   = 0x00000040
	lrShared        = 0x00008000
	idiApplication  = 32512
	iconResourceID1 = 1  // last-resort id; see loadAppIcon
	rtGroupIcon     = 14 // RT_GROUP_ICON

	menuIDShow     = 1001
	menuIDSnapshot = 1002
	menuIDRestore  = 1003
	menuIDQuit     = 1004
)

// hwndMessage is HWND_MESSAGE, the pseudo parent handle that makes
// CreateWindowExW create a message only window: one with no UI, that
// never appears on screen or in the taskbar, used purely to receive the
// window messages Shell_NotifyIconW and the tray context menu need
// somewhere to land. HWND_MESSAGE is defined by the Win32 headers as
// ((HWND)-3); ^uintptr(2) is -3 in two's complement, matching that
// exactly regardless of pointer width.
var hwndMessage = windows.HWND(^uintptr(2))

// --- DLL bindings ---

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procUnregisterClassW    = user32.NewProc("UnregisterClassW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procLoadImageW          = user32.NewProc("LoadImageW")
	procEnumResourceNamesW  = kernel32.NewProc("EnumResourceNamesW")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procAppendMenuW         = user32.NewProc("AppendMenuW")
	procTrackPopupMenuEx    = user32.NewProc("TrackPopupMenuEx")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procGetCursorPos        = user32.NewProc("GetCursorPos")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

// --- structs, defined by hand to match the documented Win32 layout.
// Field order and type match the C definitions exactly; Go lays out
// struct fields with the same natural alignment C does for these
// primitive types on every platform Windows itself runs on, so no
// explicit padding fields are needed (the same approach
// golang.org/x/sys/windows uses for its own struct mirrors). cbSize is
// always set from unsafe.Sizeof at the call site rather than hardcoded,
// so it self-describes regardless. ---

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     windows.Handle
	hIcon         windows.Handle
	hCursor       windows.Handle
	hbrBackground windows.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       windows.Handle
}

type notifyIconDataW struct {
	cbSize            uint32
	hWnd              windows.HWND
	uID               uint32
	uFlags            uint32
	uCallbackMessage  uint32
	hIcon             windows.Handle
	szTip             [128]uint16
	dwState           uint32
	dwStateMask       uint32
	szInfo            [256]uint16
	uTimeoutOrVersion uint32
	szInfoTitle       [64]uint16
	dwInfoFlags       uint32
	guidItem          windows.GUID
	hBalloonIcon      windows.Handle
}

type point struct {
	x, y int32
}

// --- Icon ---

// Handlers are the callbacks a tray Icon delivers user gestures to: a
// left click (or choosing Show from the context menu) shows the main
// window, and the three remaining context menu items mirror the app's
// three hotkey actions. Any handler left nil is simply not called.
type Handlers struct {
	OnShow          func()
	OnSnapshotNow   func()
	OnRestoreLatest func()
	OnQuit          func()
}

// Icon is a live tray icon backed by a message only window running its
// own dedicated, OS thread locked message loop (Windows binds a window's
// message queue to the thread that created it, so this cannot share the
// goroutine that called New). Construct with New; always call Close so
// the icon is removed from the shell (NIM_DELETE) rather than lingering
// as a ghost entry until the user mouses over it.
type Icon struct {
	hwnd     windows.HWND
	uid      uint32
	handlers Handlers

	closeOnce sync.Once
	done      chan struct{}
}

var (
	registryMu sync.Mutex
	registry   = map[windows.HWND]*Icon{}
)

// New creates a message only window, adds a tray icon to it (NIM_ADD),
// and starts the window's message loop on a dedicated goroutine. tooltip
// is shown when the user hovers the icon; h wires up the left click and
// context menu actions.
func New(tooltip string, h Handlers) (*Icon, error) {
	icon := &Icon{handlers: h, done: make(chan struct{})}
	result := make(chan error, 1)
	go icon.run(tooltip, result)
	if err := <-result; err != nil {
		return nil, err
	}
	return icon, nil
}

// run owns the message only window for icon's entire lifetime: it must
// stay on one OS thread throughout, since CreateWindowExW binds the
// resulting window's message queue to whichever thread created it, and
// GetMessageW must be pumped from that same thread.
func (icon *Icon) run(tooltip string, result chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Closed once run has fully returned, i.e. every deferred cleanup
	// (including the NIM_DELETE below) has executed. Close blocks on
	// this so it only returns once the icon is truly gone from the
	// shell, not merely once DestroyWindow has been posted.
	defer close(icon.done)

	hInstance, _, _ := procGetModuleHandleW.Call(0)

	className, err := windows.UTF16PtrFromString(fmt.Sprintf("SephiriaSaveManagerTray-%p", icon))
	if err != nil {
		result <- fmt.Errorf("tray: encoding window class name: %w", err)
		return
	}

	wndProcPtr := windows.NewCallback(wndProc)

	wc := wndClassExW{
		lpfnWndProc:   wndProcPtr,
		hInstance:     windows.Handle(hInstance),
		lpszClassName: className,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))

	atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		result <- fmt.Errorf("tray: RegisterClassExW: %w", callErr)
		return
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), hInstance)

	hwnd, _, callErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		wsOverlapped,
		0, 0, 0, 0,
		uintptr(hwndMessage),
		0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		result <- fmt.Errorf("tray: CreateWindowExW: %w", callErr)
		return
	}
	icon.hwnd = windows.HWND(hwnd)

	registryMu.Lock()
	registry[icon.hwnd] = icon
	registryMu.Unlock()
	defer func() {
		registryMu.Lock()
		delete(registry, icon.hwnd)
		registryMu.Unlock()
	}()

	icon.uid = 1
	nid := icon.baseNotifyIconData()
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.hIcon = loadAppIcon(windows.Handle(hInstance))
	setTip(&nid.szTip, tooltip)

	if ok, _, callErr := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid))); ok == 0 {
		result <- fmt.Errorf("tray: Shell_NotifyIconW(NIM_ADD): %w", callErr)
		return
	}
	// Always remove the icon on the way out, however the message loop
	// ends, so a ghost entry never lingers in the shell.
	defer func() {
		delNid := icon.baseNotifyIconData()
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&delNid)))
	}()

	result <- nil
	icon.messageLoop()
}

// messageLoop pumps GetMessageW/DispatchMessageW until WM_QUIT (posted by
// wndProc's WM_DESTROY handler once Close calls DestroyWindow).
func (icon *Icon) messageLoop() {
	var msg struct {
		hwnd    windows.HWND
		message uint32
		wParam  uintptr
		lParam  uintptr
		time    uint32
		pt      point
	}
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		// GetMessageW returns 0 on WM_QUIT, -1 (as a very large uintptr)
		// on error; either way, stop pumping.
		if ret == 0 || ret == ^uintptr(0) {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// baseNotifyIconData returns a NOTIFYICONDATAW with just cbSize, hWnd and
// uID populated: the fields every Shell_NotifyIconW call needs
// regardless of message, so callers only set the fields specific to
// their NIM_* action on top of this.
func (icon *Icon) baseNotifyIconData() notifyIconDataW {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = icon.hwnd
	nid.uID = icon.uid
	nid.uCallbackMessage = wmTrayCallback
	return nid
}

// SetToolTip updates the balloon free text shown when the pointer hovers
// the icon (NIF_TIP has a documented ~128 character limit; text longer
// than that is truncated by setTip).
func (icon *Icon) SetToolTip(text string) error {
	nid := icon.baseNotifyIconData()
	nid.uFlags = nifTip
	setTip(&nid.szTip, text)
	return icon.notify(nimModify, &nid)
}

// ShowInfo raises an informational balloon over the icon (NIIF_INFO).
func (icon *Icon) ShowInfo(title, body string) error {
	return icon.showBalloon(title, body, niifInfo)
}

// ShowWarning raises a warning balloon over the icon (NIIF_WARNING).
func (icon *Icon) ShowWarning(title, body string) error {
	return icon.showBalloon(title, body, niifWarning)
}

// ShowError raises an error balloon over the icon (NIIF_ERROR).
func (icon *Icon) ShowError(title, body string) error {
	return icon.showBalloon(title, body, niifError)
}

func (icon *Icon) showBalloon(title, body string, iconFlag uint32) error {
	nid := icon.baseNotifyIconData()
	nid.uFlags = nifInfo
	nid.dwInfoFlags = iconFlag
	setTitle(&nid.szInfoTitle, title)
	setInfo(&nid.szInfo, body)
	return icon.notify(nimModify, &nid)
}

func (icon *Icon) notify(action uintptr, nid *notifyIconDataW) error {
	ok, _, callErr := procShellNotifyIconW.Call(action, uintptr(unsafe.Pointer(nid)))
	if ok == 0 {
		return fmt.Errorf("tray: Shell_NotifyIconW: %w", callErr)
	}
	return nil
}

// Close removes the icon from the shell and shuts down its message
// window, blocking until both have actually happened (run's deferred
// cleanup, including NIM_DELETE, has finished and closed icon.done).
// Safe to call more than once; only the first call does anything.
// Callers must call this before the process exits, or the icon lingers
// as a ghost entry in the shell until the user mouses over it.
//
// Close posts WM_CLOSE rather than calling DestroyWindow directly: a
// window's message queue, and therefore its message handling APIs, are
// bound to the OS thread that created it (run's, locked for the icon's
// entire lifetime), and Close is normally called from a different
// goroutine. PostMessageW is documented safe to call cross thread; it
// only queues the message for wndProc (running on run's thread) to act
// on, which is what actually calls DestroyWindow.
func (icon *Icon) Close() error {
	icon.closeOnce.Do(func() {
		if icon.hwnd != 0 {
			procPostMessageW.Call(uintptr(icon.hwnd), wmClose, 0, 0)
		}
		<-icon.done
	})
	return nil
}

// wndProc is the single, package level WNDPROC every tray Icon's window
// shares (windows.NewCallback needs a plain function; the Icon it applies
// to is recovered from the registry by hwnd). It handles the tray
// callback message (left click shows the window, right click opens the
// context menu), WM_COMMAND from that menu, and WM_DESTROY, and defers
// everything else to DefWindowProcW.
func wndProc(hwnd windows.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	registryMu.Lock()
	icon := registry[hwnd]
	registryMu.Unlock()

	switch msg {
	case wmTrayCallback:
		if icon == nil {
			break
		}
		switch uint32(lParam) {
		case wmLButtonUp:
			if icon.handlers.OnShow != nil {
				icon.handlers.OnShow()
			}
		case wmRButtonUp, wmContextMenu:
			icon.showContextMenu()
		}
		return 0
	case wmCommand:
		if icon == nil {
			break
		}
		icon.handleCommand(uint32(wParam & 0xFFFF))
		return 0
	case wmClose:
		procDestroyWindow.Call(uintptr(hwnd))
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

func (icon *Icon) handleCommand(id uint32) {
	switch id {
	case menuIDShow:
		if icon.handlers.OnShow != nil {
			icon.handlers.OnShow()
		}
	case menuIDSnapshot:
		if icon.handlers.OnSnapshotNow != nil {
			icon.handlers.OnSnapshotNow()
		}
	case menuIDRestore:
		if icon.handlers.OnRestoreLatest != nil {
			icon.handlers.OnRestoreLatest()
		}
	case menuIDQuit:
		if icon.handlers.OnQuit != nil {
			icon.handlers.OnQuit()
		}
	}
}

// showContextMenu builds and displays the Show / Snapshot now / Restore
// latest / Quit popup menu at the current cursor position, per
// the editor spec. The SetForegroundWindow before, and the WM_NULL
// PostMessage after, TrackPopupMenuEx are both documented Microsoft
// workarounds (see TrackPopupMenu's Remarks on learn.microsoft.com) for
// the menu otherwise failing to dismiss when the user clicks elsewhere.
func (icon *Icon) showContextMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	appendMenuString(hMenu, menuIDShow, "Show")
	appendMenuString(hMenu, menuIDSnapshot, "Snapshot now")
	appendMenuString(hMenu, menuIDRestore, "Restore latest")
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuString(hMenu, menuIDQuit, "Quit")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	procSetForegroundWindow.Call(uintptr(icon.hwnd))
	procTrackPopupMenuEx.Call(
		hMenu,
		tpmRightButton,
		uintptr(pt.x),
		uintptr(pt.y),
		uintptr(icon.hwnd),
		0,
	)
	procPostMessageW.Call(uintptr(icon.hwnd), wmNull, 0, 0)
}

func appendMenuString(hMenu uintptr, id uint32, text string) {
	ptr, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	procAppendMenuW.Call(hMenu, mfString, uintptr(id), uintptr(unsafe.Pointer(ptr)))
}

// firstIconGroupID returns the lowest integer RT_GROUP_ICON id embedded in
// the module, or 0 if there is none. Toolchains number it differently:
// goversioninfo uses 1 for the Gio build, Wails uses 3. Enumerating avoids
// hardcoding either. String-named resources (ids at or above 0x10000 are
// pointers, not numbers) are skipped since LoadImageW is called by id.
func firstIconGroupID(hInstance windows.Handle) uintptr {
	var best uintptr
	cb := windows.NewCallback(func(mod, typ, name, param uintptr) uintptr {
		if name < 0x10000 && (best == 0 || name < best) {
			best = name
		}
		return 1 // keep enumerating
	})
	procEnumResourceNamesW.Call(uintptr(hInstance), rtGroupIcon, cb, 0)
	return best
}

// loadAppIcon loads this exe's own embedded application icon via
// LoadImageW against its own module handle, falling back to the stock
// IDI_APPLICATION icon if there is no usable icon resource (e.g. a dev
// build run without one linked in). The resource id is discovered rather
// than assumed: the Gio build embeds via goversioninfo at id 1 and the
// Wails build embeds at id 3, and hardcoding 1 left the Wails tray
// showing the generic Windows icon.
func loadAppIcon(hInstance windows.Handle) windows.Handle {
	id := firstIconGroupID(hInstance)
	if id == 0 {
		id = iconResourceID1
	}
	h, _, _ := procLoadImageW.Call(
		uintptr(hInstance),
		id,
		imageIcon,
		0, 0,
		lrDefaultSize,
	)
	if h != 0 {
		return windows.Handle(h)
	}
	h, _, _ = procLoadImageW.Call(
		0,
		uintptr(idiApplication),
		imageIcon,
		0, 0,
		lrDefaultSize|lrShared,
	)
	return windows.Handle(h)
}

// setTip, setTitle and setInfo copy s into a fixed WCHAR buffer,
// truncating (never overflowing) to leave room for the terminating NUL,
// matching NIF_TIP/NIF_INFO's documented per field limits.
func setTip(dst *[128]uint16, s string)  { copyUTF16(dst[:], s) }
func setTitle(dst *[64]uint16, s string) { copyUTF16(dst[:], s) }
func setInfo(dst *[256]uint16, s string) { copyUTF16(dst[:], s) }

func copyUTF16(dst []uint16, s string) {
	for i := range dst {
		dst[i] = 0
	}
	u, err := windows.UTF16FromString(s)
	if err != nil {
		// s contains a NUL byte, which can't happen for any copy in
		// this app (title/body strings are all static or built from
		// printable data), but degrade to an empty string rather than
		// panic if it ever does.
		return
	}
	n := len(u)
	if n > len(dst) {
		n = len(dst)
	}
	copy(dst[:n], u[:n])
	if n == len(dst) {
		dst[len(dst)-1] = 0
	}
}
