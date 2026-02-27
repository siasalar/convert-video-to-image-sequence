//go:build windows

package handler

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	shell32                 = syscall.NewLazyDLL("shell32.dll")
	ole32                   = syscall.NewLazyDLL("ole32.dll")
	user32                  = syscall.NewLazyDLL("user32.dll")
	procSHBrowseForFolder   = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	procCoInitialize        = ole32.NewProc("CoInitialize")
	procCoUninitialize      = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree       = ole32.NewProc("CoTaskMemFree")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
)

const (
	bifReturnOnlyFSDirs = 0x00000001
	bifNewDialogStyle   = 0x00000040
	bifEditBox          = 0x00000010
	maxPath             = 260
)

type browseInfo struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

// nativePickFolder opens the Windows native folder picker dialog using
// the SHBrowseForFolder Win32 API. Returns the selected path, or empty
// string if the user cancelled. Returns an error only on API failure.
func nativePickFolder() (string, error) {
	var result string
	var pickErr error

	done := make(chan struct{})
	go func() {
		defer close(done)
		// SHBrowseForFolder requires STA COM apartment on a locked OS thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		procCoInitialize.Call(0)
		defer procCoUninitialize.Call()

		title, _ := syscall.UTF16PtrFromString("Select output folder")
		displayName := make([]uint16, maxPath)

		// Use the current foreground window as the dialog owner so it
		// appears in front of the browser.
		hwnd, _, _ := procGetForegroundWindow.Call()

		bi := browseInfo{
			hwndOwner:      hwnd,
			pszDisplayName: &displayName[0],
			lpszTitle:      title,
			ulFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle | bifEditBox,
		}

		pidl, _, _ := procSHBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
		if pidl == 0 {
			return // user cancelled
		}
		defer procCoTaskMemFree.Call(pidl)

		pathBuf := make([]uint16, maxPath)
		ret, _, _ := procSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
		if ret == 0 {
			pickErr = fmt.Errorf("failed to resolve folder path")
			return
		}

		result = syscall.UTF16ToString(pathBuf)
	}()
	<-done

	return result, pickErr
}
