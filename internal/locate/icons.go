package locate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// iconSize is the width and height of an icon in pixels.
const iconSize = 64

// iconScript reads {paths, size} as JSON from stdin, and prints a JSON array
// with one base64 PNG per path. A path that does not exist gets the general
// icon of its type, so it is never an error.
const iconScript = `
ObjC.import('AppKit')
function run() {
  const input = $.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile
  const { paths, size } = JSON.parse($.NSString.alloc.initWithDataEncoding(input, $.NSUTF8StringEncoding).js)
  return JSON.stringify(paths.map(path => {
    const bitmap = $.NSBitmapImageRep.alloc.initWithBitmapDataPlanesPixelsWidePixelsHighBitsPerSampleSamplesPerPixelHasAlphaIsPlanarColorSpaceNameBytesPerRowBitsPerPixel(
      null, size, size, 8, 4, true, false, $.NSDeviceRGBColorSpace, 0, 0)
    $.NSGraphicsContext.saveGraphicsState
    $.NSGraphicsContext.setCurrentContext($.NSGraphicsContext.graphicsContextWithBitmapImageRep(bitmap))
    $.NSWorkspace.sharedWorkspace.iconForFile($(path)).drawInRect($.NSMakeRect(0, 0, size, size))
    $.NSGraphicsContext.restoreGraphicsState
    return bitmap.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $({})).base64EncodedStringWithOptions(0).js
  }))
}`

// Icons returns the icons of applications as PNG, in the order of the paths.
func (l *Locator) Icons(ctx context.Context, paths []string) ([][]byte, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	input, err := json.Marshal(struct {
		Paths []string `json:"paths"`
		Size  int      `json:"size"`
	}{paths, iconSize})
	if err != nil {
		return nil, fmt.Errorf("read icons: %w", err)
	}
	out, err := l.run(ctx, input, "/usr/bin/osascript", "-l", "JavaScript", "-e", iconScript)
	if err != nil {
		return nil, fmt.Errorf("read icons: %w", err)
	}
	var icons [][]byte
	if err := json.Unmarshal(out, &icons); err != nil {
		return nil, fmt.Errorf("read icons: %w", err)
	}
	if len(icons) != len(paths) {
		return nil, errors.New("read icons: wrong number of icons")
	}
	return icons, nil
}
