package ui

import "github.com/egoist/mygo/internal/framewhy"

func whyNote(kind string) {
	if framewhy.On {
		framewhy.Note(kind, 2)
	}
}

func whyFrame() { framewhy.Frame() }
