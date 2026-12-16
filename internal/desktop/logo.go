package desktop

import (
	"bytes"
	_ "embed"
	"image/color"
	"image/png"

	"github.com/egoist/mygo/ui"
)

//go:embed logo.svg
var logoSVG []byte

var appLogo = ui.MustParseSVG(logoSVG)

// Native windows and tray icons require PNG data.
func logoPNG(size int) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, appLogo.Image(size, size, color.White)); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
