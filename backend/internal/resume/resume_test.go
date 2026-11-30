package resume

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestWordProfileReview(t *testing.T) {
	data, err := os.ReadFile("testdata/resume.docx")
	if err != nil {
		t.Fatal(err)
	}
	if mime, err := documentType(data, "resume.docx"); err != nil || mime != docx {
		t.Fatalf("%v %s", err, mime)
	}
	sources, err := extractWord(data)
	if err != nil {
		t.Fatal(err)
	}
	p := infer(sources, "docx", time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	p.Revision = 1
	if p.ExperienceMonths != 17 || len(p.Warnings) == 0 {
		t.Fatalf("unexpected date handling: %d, %v", p.ExperienceMonths, p.Warnings)
	}
	var explicit, inferred, project bool
	for _, c := range p.Claims {
		if c.Evidence == nil || c.Evidence.Paragraph <= 0 {
			t.Fatal("missing paragraph evidence")
		}
		if c.Canonical == "Go" {
			explicit = explicit || c.Origin == "explicit"
			inferred = inferred || c.Origin == "inferred"
		}
		if c.Section == "projects" && len(c.RelatedSkills) == 2 {
			project = true
		}
	}
	if !explicit || !inferred || !project {
		t.Fatal("skill normalization or project evidence missing")
	}
	payload, _ := json.Marshal(privatePreview(p))
	for _, sensitive := range []string{"candidate@", "Fictional Example", "PostgreSQL", "2020"} {
		if strings.Contains(string(payload), sensitive) {
			t.Fatal("private data in preview")
		}
	}
	zero := 0
	updated, err := applyReview(p, Review{Revision: 1, Edits: []Edit{{Index: &zero, Section: "name", Value: "Reviewed Candidate"}, {Section: "languages", Value: "English"}}})
	if err != nil || updated.Revision != 2 || !updated.Reviewed || updated.Claims[0].Evidence == nil || updated.Claims[0].Origin != "user" || p.Claims[0].Value == updated.Claims[0].Value {
		t.Fatalf("review failed: %v", err)
	}
	if _, err = applyReview(updated, Review{Revision: 1}); !errors.Is(err, stale) {
		t.Fatalf("expected revision conflict, got %v", err)
	}
}

func TestDocumentValidation(t *testing.T) {
	for _, fixture := range []struct {
		name string
		data []byte
		want error
	}{
		{"fake.pdf", []byte("Hello"), unsupported},
		{"broken.pdf", []byte("%PDF-1.7"), malformed},
		{"broken.docx", []byte("PK\x03\x04"), malformed},
		{"encrypted.docx", []byte{0xd0, 0xcf, 0x11, 0xe0}, encrypted},
	} {
		if _, err := documentType(fixture.data, fixture.name); !errors.Is(err, fixture.want) {
			t.Errorf("%s: got %v", fixture.name, err)
		}
	}
	if name := cleanName(`../../private\evil<script>.pdf`, pdf); name != "evilscript.pdf" {
		t.Fatalf("unexpected name: %s", name)
	}
}

func TestPDFExtraction(t *testing.T) {
	if _, err := exec.LookPath("pdfinfo"); err != nil {
		t.Skip("Poppler is unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sources, ocr, err := extractPDF(ctx, "testdata/resume.pdf")
	if err != nil || ocr || len(sources) < 3 || sources[0].Page != 1 {
		t.Fatalf("text extraction: %v, OCR %t", err, ocr)
	}
	if _, err = pdfInfo(ctx, "testdata/encrypted.pdf"); !errors.Is(err, encrypted) {
		t.Fatalf("encrypted PDF: %v", err)
	}
}

func TestScannedPDFOCR(t *testing.T) {
	if _, err := exec.LookPath("tesseract"); err != nil {
		t.Skip("Tesseract is unavailable; scanned fixture is exercised in Docker")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sources, ocr, err := extractPDF(ctx, "testdata/scanned.pdf")
	if err != nil || !ocr || len(sources) < 3 {
		t.Fatalf("OCR: %v, %t, %d", err, ocr, len(sources))
	}
}

func TestCancellationAndMissingSections(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := tool(ctx, "sh", "-c", "exit 0"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	p := infer([]Source{{Paragraph: 1, Text: "Synthetic Candidate"}}, "docx", time.Now())
	if len(p.Claims) != 1 || p.Claims[0].Section != "name" || p.ExperienceMonths != 0 {
		t.Fatal("missing sections were populated")
	}
}
