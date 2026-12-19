package render

// DrawHalfBlocks maps a pixel canvas (one colour per pixel, pixW wide) onto
// terminal cells using the upper half block glyph: the top pixel becomes the
// foreground colour and the bottom pixel the background colour, giving two
// vertically stacked square-ish pixels per cell.
func DrawHalfBlocks(b *Buffer, x, y, cols, rows int, pix []Color, pixW int) {
	for ry := 0; ry < rows; ry++ {
		topRow := (ry * 2) * pixW
		botRow := (ry*2 + 1) * pixW
		for rx := 0; rx < cols; rx++ {
			ti := topRow + rx
			bi := botRow + rx
			if bi >= len(pix) || ti >= len(pix) {
				continue
			}
			top, bot := pix[ti], pix[bi]
			b.Set(x+rx, y+ry, '▀', top, bot, 0)
		}
	}
}
