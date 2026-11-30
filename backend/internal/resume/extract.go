package resume

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

const (
	pdf      = "application/pdf"
	docx     = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	maxText  = 512 << 10
	maxPages = 15
)

var malformed = errors.New("MALFORMED_DOCUMENT")
var encrypted = errors.New("ENCRYPTED_DOCUMENT")
var unsupported = errors.New("UNSUPPORTED_DOCUMENT")
var lowQuality = errors.New("LOW_EXTRACTION_QUALITY")
var unavailable = errors.New("EXTRACTOR_UNAVAILABLE")

type Source struct {
	Page      int    `json:"page,omitempty"`
	Paragraph int    `json:"paragraph"`
	Text      string `json:"text"`
}

func documentType(data []byte, name string) (string, error) {
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")) && strings.EqualFold(filepath.Ext(name), ".pdf"):
		if !bytes.Contains(data[max(0, len(data)-2048):], []byte("%%EOF")) {
			return "", malformed
		}
		return pdf, nil
	case bytes.HasPrefix(data, []byte("PK\x03\x04")) && strings.EqualFold(filepath.Ext(name), ".docx"):
		if _, err := wordXML(data); err != nil {
			return "", err
		}
		return docx, nil
	case bytes.HasPrefix(data, []byte{0xd0, 0xcf, 0x11, 0xe0}) && strings.EqualFold(filepath.Ext(name), ".docx"):
		return "", encrypted
	default:
		return "", unsupported
	}
}

func wordXML(data []byte) ([]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) > 256 {
		return nil, malformed
	}
	var main *zip.File
	var manifest bool
	for _, f := range z.File {
		switch f.Name {
		case "[Content_Types].xml":
			manifest = true
		case "word/document.xml":
			if main != nil || f.UncompressedSize64 > maxText {
				return nil, malformed
			}
			main = f
		}
	}
	if !manifest || main == nil {
		return nil, malformed
	}
	r, err := main.Open()
	if err != nil {
		return nil, malformed
	}
	defer r.Close()
	raw, err := io.ReadAll(io.LimitReader(r, maxText+1))
	if err != nil || len(raw) > maxText {
		return nil, malformed
	}
	return raw, nil
}

func extractWord(data []byte) ([]Source, error) {
	raw, err := wordXML(data)
	if err != nil {
		return nil, err
	}
	d := xml.NewDecoder(bytes.NewReader(raw))
	var result []Source
	var text strings.Builder
	var paragraph int
	var inText, validRoot bool
	depth := 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, malformed
		}
		switch t := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				if validRoot || t.Name.Local != "document" || (t.Name.Space != "http://schemas.openxmlformats.org/wordprocessingml/2006/main" && t.Name.Space != "http://purl.oclc.org/ooxml/wordprocessingml/main") {
					return nil, malformed
				}
				validRoot = true
			}
			depth++
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab", "br":
				text.WriteByte(' ')
			}
		case xml.CharData:
			if inText {
				text.Write(t)
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				paragraph++
				if line := strings.TrimSpace(text.String()); line != "" {
					result = append(result, Source{Paragraph: paragraph, Text: line})
				}
				text.Reset()
			}
		}
	}
	if !validRoot {
		return nil, malformed
	}
	return result, nil
}

type cappedOutput struct{ bytes.Buffer }

func (w *cappedOutput) Write(p []byte) (int, error) {
	if w.Len()+len(p) > maxText {
		return 0, lowQuality
	}
	return w.Buffer.Write(p)
}

func tool(ctx context.Context, name string, args ...string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", unavailable
	}
	var out, diagnostic cappedOutput
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = []string{"LC_ALL=C", "OMP_THREAD_LIMIT=1"}
	cmd.Stdout = &out
	cmd.Stderr = &diagnostic
	if err = cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, lowQuality) {
			return "", lowQuality
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && (name == "pdftotext" || name == "pdfinfo") &&
			(exit.ExitCode() == 3 || strings.Contains(strings.ToLower(diagnostic.String()), "incorrect password")) {
			return "", encrypted
		}
		return "", malformed
	}
	return out.String(), nil
}

func pdfInfo(ctx context.Context, path string) (int, error) {
	info, err := tool(ctx, "pdfinfo", path)
	if err != nil {
		return 0, err
	}
	pages := 0
	for _, line := range strings.Split(info, "\n") {
		key, value, _ := strings.Cut(line, ":")
		switch key {
		case "Encrypted":
			if strings.HasPrefix(strings.TrimSpace(value), "yes") {
				return 0, encrypted
			}
		case "Pages":
			pages, _ = strconv.Atoi(strings.TrimSpace(value))
		}
	}
	if pages < 1 || pages > maxPages {
		return 0, unsupported
	}
	return pages, nil
}

func extractPDF(ctx context.Context, path string) ([]Source, bool, error) {
	pages, err := pdfInfo(ctx, path)
	if err != nil {
		return nil, false, err
	}
	raw, err := tool(ctx, "pdftotext", "-layout", "-enc", "UTF-8", path, "-")
	if err != nil {
		return nil, false, err
	}
	texts := strings.Split(raw, "\f")
	var sources []Source
	ocr := false
	total := 0
	dir, err := os.MkdirTemp("", "careerpilot-ocr-")
	if err != nil {
		return nil, false, unavailable
	}
	defer os.RemoveAll(dir)
	for page := 1; page <= pages; page++ {
		var pageText string
		if page <= len(texts) {
			pageText = texts[page-1]
		}
		if letterCount(pageText) < 15 {
			prefix := filepath.Join(dir, "page")
			if _, err := tool(ctx, "pdftoppm", "-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-scale-to", "1800", "-singlefile", "-gray", "-png", path, prefix); err != nil {
				return nil, false, err
			}
			pageText, err = tool(ctx, "tesseract", prefix+".png", "stdout", "-l", "eng")
			if err != nil {
				return nil, false, err
			}
			ocr = true
		}
		total += len(pageText)
		if total > maxText {
			return nil, false, lowQuality
		}
		for i, line := range strings.Split(pageText, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				sources = append(sources, Source{Page: page, Paragraph: i + 1, Text: line})
			}
		}
	}
	return sources, ocr, nil
}

func letterCount(text string) int {
	n := 0
	for _, c := range text {
		if unicode.IsLetter(c) {
			n++
		}
	}
	return n
}
