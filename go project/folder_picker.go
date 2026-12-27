package main

import (
	"strings"
	"syscall"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

// Global folder picker flags and messages for SHBrowseForFolderW.
const (
	bifReturnOnlyFSDirs  = 0x0001
	bifDontGoBelowDomain = 0x0002
	bifEditBox           = 0x0010
	bifNewDialogStyle    = 0x0040
	bifNoNewFolderButton = 0x0200
	bffmInitialized      = 1
	bffmSetSelectionW    = win.WM_USER + 103
)

var browseFolderCallback = syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
	if msg == bffmInitialized && lParam != 0 {
		// lParam carries our lpData: a UTF-16 pointer to preselect the current path.
		win.SendMessage(win.HWND(hwnd), bffmSetSelectionW, 0, lParam)
	}
	return 0
})

// browseGlobalFolder opens the Windows folder tree from "This PC" so the user
// can pick any drive or nested folder, unlike Walk's ShowBrowseFolder which
// pins PidlRoot to InitialDirPath and locks the tree under that directory.
// current is only preselected, never used as a root restriction.
func browseGlobalFolder(owner walk.Form, title, current string) string {
	if hr := win.OleInitialize(); hr != win.S_OK && hr != win.S_FALSE {
		return ""
	}
	defer win.OleUninitialize()

	var hwndOwner win.HWND
	if owner != nil {
		hwndOwner = win.HWND(owner.Handle())
	}
	cur := strings.TrimSpace(current)
	var initial *uint16
	if cur != "" {
		if p, err := syscall.UTF16PtrFromString(cur); err == nil {
			initial = p
		}
	}
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return ""
	}
	bi := win.BROWSEINFO{
		HwndOwner: hwndOwner,
		PidlRoot:  0, // nil = Desktop / This PC, unrestricted
		LpszTitle: titlePtr,
		UlFlags:   bifReturnOnlyFSDirs | bifDontGoBelowDomain | bifEditBox | bifNewDialogStyle | bifNoNewFolderButton,
		Lpfn:      browseFolderCallback,
		LParam:    uintptr(unsafe.Pointer(initial)),
	}
	pidl := win.SHBrowseForFolder(&bi)
	if pidl == 0 {
		return ""
	}
	defer win.CoTaskMemFree(pidl)

	buf := make([]uint16, win.MAX_PATH+1)
	if !win.SHGetPathFromIDList(pidl, &buf[0]) {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
