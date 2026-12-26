// Package font has the font of the interface, upright and in italics, each also bold.
package font

import (
	"bytes"
	_ "embed"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

//go:embed LiberationSans-Regular.ttf
var regular []byte

//go:embed LiberationSans-Italic.ttf
var italic []byte

//go:embed LiberationSans-Bold.ttf
var bold []byte

//go:embed LiberationSans-BoldItalic.ttf
var boldItalic []byte

// Licence is the text that has to go with the font.
//
//go:embed LICENSE.txt
var Licence string

// Source is the parsed font; the others are its styles.
var (
	Source     = parsed(regular)
	Italic     = parsed(italic)
	Bold       = parsed(bold)
	BoldItalic = parsed(boldItalic)
)

func parsed(file []byte) func() *text.GoTextFaceSource {
	return sync.OnceValue(func() *text.GoTextFaceSource {
		s, err := text.NewGoTextFaceSource(bytes.NewReader(file))
		if err != nil {
			panic(err) // the file is part of the program
		}
		return s
	})
}
