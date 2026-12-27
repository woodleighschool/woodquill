package files

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"

	"github.com/woodleighschool/woodquill/internal/fault"
)

func TestValidateResources(t *testing.T) {
	doc, err := Inspect("notes.MD", []byte("\ufeff# Studio\n"))
	if err != nil || doc.Content != "# Studio" || doc.Kind != "markdown" {
		t.Fatalf("unexpected Markdown import: %v", err)
	}
	var valid, wide bytes.Buffer
	if err = png.Encode(&valid, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(&wide, image.NewGray(image.Rect(0, 0, 4097, 1))); err != nil {
		t.Fatal(err)
	}
	if kind, err := ImageType(valid.Bytes()); err != nil || kind != "image/png" {
		t.Fatalf("PNG: %v", err)
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty.md", []byte("  ")},
		{"binary.md", []byte{'a', 0, 'z'}},
		{"invalid.txt", []byte{0xff}},
		{"large.txt", bytes.Repeat([]byte{'x'}, MaxText+1)},
		{"renamed.pdf", valid.Bytes()},
		{"damaged.pdf", []byte("%PDF-1.5\nno cross references")},
		{"truncated.png", valid.Bytes()[:valid.Len()-20]},
		{"wide.png", wide.Bytes()},
		{"script.png", []byte("<svg></svg>")},
		{"large.png", make([]byte, MaxBytes+1)},
	} {
		if _, err := Inspect(tc.name, tc.data); !errors.Is(err, fault.ErrInvalidInput) {
			t.Errorf("%s: expected invalid input, got %v", tc.name, err)
		}
	}
}
