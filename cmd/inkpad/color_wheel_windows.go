package main

import (
	"fmt"
	"math"
	"unsafe"
)

type themeDialogLayout struct {
	panel, wheel, brightness, cancel, apply rect
}

type bitmapInfoHeader struct {
	Size          uint32
	Width, Height int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

func mixColor(a, b uintptr, amount float64) uintptr {
	channel := func(shift uint) int {
		av, bv := float64((a>>shift)&0xff), float64((b>>shift)&0xff)
		return int(av*(1-amount) + bv*amount + 0.5)
	}
	return rgb(channel(0), channel(8), channel(16))
}

func customColorHex(h, s, v float64) string {
	r, g, b := hsvRGB(h, s, v)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

func hsvRGB(h, s, v float64) (int, int, int) {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	s = maxFloat(0, minFloat(s, 1))
	v = maxFloat(0, minFloat(v, 1))
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return int((r+m)*255 + 0.5), int((g+m)*255 + 0.5), int((b+m)*255 + 0.5)
}

func rgbHSV(r, g, b int) (h, s, v float64) {
	rf, gf, bf := float64(r)/255, float64(g)/255, float64(b)/255
	maxc, minc := math.Max(rf, math.Max(gf, bf)), math.Min(rf, math.Min(gf, bf))
	delta := maxc - minc
	v = maxc
	if maxc > 0 {
		s = delta / maxc
	}
	if delta == 0 {
		return
	}
	switch maxc {
	case rf:
		h = 60 * math.Mod((gf-bf)/delta, 6)
	case gf:
		h = 60 * ((bf-rf)/delta + 2)
	default:
		h = 60 * ((rf-gf)/delta + 4)
	}
	if h < 0 {
		h += 360
	}
	return
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func (a *app) openCustomTheme() {
	color := cAccent
	if a.cfg.CustomColor != "" {
		color = colorValue(a.cfg.CustomColor)
	}
	r, g, b := int(color&0xff), int(color>>8&0xff), int(color>>16&0xff)
	a.themeHue, a.themeSat, a.themeValue = rgbHSV(r, g, b)
	if a.themeSat < 0.08 {
		a.themeSat = 0.82
	}
	a.themeValue = maxFloat(0.55, minFloat(a.themeValue, 1))
	a.themeDrag = 0
	a.customThemeOpen = true
	a.redraw()
}

func (a *app) applyCustomTheme() {
	a.cfg.CustomColor = customColorHex(a.themeHue, a.themeSat, a.themeValue)
	a.customThemeOpen = false
	a.themeDrag = 0
	a.setTheme(4)
}

func (a *app) customThemeLayout() themeDialogLayout {
	margin := a.px(20)
	w := min(a.px(580), a.w-2*margin)
	h := min(a.px(420), a.h-2*margin)
	w, h = max(a.px(360), w), max(a.px(320), h)
	x, y := (a.w-w)/2, (a.h-h)/2
	size := min(a.px(220), min(h-a.px(166), w/2-a.px(12)))
	size = max(a.px(152), size)
	wheelX, wheelY := x+a.px(26), y+a.px(94)
	rightX := wheelX + size + a.px(28)
	buttonY := y + h - a.px(52)
	applyW, cancelW, gap := a.px(104), a.px(92), a.px(10)
	return themeDialogLayout{
		panel:      rect{int32(x), int32(y), int32(x + w), int32(y + h)},
		wheel:      rect{int32(wheelX), int32(wheelY), int32(wheelX + size), int32(wheelY + size)},
		brightness: rect{int32(rightX), int32(y + a.px(236)), int32(x + w - a.px(26)), int32(y + a.px(254))},
		cancel:     rect{int32(x + w - a.px(26) - applyW - gap - cancelW), int32(buttonY), int32(x + w - a.px(26) - applyW - gap), int32(buttonY + a.px(34))},
		apply:      rect{int32(x + w - a.px(26) - applyW), int32(buttonY), int32(x + w - a.px(26)), int32(buttonY + a.px(34))},
	}
}

func (a *app) drawCustomTheme(dc uintptr) {
	l := a.customThemeLayout()
	a.fill(dc, 0, 0, a.w, a.h, mixColor(cPage, cTabs, 0.55))
	a.roundFill(dc, int(l.panel.L)+a.px(5), int(l.panel.T)+a.px(6), int(l.panel.R-l.panel.L), int(l.panel.B-l.panel.T), a.px(14), cTabs)
	a.roundFill(dc, int(l.panel.L)-1, int(l.panel.T)-1, int(l.panel.R-l.panel.L)+2, int(l.panel.B-l.panel.T)+2, a.px(14), cLine)
	a.roundFill(dc, int(l.panel.L), int(l.panel.T), int(l.panel.R-l.panel.L), int(l.panel.B-l.panel.T), a.px(13), cChrome)
	x, y := int(l.panel.L), int(l.panel.T)
	a.label(dc, x+a.px(26), y+a.px(14), a.px(32), "Custom theme color", cText)
	a.label(dc, x+a.px(26), y+a.px(42), a.px(24), "Choose a hue on the wheel, then adjust brightness.", cDim)
	a.fill(dc, x+a.px(24), y+a.px(76), int(l.panel.R-l.panel.L)-a.px(48), a.px(1), cLine)
	a.drawColorWheel(dc, l.wheel)
	a.drawWheelMarker(dc, l.wheel)

	rightX := int(l.wheel.R) + a.px(28)
	color := colorValue(customColorHex(a.themeHue, a.themeSat, a.themeValue))
	swatch := rect{int32(rightX), int32(int(l.panel.T) + a.px(98)), int32(rightX + a.px(64)), int32(int(l.panel.T) + a.px(162))}
	a.roundFill(dc, int(swatch.L)-1, int(swatch.T)-1, int(swatch.R-swatch.L)+2, int(swatch.B-swatch.T)+2, a.px(8), cLine)
	a.roundFill(dc, int(swatch.L), int(swatch.T), int(swatch.R-swatch.L), int(swatch.B-swatch.T), a.px(7), color)
	a.label(dc, rightX+a.px(78), int(l.panel.T)+a.px(103), a.px(26), "Preview", cDim)
	a.label(dc, rightX+a.px(78), int(l.panel.T)+a.px(129), a.px(26), customColorHex(a.themeHue, a.themeSat, a.themeValue), cText)
	a.label(dc, rightX, int(l.panel.T)+a.px(194), a.px(24), "Brightness", cText)
	a.label(dc, int(l.brightness.R)-a.px(42), int(l.panel.T)+a.px(194), a.px(24), fmt.Sprintf("%d%%", int(a.themeValue*100+0.5)), cDim)
	a.drawBrightnessTrack(dc, l.brightness)
	a.label(dc, rightX, int(l.panel.T)+a.px(266), a.px(22), "Drag on the wheel to pick a color.", cDim)
	a.drawThemeDialogButton(dc, l.cancel, "Cancel", false)
	a.drawThemeDialogButton(dc, l.apply, "Apply theme", true)
}

func (a *app) drawColorWheel(dc uintptr, r rect) {
	size := int(r.R - r.L)
	if a.wheelDC == 0 {
		a.wheelDC = call(pCreateCompatibleDC, dc)
	}
	if a.wheelDC == 0 {
		return
	}
	if a.wheelBitmap == 0 || a.wheelSize != size {
		info := bitmapInfoHeader{Size: 40, Width: int32(size), Height: -int32(size), Planes: 1, BitCount: 32}
		var bits uintptr
		bmp := call(pCreateDIBSection, dc, ptr(&info), 0, ptr(&bits), 0, 0)
		if bmp == 0 || bits == 0 {
			return
		}
		call(pSelectObject, a.wheelDC, bmp)
		if a.wheelBitmap != 0 {
			call(pDeleteObject, a.wheelBitmap)
		}
		a.wheelBitmap, a.wheelBits, a.wheelSize = bmp, bits, size
		a.wheelValue = -1
	}
	value := int(a.themeValue * 1000)
	if a.wheelValue != value {
		a.updateColorWheelPixels()
		a.wheelValue = value
	}
	call(pBitBlt, dc, uintptr(r.L), uintptr(r.T), uintptr(size), uintptr(size), a.wheelDC, 0, 0, 0x00CC0020)
}

func (a *app) updateColorWheelPixels() {
	size := a.wheelSize
	pixels := unsafe.Slice((*uint32)(unsafe.Pointer(a.wheelBits)), size*size)
	center, radius := float64(size-1)/2, float64(size)/2-2
	bg := uint32((cChrome&0xff)<<16 | (cChrome>>8&0xff)<<8 | (cChrome >> 16 & 0xff))
	for y := 0; y < size; y++ {
		dy := (center - float64(y)) / radius
		for x := 0; x < size; x++ {
			dx := (float64(x) - center) / radius
			distance := math.Hypot(dx, dy)
			index := y*size + x
			if distance > 1.015 {
				pixels[index] = bg
				continue
			}
			hue := math.Atan2(dy, dx) * 180 / math.Pi
			sat := minFloat(distance, 1)
			r, g, b := hsvRGB(hue, sat, a.themeValue)
			color := uint32(r<<16 | g<<8 | b)
			if distance > 1 {
				color = mixPacked(color, bg, minFloat(1, (distance-1)*radius/2))
			}
			pixels[index] = color
		}
	}
}

func mixPacked(a, b uint32, amount float64) uint32 {
	blend := func(shift uint) uint32 {
		av, bv := float64((a>>shift)&0xff), float64((b>>shift)&0xff)
		return uint32(av*(1-amount) + bv*amount + 0.5)
	}
	return blend(16)<<16 | blend(8)<<8 | blend(0)
}

func (a *app) drawWheelMarker(dc uintptr, r rect) {
	cx, cy := int(r.L+r.R)/2, int(r.T+r.B)/2
	radius := float64(int(r.R-r.L)/2 - a.px(8))
	angle := a.themeHue * math.Pi / 180
	x := cx + int(math.Cos(angle)*a.themeSat*radius)
	y := cy - int(math.Sin(angle)*a.themeSat*radius)
	a.fill(dc, x-a.px(1), y-a.px(8), a.px(2), a.px(16), cTabs)
	a.fill(dc, x-a.px(8), y-a.px(1), a.px(16), a.px(2), cTabs)
	a.fill(dc, x, y-a.px(7), max(1, a.px(1)), a.px(14), cText)
	a.fill(dc, x-a.px(7), y, a.px(14), max(1, a.px(1)), cText)
}

func (a *app) drawBrightnessTrack(dc uintptr, r rect) {
	a.roundFill(dc, int(r.L)-1, int(r.T)-1, int(r.R-r.L)+2, int(r.B-r.T)+2, a.px(5), cLine)
	steps := 40
	for i := 0; i < steps; i++ {
		left := int(r.L) + (int(r.R-r.L))*i/steps
		right := int(r.L) + (int(r.R-r.L))*(i+1)/steps
		value := 0.55 + 0.45*float64(i)/float64(steps-1)
		red, green, blue := hsvRGB(a.themeHue, a.themeSat, value)
		a.fill(dc, left, int(r.T), max(1, right-left), int(r.B-r.T), rgb(red, green, blue))
	}
	position := (a.themeValue - 0.55) / 0.45
	x := int(r.L) + int(position*float64(r.R-r.L))
	a.fill(dc, x-a.px(2), int(r.T)-a.px(4), a.px(4), int(r.B-r.T)+a.px(8), cText)
}

func (a *app) drawThemeDialogButton(dc uintptr, r rect, label string, primary bool) {
	bg, fg := cHover, cText
	if primary {
		bg, fg = cAccent, contrastColor(cAccent)
	}
	if inside(r, int(a.mouse.X), int(a.mouse.Y)) {
		if primary {
			bg = mixColor(bg, rgb(255, 255, 255), 0.12)
		} else {
			bg = mixColor(bg, cText, 0.10)
		}
	}
	a.roundFill(dc, int(r.L), int(r.T), int(r.R-r.L), int(r.B-r.T), a.px(7), bg)
	w := a.uiWidth(dc, label)
	a.label(dc, int(r.L)+(int(r.R-r.L)-w)/2, int(r.T), int(r.B-r.T), label, fg)
}

func contrastColor(color uintptr) uintptr {
	r, g, b := float64(color&0xff), float64(color>>8&0xff), float64(color>>16&0xff)
	if 0.299*r+0.587*g+0.114*b > 150 {
		return rgb(28, 30, 35)
	}
	return rgb(255, 255, 255)
}

func (a *app) customThemeMouseDown(x, y int) {
	l := a.customThemeLayout()
	switch {
	case inside(l.apply, x, y):
		a.applyCustomTheme()
	case inside(l.cancel, x, y):
		a.customThemeOpen, a.themeDrag = false, 0
		a.redraw()
	case inside(l.wheel, x, y):
		a.themeDrag = 1
		call(pSetCapture, a.hwnd)
		a.updateCustomThemePointer(x, y)
	case inside(l.brightness, x, y):
		a.themeDrag = 2
		call(pSetCapture, a.hwnd)
		a.updateCustomThemePointer(x, y)
	case !inside(l.panel, x, y):
		a.customThemeOpen, a.themeDrag = false, 0
		a.redraw()
	}
}

func (a *app) updateCustomThemePointer(x, y int) {
	l := a.customThemeLayout()
	if a.themeDrag == 1 {
		cx, cy := float64(l.wheel.L+l.wheel.R)/2, float64(l.wheel.T+l.wheel.B)/2
		radius := float64(int(l.wheel.R-l.wheel.L)/2 - a.px(8))
		dx, dy := (float64(x)-cx)/radius, (cy-float64(y))/radius
		a.themeSat = minFloat(1, math.Hypot(dx, dy))
		a.themeHue = math.Atan2(dy, dx) * 180 / math.Pi
		if a.themeHue < 0 {
			a.themeHue += 360
		}
	} else if a.themeDrag == 2 {
		fraction := (float64(x) - float64(l.brightness.L)) / float64(max(1, int(l.brightness.R-l.brightness.L)))
		a.themeValue = 0.55 + 0.45*maxFloat(0, minFloat(fraction, 1))
	}
	a.redraw()
}
