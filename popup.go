//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

const (
	popupClassName = "IduMishmiKBPopup"

	// Outer window size at 96 DPI; scaled by the system DPI at creation.
	popupWidth  = 420
	popupHeight = 300

	ctrlIDStatus = 2001
	ctrlIDToggle = 2002

	// Posted by a second instance to make the running one show its window.
	WM_SHOWPOPUP = WM_APP + 1
)

const popupHelpText = "Hold Right Alt and press E, R, O or U to type ə, ə̱, o̱, u̱.\r\n" +
	"For accents, press Right Alt + `  '  ~  or  -  and then a vowel.\r\n" +
	"Scroll Lock turns the keyboard on and off.\r\n\r\n" +
	"Closing this window keeps the keyboard running in the system tray. " +
	"Right-click the tray icon to exit."

var (
	popupHWnd  uintptr
	statusHWnd uintptr
	toggleHWnd uintptr
)

// popupWndProc handles messages for the main window.
func popupWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_COMMAND:
		if wParam&0xFFFF == ctrlIDToggle {
			toggleActive()
		}
		return 0
	case WM_SHOWPOPUP:
		showPopup()
		return 0
	case WM_CLOSE:
		// Hide instead of destroy so it can be reopened.
		procShowWindow.Call(hwnd, SW_HIDE)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

// initPopup creates the main window (hidden initially): a normal top-level
// window with a taskbar button, centered on the work area.
func initPopup() error {
	className := utf16Ptr(popupClassName)
	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		LpfnWndProc:   syscall.NewCallback(popupWndProc),
		HInstance:     hInstance,
		HbrBackground: COLOR_BTNFACE + 1,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	// The process is system-DPI aware, so sizes are in physical pixels.
	dpi, _, _ := procGetDpiForSystem.Call()
	if dpi == 0 {
		dpi = 96
	}
	scale := func(n int32) uintptr { return uintptr(n * int32(dpi) / 96) }

	var workArea RECT
	procSystemParametersInfoW.Call(SPI_GETWORKAREA, 0, uintptr(unsafe.Pointer(&workArea)), 0)
	w, h := int32(scale(popupWidth)), int32(scale(popupHeight))
	x := workArea.Left + (workArea.Right-workArea.Left-w)/2
	y := workArea.Top + (workArea.Bottom-workArea.Top-h)/2

	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr("Idu Mishmi Keyboard"))),
		WS_OVERLAPPED|WS_CAPTION|WS_SYSMENU|WS_MINIMIZEBOX,
		uintptr(x), uintptr(y),
		uintptr(w), uintptr(h),
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return err
	}
	popupHWnd = hwnd

	// 10pt Segoe UI at the system DPI (negative height = character height).
	fontHeight := -int32(10 * dpi / 72)
	font, _, _ := procCreateFontW.Call(
		uintptr(fontHeight), 0, 0, 0, FW_NORMAL, 0, 0, 0,
		DEFAULT_CHARSET, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(utf16Ptr("Segoe UI"))),
	)

	// Status label (centered).
	statusHWnd, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
		0,
		WS_CHILD|WS_VISIBLE|SS_CENTER,
		scale(20), scale(20), scale(380), scale(25),
		hwnd, ctrlIDStatus, hInstance, 0,
	)
	procSendMessageW.Call(statusHWnd, WM_SETFONT, font, 1)

	// Toggle button (centered).
	toggleHWnd, _, _ = procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
		0,
		WS_CHILD|WS_VISIBLE|BS_PUSHBUTTON,
		scale(150), scale(55), scale(120), scale(35),
		hwnd, ctrlIDToggle, hInstance, 0,
	)
	procSendMessageW.Call(toggleHWnd, WM_SETFONT, font, 1)

	// Usage instructions.
	helpHWnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
		uintptr(unsafe.Pointer(utf16Ptr(popupHelpText))),
		WS_CHILD|WS_VISIBLE,
		scale(20), scale(105), scale(380), scale(150),
		hwnd, 0, hInstance, 0,
	)
	procSendMessageW.Call(helpHWnd, WM_SETFONT, font, 1)

	updatePopup()
	return nil
}

// updatePopup refreshes the status label and button text to reflect the current state.
func updatePopup() {
	if popupHWnd == 0 {
		return
	}
	if isActive() {
		procSetWindowTextW.Call(statusHWnd, uintptr(unsafe.Pointer(utf16Ptr("Keyboard is active"))))
		procSetWindowTextW.Call(toggleHWnd, uintptr(unsafe.Pointer(utf16Ptr("Disable"))))
	} else {
		procSetWindowTextW.Call(statusHWnd, uintptr(unsafe.Pointer(utf16Ptr("Keyboard is inactive"))))
		procSetWindowTextW.Call(toggleHWnd, uintptr(unsafe.Pointer(utf16Ptr("Enable"))))
	}
}

// showPopup shows the main window (restoring it if minimized) and brings it forward.
func showPopup() {
	if popupHWnd == 0 {
		return
	}
	procShowWindow.Call(popupHWnd, SW_SHOWNORMAL)
	procSetForegroundWindow.Call(popupHWnd)
}

// showRunningInstance asks an already-running instance to show its window.
// It reports false if that instance's window could not be found.
func showRunningInstance() bool {
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr(popupClassName))), 0)
	if hwnd == 0 {
		return false
	}
	// We were just launched by the user, so we hold the right to set the
	// foreground window; pass it on so the other instance can come forward.
	procAllowSetForegroundWindow.Call(ASFW_ANY)
	procPostMessageW.Call(hwnd, WM_SHOWPOPUP, 0, 0)
	return true
}
