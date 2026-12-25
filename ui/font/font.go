// Package font has the font of the interface, upright and in italics.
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

// Licence is the text that has to go with the font.
//
//go:embed LICENSE.txt
var Licence string

// Source is the parsed font, Italic its italics.
var (
	Source = parsed(regular)
	Italic = parsed(italic)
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
