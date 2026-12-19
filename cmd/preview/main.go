// Command preview is a small development helper that renders a single 3D
// frame (or a strip of frames) to stdout. It is not installed with OpenFetch.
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
	cols, rows := 70, 36
	if len(os.Args) > 3 {
		cols, _ = strconv.Atoi(os.Args[3])
	}
	if len(os.Args) > 4 {
		rows, _ = strconv.Atoi(os.Args[4])
	}
	t, _ := strconv.ParseFloat("0.0", 64)
	if len(os.Args) > 5 {
		t, _ = strconv.ParseFloat(os.Args[5], 64)
	}
	th, ok := theme.Get(themeKey)
	if !ok {
		th, _ = theme.Get("aurora")
	}
	r := logo3d.New(th, cols, rows*2)
	start := time.Now()
	iters := 1
	if len(os.Args) > 6 {
		iters, _ = strconv.Atoi(os.Args[6])
	}
	var pix []render.Color
	for i := 0; i < iters; i++ {
		pix = r.Render(logo3d.Options{Mode: mode, Time: t + float64(i)/30.0, Scale: 1, Fade: 1, Particles: true})
	}
	if iters > 1 && len(os.Args) <= 7 {
		fmt.Fprintf(os.Stderr, "%d frames in %v (%.2f ms/frame)\n", iters, time.Since(start), float64(time.Since(start).Microseconds())/1000.0/float64(iters))
	}
	buf := render.NewBuffer(cols, rows, th.Bg)
	if len(os.Args) > 7 && os.Args[7] == "strip" {
		n, _ := strconv.Atoi(os.Args[6])
		delta := 0.8
		if len(os.Args) > 8 {
			delta, _ = strconv.ParseFloat(os.Args[8], 64)
		}
		buf = render.NewBuffer(cols*n, rows, th.Bg)
		for i := 0; i < n; i++ {
			p := r.Render(logo3d.Options{Mode: mode, Time: t + float64(i)*delta, Scale: 1, Fade: 1, Particles: true})
			render.DrawHalfBlocks(buf, i*cols, 0, cols, rows, p, cols)
			if i > 0 {
				for yy := 0; yy < rows; yy++ {
					buf.Set(i*cols, yy, '│', th.Border, th.Bg, 0)
				}
			}
		}
	} else {
		render.DrawHalfBlocks(buf, 0, 0, cols, rows, pix, cols)
	}
	os.Stdout.WriteString(render.Snapshot(buf, true))
}
