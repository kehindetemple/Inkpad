package main

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	uxtheme  = syscall.NewLazyDLL("uxtheme.dll")
	ntdll    = syscall.NewLazyDLL("ntdll.dll")

	pRegisterClassEx     = user32.NewProc("RegisterClassExW")
	pCreateWindowEx      = user32.NewProc("CreateWindowExW")
	pDefWindowProc       = user32.NewProc("DefWindowProcW")
	pGetMessage          = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessage     = user32.NewProc("DispatchMessageW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pPostMessage         = user32.NewProc("PostMessageW")
	pSendMessage         = user32.NewProc("SendMessageW")
	pDestroyWindow       = user32.NewProc("DestroyWindow")
	pShowWindow          = user32.NewProc("ShowWindow")
	pUpdateWindow        = user32.NewProc("UpdateWindow")
	pInvalidateRect      = user32.NewProc("InvalidateRect")
	pBeginPaint          = user32.NewProc("BeginPaint")
	pEndPaint            = user32.NewProc("EndPaint")
	pGetClientRect       = user32.NewProc("GetClientRect")
	pGetDC               = user32.NewProc("GetDC")
	pReleaseDC           = user32.NewProc("ReleaseDC")
	pFillRect            = user32.NewProc("FillRect")
	pLoadCursor          = user32.NewProc("LoadCursorW")
	pCreateIconFromRes   = user32.NewProc("CreateIconFromResourceEx")
	pSetCursor           = user32.NewProc("SetCursor")
	pSetCapture          = user32.NewProc("SetCapture")
	pReleaseCapture      = user32.NewProc("ReleaseCapture")
	pGetKeyState         = user32.NewProc("GetKeyState")
	pSetTimer            = user32.NewProc("SetTimer")
	pKillTimer           = user32.NewProc("KillTimer")
	pSetWindowText       = user32.NewProc("SetWindowTextW")
	pMessageBox          = user32.NewProc("MessageBoxW")
	pCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	pAppendMenu          = user32.NewProc("AppendMenuW")
	pTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	pDestroyMenu         = user32.NewProc("DestroyMenu")
	pClientToScreen      = user32.NewProc("ClientToScreen")
	pScreenToClient      = user32.NewProc("ScreenToClient")
	pOpenClipboard       = user32.NewProc("OpenClipboard")
	pCloseClipboard      = user32.NewProc("CloseClipboard")
	pEmptyClipboard      = user32.NewProc("EmptyClipboard")
	pGetClipboardData    = user32.NewProc("GetClipboardData")
	pSetClipboardData    = user32.NewProc("SetClipboardData")
	pSetProcessDpiCtx    = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForWindow     = user32.NewProc("GetDpiForWindow")
	pGetWindowLongPtr    = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtr    = user32.NewProc("SetWindowLongPtrW")
	pSetWindowPos        = user32.NewProc("SetWindowPos")
	pIsZoomed            = user32.NewProc("IsZoomed")
	pDrawIconEx          = user32.NewProc("DrawIconEx")
	pGetDoubleClickTime  = user32.NewProc("GetDoubleClickTime")
	pKeybdEvent          = user32.NewProc("keybd_event")
	pCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBmp = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject        = gdi32.NewProc("SelectObject")
	pDeleteObject        = gdi32.NewProc("DeleteObject")
	pDeleteDC            = gdi32.NewProc("DeleteDC")
	pBitBlt              = gdi32.NewProc("BitBlt")
	pCreateSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	pCreateDIBSection    = gdi32.NewProc("CreateDIBSection")
	pCreateRoundRectRgn  = gdi32.NewProc("CreateRoundRectRgn")
	pFillRgn             = gdi32.NewProc("FillRgn")
	pCreateFont          = gdi32.NewProc("CreateFontW")
	pSetTextColor        = gdi32.NewProc("SetTextColor")
	pSetBkMode           = gdi32.NewProc("SetBkMode")
	pExtTextOut          = gdi32.NewProc("ExtTextOutW")
	pGetTextExtent       = gdi32.NewProc("GetTextExtentPoint32W")
	pGetTextMetrics      = gdi32.NewProc("GetTextMetricsW")
	pIntersectClipRect   = gdi32.NewProc("IntersectClipRect")
	pSelectClipRgn       = gdi32.NewProc("SelectClipRgn")
	pGetModuleHandle     = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc         = kernel32.NewProc("GlobalAlloc")
	pGlobalLock          = kernel32.NewProc("GlobalLock")
	pGlobalUnlock        = kernel32.NewProc("GlobalUnlock")
	pGlobalSize          = kernel32.NewProc("GlobalSize")
	pGlobalFree          = kernel32.NewProc("GlobalFree")
	pMoveMemory          = kernel32.NewProc("RtlMoveMemory")
	pGetProcAddress      = kernel32.NewProc("GetProcAddress")
	pGetOpenFileName     = comdlg32.NewProc("GetOpenFileNameW")
	pGetSaveFileName     = comdlg32.NewProc("GetSaveFileNameW")
	pDragAcceptFiles     = shell32.NewProc("DragAcceptFiles")
	pDragQueryFile       = shell32.NewProc("DragQueryFileW")
	pDragFinish          = shell32.NewProc("DragFinish")
	pDwmSetAttribute     = dwmapi.NewProc("DwmSetWindowAttribute")
	pRtlGetVersion       = ntdll.NewProc("RtlGetNtVersionNumbers")
	pWineVersion         = ntdll.NewProc("wine_get_version")
)

const (
	wmDestroy, wmSize, wmSetFocus, wmKillFocus  = 0x02, 0x05, 0x07, 0x08
	wmSetIcon                                   = 0x80
	wmNcLButtonDown                             = 0xA1
	wmPaint, wmClose, wmEraseBkgnd, wmSetCursor = 0x0F, 0x10, 0x14, 0x20
	wmQueryEndSession, wmKeyDown, wmChar        = 0x11, 0x100, 0x102
	wmSysKeyDown, wmTimer, wmMouseMove          = 0x104, 0x113, 0x200
	wmLButtonDown, wmLButtonUp, wmLButtonDbl    = 0x201, 0x202, 0x203
	wmRButtonUp, wmMButtonUp, wmMouseWheel      = 0x205, 0x208, 0x20A
	wmDropFiles, wmDpiChanged                   = 0x233, 0x2E0
	wmApp                                       = 0x8000

	vkBack, vkTab, vkReturn, vkShift, vkControl, vkMenu = 0x08, 0x09, 0x0D, 0x10, 0x11, 0x12
	vkEscape, vkPrior, vkNext, vkEnd, vkHome            = 0x1B, 0x21, 0x22, 0x23, 0x24
	vkLeft, vkUp, vkRight, vkDown, vkInsert, vkDelete   = 0x25, 0x26, 0x27, 0x28, 0x2D, 0x2E
	vkF3, vkF5                                          = 0x72, 0x74

	mfString, mfGray, mfChecked, mfSeparator = 0x0, 0x1, 0x8, 0x800
	tpmReturnCmd, tpmRightButton             = 0x100, 0x2
	etoClipped, etoOpaque                    = 0x4, 0x2
	cfUnicodeText                            = 13
)

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
}
type wndClassEx struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}
type paintStruct struct {
	Hdc       uintptr
	Erase     int32
	Paint     rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}
type textMetric struct {
	Height, Ascent, Descent, InternalLeading, ExternalLeading, AveCharWidth, MaxCharWidth int32
	Weight, Overhang, DigitizedAspectX, DigitizedAspectY                                  int32
	FirstChar, LastChar, DefaultChar, BreakChar                                           uint16
	Italic, Underlined, StruckOut, PitchAndFamily, CharSet                                byte
}
type openFileName struct {
	StructSize                 uint32
	Owner, Instance            uintptr
	Filter, CustomFilter       *uint16
	MaxCustFilter, FilterIndex uint32
	File                       *uint16
	MaxFile                    uint32
	FileTitle                  *uint16
	MaxFileTitle               uint32
	InitialDir, Title          *uint16
	Flags                      uint32
	FileOffset, FileExtension  uint16
	DefExt                     *uint16
	CustData, Hook             uintptr
	TemplateName               *uint16
	Reserved                   uintptr
	DwReserved, FlagsEx        uint32
}

func call(p *syscall.LazyProc, a ...uintptr) uintptr {
	r, _, _ := p.Call(a...)
	return r
}

func utf(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }
func str(s string) uintptr    { return ptr(utf(s)) }

func rgb(r, g, b int) uintptr { return uintptr(r | g<<8 | b<<16) }

func keyDown(vk int) bool { return int16(call(pGetKeyState, uintptr(vk))) < 0 }

func messageBox(h uintptr, text, title string, flags uintptr) int {
	return int(call(pMessageBox, h, str(text), str(title), flags))
}

func clipboardSet(h uintptr, s string) {
	u, err := syscall.UTF16FromString(s)
	if err != nil || call(pOpenClipboard, h) == 0 {
		return
	}
	defer call(pCloseClipboard)
	call(pEmptyClipboard)
	size := uintptr(len(u) * 2)
	m := call(pGlobalAlloc, 2 /* GMEM_MOVEABLE */, size)
	if m == 0 {
		return
	}
	p := call(pGlobalLock, m)
	call(pMoveMemory, p, uintptr(unsafe.Pointer(&u[0])), size)
	call(pGlobalUnlock, m)
	if call(pSetClipboardData, cfUnicodeText, m) == 0 {
		call(pGlobalFree, m)
	}
}

func clipboardGet(h uintptr) string {
	if call(pOpenClipboard, h) == 0 {
		return ""
	}
	defer call(pCloseClipboard)
	m := call(pGetClipboardData, cfUnicodeText)
	if m == 0 {
		return ""
	}
	n := call(pGlobalSize, m) / 2
	p := call(pGlobalLock, m)
	if p == 0 || n == 0 {
		return ""
	}
	defer call(pGlobalUnlock, m)
	u := make([]uint16, n)
	call(pMoveMemory, uintptr(unsafe.Pointer(&u[0])), p, n*2)
	return syscall.UTF16ToString(u)
}

func fileDialog(h uintptr, save bool, initial string) (string, bool) {
	buf := make([]uint16, 4096)
	if u, err := syscall.UTF16FromString(initial); err == nil && len(u) < len(buf) {
		copy(buf, u)
	}
	var filter []uint16
	for _, s := range []string{"Text documents (*.txt;*.md;*.rtf)", "*.txt;*.md;*.rtf;*.text", "All files (*.*)", "*.*"} {
		u, _ := syscall.UTF16FromString(s)
		filter = append(filter, u...)
	}
	filter = append(filter, 0)
	o := openFileName{Owner: h, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)),
		DefExt: utf("txt"), Flags: 0x80000 | 0x800 | 0x8} // explorer, path must exist, keep cwd
	o.StructSize = uint32(unsafe.Sizeof(o))
	p := pGetOpenFileName
	if save {
		p = pGetSaveFileName
		o.Flags |= 0x2 // overwrite prompt
	} else {
		o.FilterIndex = 2
		o.Flags |= 0x1000 | 0x4 // file must exist, hide read-only
	}
	if call(p, ptr(&o)) == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func imageFileDialog(h uintptr) (string, bool) {
	buf := make([]uint16, 4096)
	var filter []uint16
	for _, s := range []string{"Images (*.png;*.jpg;*.jpeg;*.bmp;*.gif)", "*.png;*.jpg;*.jpeg;*.bmp;*.gif", "All files (*.*)", "*.*"} {
		u, _ := syscall.UTF16FromString(s)
		filter = append(filter, u...)
	}
	filter = append(filter, 0)
	o := openFileName{Owner: h, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)),
		DefExt: utf("png"), Flags: 0x80000 | 0x800 | 0x8 | 0x1000 | 0x4}
	o.StructSize = uint32(unsafe.Sizeof(o))
	if call(pGetOpenFileName, ptr(&o)) == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

// setChromeTheme keeps the native title bar and popup menus in step with the
// selected editor palette.
func setChromeTheme(h uintptr, dark bool) {
	on := int32(0)
	mode := uintptr(3) // ForceLight
	if dark {
		on, mode = 1, 2 // ForceDark
	}
	if pDwmSetAttribute.Find() == nil {
		call(pDwmSetAttribute, h, 20, ptr(&on), 4)
	}
	if pWineVersion.Find() == nil || pRtlGetVersion.Find() != nil || uxtheme.Load() != nil {
		return
	}
	var major, minor, build uint32
	call(pRtlGetVersion, ptr(&major), ptr(&minor), ptr(&build))
	if major < 10 || build&0xffff < 18362 {
		return
	}
	if p := call(pGetProcAddress, uintptr(uxtheme.Handle()), 135); p != 0 { // SetPreferredAppMode
		syscall.SyscallN(p, mode)
	}
}
