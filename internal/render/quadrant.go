package render

// quadrant glyphs by 4-bit mask
var quadGlyphs = [16]rune{
	' ', '▘', '▝', '▀',
	'▖', '▌', '▞', '▛',
	'▗', '▚', '▐', '▜',
	'▄', '▙', '▟', '█',
}

// EncodeQuadrant: 2x2 sub-pixel encoding
var quadrantMasks = [7]uint8{1, 2, 4, 8, 3, 5, 9}

func EncodeQuadrant(tl, tr, bl, br Color) (rune, Color, Color) {
	if tl == tr && tl == bl && tl == br {
		return ' ', tl, tl
	}
	px := [4]Color{tl, tr, bl, br}
	bestErr := -1
	var bestMask uint8
	var bestFG, bestBG Color
	for _, mask := range quadrantMasks {
		var fr, fg, fb, ur, ug, ub int
		fn, bn := 0, 0
		for i := 0; i < 4; i++ {
			c := px[i]
			if mask&(1<<uint(i)) != 0 {
				fr += int(c.R)
				fg += int(c.G)
				fb += int(c.B)
				fn++
			} else {
				ur += int(c.R)
				ug += int(c.G)
				ub += int(c.B)
				bn++
			}
		}
		fAvg := Color{R: uint8((fr + fn/2) / fn), G: uint8((fg + fn/2) / fn), B: uint8((fb + fn/2) / fn)}
		bAvg := Color{R: uint8((ur + bn/2) / bn), G: uint8((ug + bn/2) / bn), B: uint8((ub + bn/2) / bn)}
		err := 0
		for i := 0; i < 4; i++ {
			c := px[i]
			m := fAvg
			if mask&(1<<uint(i)) == 0 {
				m = bAvg
			}
			dr := int(c.R) - int(m.R)
			dg := int(c.G) - int(m.G)
			db := int(c.B) - int(m.B)
			err += 3*dr*dr + 6*dg*dg + db*db
		}
		if bestErr < 0 || err < bestErr {
			bestErr = err
			bestMask = mask
			bestFG, bestBG = fAvg, bAvg
		}
	}
	return quadGlyphs[bestMask], bestFG, bestBG
}

// DrawQuadrants: quadrant sub-pixel canvas
func DrawQuadrants(b *Buffer, x, y, cols, rows int, pix []Color, pixW int) {
	for ry := 0; ry < rows; ry++ {
		top := (ry * 2) * pixW
		bot := (ry*2 + 1) * pixW
		for rx := 0; rx < cols; rx++ {
			col := rx * 2
			ti := top + col
			bi := bot + col
			if bi+1 >= len(pix) || ti+1 >= len(pix) || col+1 >= pixW {
				continue
			}
			glyph, fg, bg := EncodeQuadrant(pix[ti], pix[ti+1], pix[bi], pix[bi+1])
			b.Set(x+rx, y+ry, glyph, fg, bg, 0)
		}
	}
}
