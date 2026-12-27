// Package files owns protected uploads, downloads and readable source material.
package files

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // Register JPEG decoding.
	_ "image/png"  // Register PNG decoding.
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	_ "golang.org/x/image/webp" // Register WebP decoding.

	"github.com/woodleighschool/woodquill/internal/fault"
)

const (
	MaxBytes = 4 << 20
	MaxText  = 80000
)

// Document is the readable representation shown in the library. Images are
// supplied directly. PDF text includes page markers, never inferred OCR.
type Document struct {
	Kind    string
	Content string
	Warning string
}

func Inspect(filename string, data []byte) (Document, error) {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".md", ".markdown", ".txt":
		if len(data) > MaxText || !utf8.Valid(data) || bytes.ContainsRune(data, 0) {
			return Document{}, fmt.Errorf("%w: use a UTF-8 text or Markdown file up to 80 KB", fault.ErrInvalidInput)
		}
		text := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
		if text == "" {
			return Document{}, fmt.Errorf("%w: this file contains no text", fault.ErrInvalidInput)
		}
		return Document{Kind: "markdown", Content: text}, nil
	case ".pdf":
		return readPDF(data)
	default:
		if _, err := ImageType(data); err != nil {
			return Document{}, err
		}
		return Document{Kind: "image"}, nil
	}
}

func ImageType(data []byte) (string, error) {
	if len(data) == 0 || len(data) > MaxBytes {
		return "", fmt.Errorf("%w: choose an image up to 4 MB", fault.ErrInvalidInput)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return "", fmt.Errorf("%w: choose a PNG, JPEG or WebP image", fault.ErrInvalidInput)
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 12500000 {
		return "", fmt.Errorf("%w: images must be at most 12.5 megapixels and 4096 pixels on each side", fault.ErrInvalidInput)
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return "", fmt.Errorf("%w: the image is incomplete or damaged", fault.ErrInvalidInput)
	}
	return "image/" + format, nil
}

//nolint:nonamedreturns // Convert a parser panic into a validation error.
func readPDF(data []byte) (doc Document, err error) {
	// The PDF reader can panic on malformed cross-references.
	defer func() {
		if recover() != nil {
			doc = Document{}
			err = fmt.Errorf("%w: this PDF could not be read", fault.ErrInvalidInput)
		}
	}()
	if http.DetectContentType(data) != "application/pdf" {
		return Document{}, fmt.Errorf("%w: this file is not a PDF", fault.ErrInvalidInput)
	}
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Document{}, fmt.Errorf("%w: use an unencrypted, readable PDF", fault.ErrInvalidInput)
	}
	pages := reader.NumPage()
	if pages < 1 || pages > 100 {
		return Document{}, fmt.Errorf("%w: choose a PDF with 1-100 pages", fault.ErrInvalidInput)
	}
	var text strings.Builder
	var skipped []string
	for page := 1; page <= pages; page++ {
		content, pageErr := reader.Page(page).GetPlainText(nil)
		content = strings.TrimSpace(content)
		if pageErr != nil || content == "" || !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
			skipped = append(skipped, strconv.Itoa(page))
			continue
		}
		fmt.Fprintf(&text, "Page %d\n%s\n\n", page, content)
		if text.Len() > MaxText {
			return Document{}, fmt.Errorf("%w: extracted text exceeds 80 KB. Split the PDF or use a shorter note", fault.ErrInvalidInput)
		}
	}
	var warning string
	if len(skipped) != 0 {
		warning = "No readable text on pages " + strings.Join(skipped, ", ") + "."
	}
	return Document{Kind: "pdf", Content: strings.TrimSpace(text.String()), Warning: warning}, nil
}
