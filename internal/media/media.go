// Package media probes, decodes and plays photos and videos for OpenFetch.
// Decoding is delegated to ffmpeg/ffprobe so virtually any format works.
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MaxDecodeSide is the longest side of decoded media frames (in pixels).
// Terminal rendering never needs more than ~100x60 pixels, and the 3D cube
// samples the same frames as a texture.
const MaxDecodeSide = 256

// Frame is a decoded RGB24 image, row-major from top-left.
type Frame struct {
	W, H int
	RGB  []byte
}

// Meta describes a media file.
type Meta struct {
	Path      string
	Name      string
	Ext       string
	Format    string
	Codec     string
	Width     int
	Height    int
	FileSize  int64
	Duration  float64 // seconds; 0 for still images
	FPS       float64
	Animated  bool
	IsVideo   bool // true when it should be streamed/played (videos and animated images)
	HasFFmpeg bool
}

var photoExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".bmp": true,
	".tif": true, ".tiff": true, ".avif": true, ".heic": true, ".heif": true,
	".jxl": true, ".qoi": true, ".ppm": true, ".pgm": true, ".pbm": true,
	".tga": true, ".ico": true, ".jp2": true, ".jfif": true,
}

var videoExts = map[string]bool{
	".mp4": true, ".m4v": true, ".webm": true, ".mkv": true, ".mov": true,
	".avi": true, ".flv": true, ".wmv": true, ".mpg": true, ".mpeg": true,
	".ts": true, ".mts": true, ".m2ts": true, ".3gp": true, ".ogv": true,
	".vob": true, ".mxf": true,
}

// ffmpegPaths locates ffmpeg and ffprobe.
func ffmpegPaths() (ffmpeg, ffprobe string) {
	ffmpeg, _ = exec.LookPath("ffmpeg")
	ffprobe, _ = exec.LookPath("ffprobe")
	return
}

// FFmpegAvailable reports whether ffmpeg is installed.
func FFmpegAvailable() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}

type probeOutput struct {
	Streams []struct {
		CodecName    string `json:"codec_name"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		AvgFrameRate string `json:"avg_frame_rate"`
		RFrameRate   string `json:"r_frame_rate"`
		NbFrames     string `json:"nb_frames"`
		Tags         struct {
			Rotate string `json:"rotate"`
		} `json:"tags"`
		SideDataList []struct {
			Rotation float64 `json:"rotation"`
		} `json:"side_data_list"`
	} `json:"streams"`
	Format struct {
		Duration   string `json:"duration"`
		FormatName string `json:"format_name"`
		Size       string `json:"size"`
	} `json:"format"`
}

// Probe inspects a media file and returns its metadata.
func Probe(path string) (Meta, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Meta{}, fmt.Errorf("file not found: %s", path)
	}
	if st.IsDir() {
		return Meta{}, fmt.Errorf("%s is a directory, not a media file", filepath.Base(path))
	}
	if st.Size() == 0 {
		return Meta{}, fmt.Errorf("file is empty")
	}
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	ext := strings.ToLower(filepath.Ext(path))
	meta := Meta{
		Path:     path,
		Name:     filepath.Base(path),
		Ext:      ext,
		FileSize: st.Size(),
		Format:   formatLabel(ext),
	}

	ffmpeg, ffprobe := ffmpegPaths()
	meta.HasFFmpeg = ffmpeg != ""

	if ffprobe == "" {
		// Fallback: still images only, using Go's standard decoders.
		if videoExts[ext] {
			return Meta{}, errors.New("ffmpeg is required for video playback")
		}
		m, err := probeFallbackImage(path)
		if err != nil {
			return Meta{}, errors.New("ffprobe not found; only PNG/JPEG/GIF images can be loaded")
		}
		m.Path, m.Name, m.Ext, m.Format, m.FileSize = meta.Path, meta.Name, meta.Ext, meta.Format, meta.FileSize
		return m, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "format=duration,format_name,size:stream=codec_name,width,height,avg_frame_rate,r_frame_rate,nb_frames:stream_tags=rotate:stream_side_data=rotation",
		"-of", "json", path)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return Meta{}, errors.New("timed out while probing media")
		}
		return Meta{}, fmt.Errorf("unrecognised or unsupported media file")
	}
	var po probeOutput
	if err := json.Unmarshal(stdout.Bytes(), &po); err != nil || len(po.Streams) == 0 {
		return Meta{}, errors.New("no image or video stream found")
	}
	s := po.Streams[0]
	w, h := s.Width, s.Height
	if w <= 0 || h <= 0 {
		return Meta{}, errors.New("media has no usable video stream")
	}
	// Honour rotation metadata so portrait phone footage is displayed upright.
	rot := 0.0
	for _, sd := range s.SideDataList {
		if sd.Rotation != 0 {
			rot = sd.Rotation
		}
	}
	if rot == 0 && s.Tags.Rotate != "" {
		if v, err := strconv.ParseFloat(s.Tags.Rotate, 64); err == nil {
			rot = v
		}
	}
	if int(math.Abs(math.Round(rot)))%180 == 90 {
		w, h = h, w
	}
	meta.Width, meta.Height = w, h
	meta.Codec = s.CodecName
	if s.CodecName != "" {
		meta.Format = codecLabel(ext, s.CodecName)
	}
	meta.FPS = parseRate(s.AvgFrameRate)
	if meta.FPS <= 0 {
		meta.FPS = parseRate(s.RFrameRate)
	}
	if d, err := strconv.ParseFloat(po.Format.Duration, 64); err == nil && d > 0 {
		meta.Duration = d
	}
	nf, _ := strconv.Atoi(s.NbFrames)

	isGIF := ext == ".gif"
	isAnimatedWebp := ext == ".webp" && (nf > 1 || meta.Duration > 0.12)
	isAPNG := ext == ".apng" || (ext == ".png" && nf > 1)
	meta.Animated = isGIF || isAnimatedWebp || isAPNG
	if ext == ".apng" {
		meta.Format = "APNG"
	}
	switch {
	case videoExts[ext]:
		meta.IsVideo = true
	case meta.Animated:
		meta.IsVideo = true
	case photoExts[ext]:
		meta.IsVideo = false
	default:
		// Unknown extension: decide from duration / frame count.
		meta.IsVideo = meta.Duration > 0.12 || nf > 1
		if !meta.IsVideo {
			meta.Animated = false
		}
	}
	if !meta.IsVideo {
		meta.Duration = 0
	}
	return meta, nil
}

func parseRate(s string) float64 {
	if s == "" || s == "0/0" {
		return 0
	}
	parts := strings.SplitN(s, "/", 2)
	num, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return 0
	}
	if len(parts) == 1 {
		return num
	}
	den, err := strconv.ParseFloat(parts[1], 64)
	if err != nil || den == 0 {
		return 0
	}
	return num / den
}

func formatLabel(ext string) string {
	switch ext {
	case ".jpg", ".jpeg", ".jfif":
		return "JPEG"
	case ".png":
		return "PNG"
	case ".webp":
		return "WebP"
	case ".bmp":
		return "BMP"
	case ".tif", ".tiff":
		return "TIFF"
	case ".gif":
		return "GIF"
	case ".avif":
		return "AVIF"
	case ".heic", ".heif":
		return "HEIF"
	case ".mp4", ".m4v":
		return "MP4"
	case ".webm":
		return "WebM"
	case ".mkv":
		return "MKV"
	case ".mov":
		return "MOV"
	case ".avi":
		return "AVI"
	case ".apng":
		return "APNG"
	}
	if len(ext) > 1 {
		return strings.ToUpper(ext[1:])
	}
	return "MEDIA"
}

func codecLabel(ext, codec string) string {
	// Prefer familiar container names, but fill in nicer labels when the
	// extension is missing or generic.
	label := formatLabel(ext)
	if label == "MEDIA" || ext == "" {
		switch codec {
		case "mjpeg", "jpeg2000":
			return "JPEG"
		case "png":
			return "PNG"
		case "webp":
			return "WebP"
		case "gif":
			return "GIF"
		case "h264":
			return "H.264"
		case "hevc":
			return "H.265"
		case "vp9":
			return "VP9"
		case "av1":
			return "AV1"
		}
	}
	return label
}

// TargetSize returns the decode size used for a media source: the longest side
// (in display orientation) is capped at maxSide.
func TargetSize(w, h, maxSide int) (int, int) {
	if w <= 0 || h <= 0 {
		return maxSide, maxSide
	}
	if w >= h {
		tw := maxSide
		th := int(math.Round(float64(h) * float64(maxSide) / float64(w)))
		if th < 1 {
			th = 1
		}
		return tw, th
	}
	th := maxSide
	tw := int(math.Round(float64(w) * float64(maxSide) / float64(h)))
	if tw < 1 {
		tw = 1
	}
	return tw, th
}

// DecodeLimiter is used when spawning one-shot ffmpeg processes.
func runFFmpeg(ctx context.Context, ffmpeg string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// Do not let ffmpeg consume the TUI's stdin.
	cmd.Stdin = nil
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, errors.New("ffmpeg timed out")
		}
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndex(msg, "\n"); i >= 0 {
			msg = msg[i+1:]
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("ffmpeg: %s", msg)
	}
	return stdout.Bytes(), nil
}

// DecodeImage decodes the first frame of an image into a Frame. ffmpeg is used
// when available (supporting WebP, AVIF, HEIC, ...), with a pure-Go fallback.
func DecodeImage(meta Meta) (*Frame, error) {
	ffmpeg, _ := ffmpegPaths()
	if ffmpeg == "" {
		return decodeImageFallback(meta.Path)
	}
	tw, th := TargetSize(meta.Width, meta.Height, MaxDecodeSide)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-i", meta.Path,
		"-frames:v", "1", "-vf", fmt.Sprintf("scale=%d:%d:flags=lanczos", tw, th),
		"-f", "rawvideo", "-pix_fmt", "rgb24", "-",
	}
	raw, err := runFFmpeg(ctx, ffmpeg, args...)
	if err != nil {
		// Fall back to Go decoding for common formats if ffmpeg failed.
		if fr, ferr := decodeImageFallback(meta.Path); ferr == nil {
			return fr, nil
		}
		return nil, err
	}
	want := tw * th * 3
	if len(raw) < want {
		return nil, errors.New("decoder returned an incomplete image")
	}
	return &Frame{W: tw, H: th, RGB: raw[:want]}, nil
}

func probeFallbackImage(path string) (Meta, error) {
	f, err := os.Open(path)
	if err != nil {
		return Meta{}, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return Meta{}, err
	}
	return Meta{Width: cfg.Width, Height: cfg.Height, HasFFmpeg: false}, nil
}

func decodeImageFallback(path string) (*Frame, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("cannot decode image: %v", err)
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, errors.New("image has no pixels")
	}
	tw, th := TargetSize(sw, sh, MaxDecodeSide)
	rgb := make([]byte, tw*th*3)
	for y := 0; y < th; y++ {
		sy := b.Min.Y + int((float64(y)+0.5)*float64(sh)/float64(th))
		if sy >= b.Max.Y {
			sy = b.Max.Y - 1
		}
		for x := 0; x < tw; x++ {
			sx := b.Min.X + int((float64(x)+0.5)*float64(sw)/float64(tw))
			if sx >= b.Max.X {
				sx = b.Max.X - 1
			}
			r, g, bl, a := img.At(sx, sy).RGBA()
			// image.Image returns alpha-premultiplied values: composite on the
			// dark panel colour when the source has transparency.
			if a < 0xffff {
				inv := 0xffff - a
				r += (0x0b * 257 * inv) / 0xffff
				g += (0x12 * 257 * inv) / 0xffff
				bl += (0x22 * 257 * inv) / 0xffff
			}
			o := (y*tw + x) * 3
			rgb[o] = uint8(r >> 8)
			rgb[o+1] = uint8(g >> 8)
			rgb[o+2] = uint8(bl >> 8)
		}
	}
	return &Frame{W: tw, H: th, RGB: rgb}, nil
}

// Sampler returns a bilinear texture sampler that fits the frame inside the
// unit square, preserving aspect ratio. inset shrinks the image inside the
// face (0.075 leaves room for the HoloCube's neon frame). The returned
// function is assignable to logo3d.MediaSampler.
func (f *Frame) Sampler(inset float64) func(u, v float64) (float64, float64, float64, bool) {
	if f == nil || f.W <= 0 || f.H <= 0 || len(f.RGB) < f.W*f.H*3 {
		return nil
	}
	w, h := f.W, f.H
	rgb := f.RGB
	scale := 1.0 - 2*inset
	// Media rectangle inside the face.
	var dw, dh, x0, y0 float64
	if w >= h {
		dw = scale
		dh = scale * float64(h) / float64(w)
		x0 = inset
		y0 = (1 - dh) / 2
	} else {
		dh = scale
		dw = scale * float64(w) / float64(h)
		y0 = inset
		x0 = (1 - dw) / 2
	}
	return func(u, v float64) (float64, float64, float64, bool) {
		uu := (u - x0) / dw
		vv := (v - y0) / dh
		if uu < 0 || uu >= 1 || vv < 0 || vv >= 1 {
			return 0, 0, 0, false
		}
		x := uu*float64(w) - 0.5
		y := vv*float64(h) - 0.5
		x0i := int(math.Floor(x))
		y0i := int(math.Floor(y))
		fx := x - float64(x0i)
		fy := y - float64(y0i)
		x1i, y1i := x0i+1, y0i+1
		if x0i < 0 {
			x0i = 0
		}
		if y0i < 0 {
			y0i = 0
		}
		if x1i >= w {
			x1i = w - 1
		}
		if y1i >= h {
			y1i = h - 1
		}
		if x0i >= w {
			x0i = w - 1
		}
		if y0i >= h {
			y0i = h - 1
		}
		i00 := (y0i*w + x0i) * 3
		i10 := (y0i*w + x1i) * 3
		i01 := (y1i*w + x0i) * 3
		i11 := (y1i*w + x1i) * 3
		w00 := (1 - fx) * (1 - fy)
		w10 := fx * (1 - fy)
		w01 := (1 - fx) * fy
		w11 := fx * fy
		r := (float64(rgb[i00])*w00 + float64(rgb[i10])*w10 + float64(rgb[i01])*w01 + float64(rgb[i11])*w11) / 255
		g := (float64(rgb[i00+1])*w00 + float64(rgb[i10+1])*w10 + float64(rgb[i01+1])*w01 + float64(rgb[i11+1])*w11) / 255
		b := (float64(rgb[i00+2])*w00 + float64(rgb[i10+2])*w10 + float64(rgb[i01+2])*w01 + float64(rgb[i11+2])*w11) / 255
		return r, g, b, true
	}
}

// HumanSize formats a byte count using binary units.
func HumanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit && exp < 4; v /= unit {
		div *= unit
		exp++
	}
	units := "KMGTPE"
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), units[exp])
}
