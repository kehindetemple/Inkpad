package main

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	gdiplus             = syscall.NewLazyDLL("gdiplus.dll")
	pGdiplusStartup     = gdiplus.NewProc("GdiplusStartup")
	pGdiplusShutdown    = gdiplus.NewProc("GdiplusShutdown")
	pGdipLoadImage      = gdiplus.NewProc("GdipLoadImageFromFile")
	pGdipGetWidth       = gdiplus.NewProc("GdipGetImageWidth")
	pGdipGetHeight      = gdiplus.NewProc("GdipGetImageHeight")
	pGdipCreateGraphics = gdiplus.NewProc("GdipCreateFromHDC")
	pGdipDrawRect       = gdiplus.NewProc("GdipDrawImageRectRectI")
	pGdipDisposeImage   = gdiplus.NewProc("GdipDisposeImage")
	pGdipDeleteGraphics = gdiplus.NewProc("GdipDeleteGraphics")
	gdipToken           uintptr
)

type gdiplusStartupInput struct {
	GdiPlusVersion           uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs   int32
}

var imageReference = regexp.MustCompile(`^!\[([^\]]*)\]\((.*)\|([0-9]+)\)$`)

func initGDIPlus() {
	if gdipToken != 0 {
		return
	}
	input := gdiplusStartupInput{GdiPlusVersion: 1}
	pGdiplusStartup.Call(uintptr(unsafe.Pointer(&gdipToken)), uintptr(unsafe.Pointer(&input)), 0)
}

type imageReferenceData struct {
	path  string
	width int
}

func parseImageReference(line string) (imageReferenceData, bool) {
	m := imageReference.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return imageReferenceData{}, false
	}
	width, err := strconv.Atoi(m[3])
	if err != nil || width < 16 {
		return imageReferenceData{}, false
	}
	path := m[2]
	if !filepath.IsAbs(path) {
		path = filepath.Clean(path)
	}
	return imageReferenceData{path: path, width: width}, true
}

func (a *app) imageSize(path string) (int, int) {
	initGDIPlus()
	var image uintptr
	status, _, _ := pGdipLoadImage.Call(str(path), uintptr(unsafe.Pointer(&image)))
	if status != 0 || image == 0 {
		return 0, 0
	}
	defer pGdipDisposeImage.Call(image)
	var width, height uint32
	pGdipGetWidth.Call(image, uintptr(unsafe.Pointer(&width)))
	pGdipGetHeight.Call(image, uintptr(unsafe.Pointer(&height)))
	return int(width), int(height)
}

func (a *app) drawImage(dc uintptr, x, y, width int, path string) (int, bool) {
	initGDIPlus()
	var image uintptr
	status, _, _ := pGdipLoadImage.Call(str(path), uintptr(unsafe.Pointer(&image)))
	if status != 0 || image == 0 {
		return 0, false
	}
	defer pGdipDisposeImage.Call(image)
	var sourceWidth, sourceHeight uint32
	pGdipGetWidth.Call(image, uintptr(unsafe.Pointer(&sourceWidth)))
	pGdipGetHeight.Call(image, uintptr(unsafe.Pointer(&sourceHeight)))
	if sourceWidth == 0 || sourceHeight == 0 {
		return 0, false
	}
	height := int(uint64(width) * uint64(sourceHeight) / uint64(sourceWidth))
	var graphics uintptr
	status, _, _ = pGdipCreateGraphics.Call(dc, uintptr(unsafe.Pointer(&graphics)))
	if status != 0 || graphics == 0 {
		return 0, false
	}
	defer pGdipDeleteGraphics.Call(graphics)
	status, _, _ = pGdipDrawRect.Call(graphics, image,
		uintptr(x), uintptr(y), uintptr(width), uintptr(height),
		0, 0, uintptr(sourceWidth), uintptr(sourceHeight),
		2, 0, 0, 0)
	if status != 0 {
		return 0, false
	}
	return height, true
}
