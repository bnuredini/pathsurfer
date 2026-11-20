package uiutil

import (
	"github.com/gdamore/tcell/v3"
)

func DrawFullLine(screen tcell.Screen, y int, text string, style tcell.Style) {
	w, _ := screen.Size()
	col := 0
	
	for _, r := range text {
		screen.SetContent(col, y, r, nil, style)

		if col >= w-1 {
			break
		}
		col++
	}

	for col < w {
		screen.SetContent(col, y, ' ', nil, style)
		col++
	}
}

func DrawText(screen tcell.Screen, x, y int, text string, style tcell.Style) {
	w, _ := screen.Size()
	col := x 
	
	for _, r := range text {
		screen.SetContent(col, y, r, nil, style)

		if col >= w-1 {
			break
		}
		col++
	}
}
