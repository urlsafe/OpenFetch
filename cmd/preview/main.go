// Command preview is a small development helper that renders 3D logo frames
// with the quadrant sub-pixel renderer. It is not installed with OpenFetch.
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"openfetch/internal/logo3d"
	"openfetch/internal/render"
	"openfetch/internal/theme"
)

func main() {
	mode := "openfetch"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	themeKey := "aurora"
	if len(os.Args) > 2 {
		themeKey = os.Args[2]
	}
	cols, rows := 70, 34
	if len(os.Args) > 3 {
		cols, _ = strconv.Atoi(os.Args[3])
	}
	if len(os.Args) > 4 {
		rows, _ = strconv.Atoi(os.Args[4])
	}
	t := 0.0
	if len(os.Args) > 5 {
		t, _ = strconv.ParseFloat(os.Args[5], 64)
	}
	th, ok := theme.Get(themeKey)
	if !ok {
		th, _ = theme.Get("aurora")
	}
	frames, delta := 1, 1.0
	strip := len(os.Args) > 7 && os.Args[7] == "strip"
	if strip {
		frames, _ = strconv.Atoi(os.Args[6])
		delta = 1.6
		if len(os.Args) > 8 {
			delta, _ = strconv.ParseFloat(os.Args[8], 64)
		}
	}
	pw, ph := cols*2, rows*2
	r := logo3d.New(th, pw, ph)
	buf := render.NewBuffer(cols*frames+(frames-1), rows, th.Bg)
	start := time.Now()
	for i := 0; i < frames; i++ {
		pix := r.Render(logo3d.Options{Mode: mode, Time: t + float64(i)*delta, Scale: 1, Fade: 1, Particles: true, SubX: 2})
		render.DrawQuadrants(buf, i*(cols+1), 0, cols, rows, pix, pw)
		if i > 0 {
			for yy := 0; yy < rows; yy++ {
				buf.Set(i*(cols+1)-1, yy, '│', th.Border, th.Bg, 0)
			}
		}
	}
	if frames > 1 {
		fmt.Fprintf(os.Stderr, "%d frames, %.2f ms/frame\n", frames, float64(time.Since(start).Microseconds())/1000.0/float64(frames))
	}
	os.Stdout.WriteString(render.Snapshot(buf, true))
}
