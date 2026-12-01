package screenshots

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxOCRBytes = 1 << 20
const maxWords = 4000

var ocrUnavailable = errors.New("OCR_UNAVAILABLE")
var ocrFailed = errors.New("OCR_FAILED")
var ocrLimit = errors.New("OCR_OUTPUT_LIMIT")

type Box struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type Word struct {
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence"`
	Box        Box     `json:"box"`
}

type Line struct {
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence"`
	Words      []Word  `json:"words"`
}

type OCR struct {
	Text       string  `json:"text"`
	Lines      []Line  `json:"lines"`
	Confidence float64 `json:"confidence"`
	Rotation   int     `json:"rotation"`
	DurationMS int64   `json:"durationMs"`
	PeakRSSKiB int64   `json:"peakRssKiB,omitempty"`
	Engine     string  `json:"engine"`
}

type cappedBuffer struct {
	data bytes.Buffer
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if len(p) > maxOCRBytes-b.data.Len() {
		return 0, ocrLimit
	}
	return b.data.Write(p)
}

func tess(ctx context.Context, img []byte, args ...string) (string, int64, error) {
	path, err := exec.LookPath("tesseract")
	if err != nil {
		return "", 0, ocrUnavailable
	}
	cmd := exec.CommandContext(ctx, path, append([]string{"stdin", "stdout", "--dpi", "150"}, args...)...)
	cmd.Env = []string{"LANG=C.UTF-8", "OMP_THREAD_LIMIT=1"}
	cmd.Stdin = bytes.NewReader(img)
	var out cappedBuffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	err = cmd.Run()
	rss := peakRSS(cmd.ProcessState)
	if ctx.Err() != nil {
		return "", rss, ctx.Err()
	}
	if errors.Is(err, ocrLimit) {
		return "", rss, ocrLimit
	}
	if err != nil {
		return "", rss, ocrFailed
	}
	if !utf8.Valid(out.data.Bytes()) || bytes.IndexByte(out.data.Bytes(), 0) >= 0 {
		return "", rss, ocrFailed
	}
	return out.data.String(), rss, nil
}

var rotationReport = regexp.MustCompile(`(?m)^Rotate: (0|90|180|270)\s*$`)
var orientationReport = regexp.MustCompile(`(?m)^Orientation confidence: ([0-9]+(?:\.[0-9]+)?)\s*$`)

func encode(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	return out.Bytes(), err
}

func rotate(src *image.Gray, angle int) *image.Gray {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if angle == 90 || angle == 270 {
		size = image.Rect(0, 0, h, w)
	}
	dst := image.NewGray(size)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := src.Pix[y*src.Stride+x]
			switch angle {
			case 90:
				dst.Pix[x*dst.Stride+h-1-y] = v
			case 180:
				dst.Pix[(h-1-y)*dst.Stride+w-1-x] = v
			case 270:
				dst.Pix[(w-1-x)*dst.Stride+y] = v
			}
		}
	}
	return dst
}

// recognize sends only metadata-free pixels to the local OCR subprocess.
func recognize(ctx context.Context, src image.Image) (OCR, string, error) {
	start := time.Now()
	prepared, err := prepare(ctx, src)
	if err != nil {
		return OCR{}, "", err
	}
	pixels, err := encode(prepared)
	if err != nil {
		return OCR{}, "", ocrFailed
	}
	angle := 0
	osd, osdRSS, osdErr := tess(ctx, pixels, "-l", "osd", "--psm", "0")
	if osdErr == nil {
		m, c := rotationReport.FindStringSubmatch(osd), orientationReport.FindStringSubmatch(osd)
		if len(m) == 2 && len(c) == 2 {
			conf, _ := strconv.ParseFloat(c[1], 64)
			if conf >= 5 {
				angle, _ = strconv.Atoi(m[1])
			}
		}
	}
	if angle != 0 {
		prepared = rotate(prepared, angle)
		pixels, err = encode(prepared)
		if err != nil {
			return OCR{}, "", ocrFailed
		}
	}
	raw, rss, err := tess(ctx, pixels, "-l", "eng", "--psm", "3", "tsv")
	if err != nil {
		return OCR{}, "", err
	}
	parsed, err := parseTSV(raw, prepared.Rect.Dx(), prepared.Rect.Dy(), angle)
	if err != nil {
		return OCR{}, "", err
	}
	if parsed.Confidence < 72 || len(parsed.Lines) < 2 {
		// Tesseract's Sauvola threshold can recover uneven, low-quality text.
		// Keep the better readable pass and preserve its raw output.
		alt, altRSS, altErr := tess(ctx, pixels, "-l", "eng", "--psm", "6", "-c", "thresholding_method=2", "tsv")
		rss = max(rss, altRSS)
		if altErr == nil {
			other, e := parseTSV(alt, prepared.Rect.Dx(), prepared.Rect.Dy(), angle)
			if e == nil && recognitionQuality(other) > recognitionQuality(parsed) {
				raw, parsed = alt, other
			}
		}
	}
	if ctx.Err() != nil {
		return OCR{}, "", ctx.Err()
	}
	parsed.DurationMS = time.Since(start).Milliseconds()
	parsed.PeakRSSKiB = max(rss, osdRSS)
	return parsed, raw, nil
}

func recognitionQuality(o OCR) float64 {
	return float64(len(strings.Fields(o.Text))) * o.Confidence
}

func sourceBox(x, y, w, h float64, angle int) Box {
	switch angle {
	case 90:
		return Box{y, 1 - x - w, h, w}
	case 180:
		return Box{1 - x - w, 1 - y - h, w, h}
	case 270:
		return Box{1 - y - h, x, h, w}
	default:
		return Box{x, y, w, h}
	}
}

func parseTSV(raw string, width, height, angle int) (OCR, error) {
	o := OCR{Lines: []Line{}, Rotation: angle, Engine: "tesseract/eng"}
	var total float64
	words := 0
	last := ""
	for i, row := range strings.Split(raw, "\n") {
		if i == 0 || row == "" {
			continue
		}
		fields := strings.SplitN(strings.TrimSuffix(row, "\r"), "\t", 12)
		if len(fields) != 12 || fields[0] != "5" {
			continue
		}
		content := strings.TrimSpace(fields[11])
		if content == "" {
			continue
		}
		var n [4]int
		valid := true
		for i := range n {
			var err error
			n[i], err = strconv.Atoi(fields[i+6])
			valid = valid && err == nil && n[i] >= 0
		}
		conf, err := strconv.ParseFloat(fields[10], 64)
		if !valid || err != nil || math.IsNaN(conf) || conf < 0 || conf > 100 || n[2] < 1 || n[3] < 1 ||
			n[0] >= width || n[1] >= height || n[2] > width-n[0] || n[3] > height-n[1] {
			continue
		}
		if words >= maxWords || len(content) > 1000 {
			return OCR{}, ocrLimit
		}
		key := strings.Join(fields[1:5], "/")
		if key != last || len(o.Lines) == 0 {
			o.Lines = append(o.Lines, Line{})
			last = key
		}
		line := &o.Lines[len(o.Lines)-1]
		if line.Text != "" {
			line.Text += " "
		}
		line.Text += content
		line.Confidence += conf
		line.Words = append(line.Words, Word{content, conf, sourceBox(float64(n[0])/float64(width), float64(n[1])/float64(height), float64(n[2])/float64(width), float64(n[3])/float64(height), angle)})
		total += conf
		words++
	}
	var lines []string
	for i := range o.Lines {
		line := &o.Lines[i]
		line.Confidence /= float64(len(line.Words))
		lines = append(lines, line.Text)
	}
	if words > 0 {
		o.Confidence = total / float64(words)
	}
	o.Text = strings.Join(lines, "\n")
	return o, nil
}
