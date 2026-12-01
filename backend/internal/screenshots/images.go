// Package screenshots implements the local recruitment screenshot workspace.
package screenshots

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"net/http"
	"strconv"
)

const maxPixels = 8_000_000

var invalidImage = errors.New("INVALID_IMAGE")
var imageTooLarge = errors.New("IMAGE_DIMENSIONS_EXCEEDED")
var fileTooLarge = errors.New("FILE_TOO_LARGE")
var unsupported = errors.New("UNSUPPORTED_IMAGE")
var busy = errors.New("SCREENSHOT_BUSY")

type Limits struct {
	MaxBytes     int64 `json:"maxBytes"`
	MaxDimension int   `json:"maxDimension"`
	MaxPixels    int   `json:"maxPixels"`
}

func inspect(data []byte, l Limits) (image.Config, string, error) {
	var cfg image.Config
	if int64(len(data)) > l.MaxBytes {
		return cfg, "", fileTooLarge
	}
	mime := http.DetectContentType(data)
	if mime != "image/png" && mime != "image/jpeg" {
		return cfg, "", unsupported
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || mime != "image/"+format || cfg.Width < 1 || cfg.Height < 1 {
		return cfg, "", invalidImage
	}
	if cfg.Width > l.MaxDimension || cfg.Height > l.MaxDimension || int64(cfg.Width)*int64(cfg.Height) > int64(l.MaxPixels) {
		return cfg, "", imageTooLarge
	}
	// Decode once before persisting, so headers alone cannot validate truncated bodies.
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
		return cfg, "", invalidImage
	}
	return cfg, mime, nil
}

func resized(bounds image.Rectangle, maxSide int, upscale bool) (int, int) {
	w, h := bounds.Dx(), bounds.Dy()
	scale := float64(maxSide) / float64(max(w, h))
	if upscale && w < 950 {
		scale = min(scale, min(2, 950/float64(w)))
	} else {
		scale = min(scale, 1)
	}
	return max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))
}

// composite samples a source pixel over a white background without retaining metadata.
func composite(img image.Image, x, y int) color.RGBA {
	r, g, b, a := img.At(x, y).RGBA()
	back := uint32(65535) - a
	return color.RGBA{uint8((r + back) >> 8), uint8((g + back) >> 8), uint8((b + back) >> 8), 255}
}

func preview(ctx context.Context, src image.Image) ([]byte, error) {
	b := src.Bounds()
	w, h := resized(b, 1600, false)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for x := 0; x < w; x++ {
			dst.SetRGBA(x, y, composite(src, b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
		}
	}
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, dst)
	return out.Bytes(), err
}

// prepare normalizes contrast using clipped histogram tails. Dark backgrounds
// are inverted before recognition. A selective median removes isolated specks.
func prepare(ctx context.Context, src image.Image) (*image.Gray, error) {
	b := src.Bounds()
	w, h := resized(b, 2000, true)
	dst := image.NewGray(image.Rect(0, 0, w, h))
	var histogram [256]int
	for y := 0; y < h; y++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for x := 0; x < w; x++ {
			c := composite(src, b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h)
			v := color.GrayModel.Convert(c).(color.Gray).Y
			dst.Pix[y*w+x] = v
			histogram[v]++
		}
	}
	quantile := func(target int) int {
		for value, n := range histogram {
			target -= n
			if target < 0 {
				return value
			}
		}
		return 255
	}
	lo, hi := quantile(w*h/200), quantile(w*h-w*h/200-1)
	dark := quantile(w*h/2) < 115
	if hi-lo < 24 {
		lo, hi = 0, 255
	}
	for i, v := range dst.Pix {
		n := max(0, min(255, (int(v)-lo)*255/(hi-lo)))
		if dark {
			n = 255 - n
		}
		dst.Pix[i] = byte(n)
	}
	// Touch only strong isolated outliers. A full blur can erase punctuation.
	original := bytes.Clone(dst.Pix)
	for y := 1; y < h-1; y++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for x := 1; x < w-1; x++ {
			i := y*w + x
			low := min(original[i-1], original[i+1], original[i-w], original[i+w])
			high := max(original[i-1], original[i+1], original[i-w], original[i+w])
			if high-low < 20 && (int(original[i])+110 < int(low) || int(original[i]) > int(high)+110) {
				dst.Pix[i] = (low + byte((int(high)-int(low))/2))
			}
		}
	}
	return dst, nil
}

func envNumber(raw string, fallback, low, high int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < low || value > high {
		return 0, errors.New("invalid screenshot limit configuration")
	}
	return value, nil
}
