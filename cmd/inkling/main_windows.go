// Inkling is a small plain-text editor with autocorrect and next-word suggestions.
package main

import (
	"embed"
	"encoding/binary"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

//go:embed Inkling.ico
var journalICO embed.FS

func itoa(n int) string { return strconv.Itoa(n) }

func appIcon() uintptr {
	data, err := journalICO.ReadFile("Inkling.ico")
	if err != nil || len(data) < 22 {
		return 0
	}
	size := binary.LittleEndian.Uint32(data[14:18])
	offset := binary.LittleEndian.Uint32(data[18:22])
	if int(offset+size) > len(data) || size == 0 {
		return 0
	}
	return call(pCreateIconFromRes, uintptr(unsafe.Pointer(&data[offset])), uintptr(size), 1, 0x00030000, 0, 0, 0x40)
}

var a = &app{ready: make(chan engines, 1), aiResults: make(chan aiResult, 8)}

func wndProc(h uintptr, m uint32, wp, lp uintptr) uintptr {
	x, y := int(int16(lp&0xffff)), int(int16(lp>>16&0xffff))
	if len(a.tabs) == 0 {
		return call(pDefWindowProc, h, uintptr(m), wp, lp)
	}
	switch m {
	case wmPaint:
		a.paint()
		return 0
	case wmEraseBkgnd:
		return 1
	case wmSize:
		a.redraw()
		return 0
	case wmSetFocus, wmKillFocus:
		a.focused, a.blink = m == wmSetFocus, true
		a.redraw()
		return 0
	case wmKeyDown:
		if a.key(int(wp)) {
			return 0
		}
	case wmChar:
		a.char(uint16(wp))
		return 0
	case wmLButtonDown, wmLButtonDbl:
		a.mouseDown(x, y, m == wmLButtonDbl)
		return 0
	case wmLButtonUp:
		a.mouseUp()
		return 0
	case wmMouseMove:
		a.mouseMove(x, y)
		return 0
	case wmRButtonUp:
		if a.customThemeOpen {
			return 0
		}
		a.contextMenu(x, y)
		return 0
	case wmMButtonUp:
		if a.customThemeOpen {
			return 0
		}
		for _, b := range a.closeButtons {
			if inside(b.r, x, y) {
				b.do()
				a.after()
				break
			}
		}
		return 0
	case wmMouseWheel:
		delta := int(int16(wp >> 16))
		if a.customThemeOpen {
			a.themeValue = maxFloat(0.55, minFloat(1, a.themeValue+float64(delta)/1200))
			a.redraw()
			return 0
		}
		switch {
		case wp&0x8 != 0: // ctrl
			if delta > 0 {
				a.zoom(a.cfg.Zoom + 10)
			} else if delta < 0 {
				a.zoom(a.cfg.Zoom - 10)
			}
		case wp&0x4 != 0 && !a.cfg.Wrap: // shift
			a.tab().left = max(0, a.tab().left-delta)
		default:
			a.scrollTo(a.tab().top - delta*3/120)
		}
		a.redraw()
		return 0
	case wmSetCursor:
		if lp&0xffff == 1 { // client area
			var p point
			getCursor(&p)
			call(pScreenToClient, h, ptr(&p))
			id := uintptr(32512) // arrow
			if inside(a.area, int(p.X), int(p.Y)) {
				id = 32513 // I-beam
			}
			if a.customThemeOpen {
				id = 32512
			}
			call(pSetCursor, call(pLoadCursor, 0, id))
			return 1
		}
	case wmTimer:
		switch wp {
		case aiTimer:
			call(pKillTimer, h, aiTimer)
			a.askAI()
		case blinkTimer:
			a.blink = !a.blink
			a.redraw()
		}
		return 0
	case wmApp:
		a.enginesReady()
		a.redraw()
		return 0
	case wmApp + 1:
		a.aiArrived()
		a.redraw()
		return 0
	case wmDropFiles:
		for _, f := range droppedFiles(wp) {
			a.open(f)
		}
		a.after()
		return 0
	case wmDpiChanged:
		a.dpi = int(wp & 0xffff)
		r := (*rect)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
		call(pSetWindowPos, h, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0x14)
		return 0
	case wmClose:
		a.close()
		return 0
	case wmQueryEndSession:
		if a.confirmAll() {
			a.persist()
			return 1
		}
		return 0
	case wmDestroy:
		call(pPostQuitMessage, 0)
		return 0
	}
	return call(pDefWindowProc, h, uintptr(m), wp, lp)
}

var pGetCursorPos = user32.NewProc("GetCursorPos")

func getCursor(p *point) { call(pGetCursorPos, ptr(p)) }

func main() {
	runtime.LockOSThread()
	if pSetProcessDpiCtx.Find() == nil {
		call(pSetProcessDpiCtx, ^uintptr(3)) // per-monitor v2
	}
	a.dpi, a.blink = 96, true
	a.loadSettings()
	inst := call(pGetModuleHandle, 0)
	class := utf("InklingWindow")
	icon := appIcon()
	if icon == 0 {
		icon = call(user32.NewProc("LoadIconW"), 0, 32512)
	}
	a.icon = icon
	wc := wndClassEx{Style: 0x8 /* double clicks */, WndProc: syscall.NewCallback(wndProc), Instance: inst,
		Cursor: call(pLoadCursor, 0, 32512), Icon: icon, IconSm: icon, ClassName: class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if call(pRegisterClassEx, ptr(&wc)) == 0 {
		return
	}
	// Keep the resize/system menu/minimize/maximize styles, but draw the caption
	// ourselves so the icon, tabs, and window buttons share Notepad's top row.
	const overlapped, useDefault = 0x000F0000, 0x80000000
	h := call(pCreateWindowEx, 0, ptr(class), str(appName), overlapped, useDefault, useDefault, 1000, 640, 0, 0, inst, 0)
	if h == 0 {
		return
	}
	a.hwnd = h
	// Remove any native caption that Windows may have retained, leaving only
	// the themed caption and controls drawn by Inkling.
	const gwlStyle = ^uintptr(15) // GWL_STYLE (-16)
	style := call(pGetWindowLongPtr, h, gwlStyle)
	style &^= 0x00C00000 // WS_CAPTION
	call(pSetWindowLongPtr, h, gwlStyle, style)
	call(pSetWindowPos, h, 0, 0, 0, 0, 0, 0x27) // frame changed; no move/size/z-order
	if icon != 0 {
		call(pSendMessage, h, wmSetIcon, 0, icon)
		call(pSendMessage, h, wmSetIcon, 1, icon)
	}
	if pGetDpiForWindow.Find() == nil {
		if d := int(call(pGetDpiForWindow, h)); d > 0 {
			a.dpi = d
		}
	}
	if a.dpi != 96 {
		call(pSetWindowPos, h, 0, 0, 0, uintptr(a.px(1000)), uintptr(a.px(640)), 0x16)
	}
	setChromeTheme(h, a.cfg.Theme != 0)
	a.newTab()
	for _, f := range os.Args[1:] {
		if _, err := os.Stat(f); err == nil {
			a.open(f)
		}
	}
	a.loadEngines()
	call(pDragAcceptFiles, h, 1)
	call(pSetTimer, h, blinkTimer, 530, 0)
	call(pShowWindow, h, 10)
	call(pUpdateWindow, h)
	var m msg
	for int32(call(pGetMessage, ptr(&m), 0, 0, 0)) > 0 {
		call(pTranslateMessage, ptr(&m))
		call(pDispatchMessage, ptr(&m))
	}
}
