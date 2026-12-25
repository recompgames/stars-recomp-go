// Package font has the one font of the interface.
package font

import (
	"bytes"
	_ "embed"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

//go:embed LiberationSans-Regular.ttf
var file []byte

// Licence is the text that has to go with the font.
//
//go:embed LICENSE.txt
var Licence string

// Source is the parsed font.
var Source = sync.OnceValue(func() *text.GoTextFaceSource {
	s, err := text.NewGoTextFaceSource(bytes.NewReader(file))
	if err != nil {
		panic(err) // the file is part of the program
	}
	return s
})
