//go:build windows

package tray

import (
	"testing"

	"golang.org/x/sys/windows"
)

// TestHwndMessageValue checks hwndMessage really is HWND_MESSAGE
// (documented as ((HWND)-3)) regardless of pointer width, since a typo in
// the ^uintptr(2) trick would silently create a window with a real
// visible parent instead of a message only one.
func TestHwndMessageValue(t *testing.T) {
	want := windows.HWND(^uintptr(0) - 2) // -3 in two's complement
	if hwndMessage != want {
		t.Errorf("hwndMessage = %#x, want %#x (HWND_MESSAGE)", uintptr(hwndMessage), uintptr(want))
	}
}

func TestCopyUTF16TruncatesAndTerminates(t *testing.T) {
	var dst [8]uint16
	copyUTF16(dst[:], "abcdefghijklmnop")

	if dst[len(dst)-1] != 0 {
		t.Errorf("copyUTF16 into a full buffer must leave a NUL terminator, got %v", dst)
	}
	for i, c := range dst[:len(dst)-1] {
		if c != uint16("abcdefghijklmnop"[i]) {
			t.Errorf("dst[%d] = %d, want %d", i, c, uint16("abcdefghijklmnop"[i]))
		}
	}
}

func TestCopyUTF16ShortStringIsNulPadded(t *testing.T) {
	var dst [8]uint16
	// Pre-fill with garbage to prove copyUTF16 clears the buffer first
	// (otherwise a later, shorter SetToolTip call would leave stale
	// trailing characters from a previous, longer tooltip).
	for i := range dst {
		dst[i] = 0xFFFF
	}
	copyUTF16(dst[:], "hi")

	want := []uint16{'h', 'i', 0, 0, 0, 0, 0, 0}
	for i, w := range want {
		if dst[i] != w {
			t.Errorf("dst[%d] = %d, want %d (dst=%v)", i, dst[i], w, dst)
		}
	}
}

func TestCopyUTF16EmptyString(t *testing.T) {
	var dst [4]uint16
	for i := range dst {
		dst[i] = 0xFFFF
	}
	copyUTF16(dst[:], "")
	for i, c := range dst {
		if c != 0 {
			t.Errorf("dst[%d] = %d after copying an empty string, want 0", i, c)
		}
	}
}

func TestHandleCommandDispatchesToCorrectHandler(t *testing.T) {
	var showCalled, snapshotCalled, restoreCalled, quitCalled bool
	icon := &Icon{handlers: Handlers{
		OnShow:          func() { showCalled = true },
		OnSnapshotNow:   func() { snapshotCalled = true },
		OnRestoreLatest: func() { restoreCalled = true },
		OnQuit:          func() { quitCalled = true },
	}}

	icon.handleCommand(menuIDSnapshot)

	if snapshotCalled != true {
		t.Errorf("menuIDSnapshot should call OnSnapshotNow")
	}
	if showCalled || restoreCalled || quitCalled {
		t.Errorf("menuIDSnapshot should only call OnSnapshotNow, got show=%v restore=%v quit=%v", showCalled, restoreCalled, quitCalled)
	}
}

func TestHandleCommandNilHandlersDoesNotPanic(t *testing.T) {
	icon := &Icon{}
	// None of the four menu ids should panic against a zero value
	// Handlers, matching internal/notify's own "nil tolerance" stance.
	for _, id := range []uint32{menuIDShow, menuIDSnapshot, menuIDRestore, menuIDQuit, 9999} {
		icon.handleCommand(id)
	}
}

func TestBaseNotifyIconDataCarriesIdentity(t *testing.T) {
	icon := &Icon{hwnd: windows.HWND(0x1234), uid: 7}
	nid := icon.baseNotifyIconData()

	if nid.hWnd != icon.hwnd {
		t.Errorf("baseNotifyIconData().hWnd = %v, want %v", nid.hWnd, icon.hwnd)
	}
	if nid.uID != icon.uid {
		t.Errorf("baseNotifyIconData().uID = %v, want %v", nid.uID, icon.uid)
	}
	if nid.uCallbackMessage != wmTrayCallback {
		t.Errorf("baseNotifyIconData().uCallbackMessage = %v, want %v (WM_APP+1)", nid.uCallbackMessage, wmTrayCallback)
	}
	if int(nid.cbSize) <= 0 {
		t.Errorf("baseNotifyIconData().cbSize = %d, want a positive struct size", nid.cbSize)
	}
}

// TestLoadAppIconFallsBackToStockIcon calls the real LoadImageW (a
// harmless, read only icon load: it touches no window and nothing
// visible in the shell) against a zero module handle, which cannot have
// this app's own icon resource registered under it, to confirm the
// documented IDI_APPLICATION fallback in loadAppIcon actually returns a
// usable icon handle rather than silently failing.
func TestLoadAppIconFallsBackToStockIcon(t *testing.T) {
	h := loadAppIcon(windows.Handle(0))
	if h == 0 {
		t.Errorf("loadAppIcon(0) returned a zero handle; want at least the IDI_APPLICATION fallback to succeed")
	}
}
