package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestSniffImageExt(t *testing.T) {
	cases := []struct {
		name   string
		data   []byte
		want   string
		wantOK bool
	}{
		{"png", []byte("\x89PNG\r\n\x1a\nrest"), ".png", true},
		{"jpeg", []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}, ".jpg", true},
		{"gif87a", []byte("GIF87a..."), ".gif", true},
		{"gif89a", []byte("GIF89a..."), ".gif", true},
		{"webp", []byte("RIFF\x24\x00\x00\x00WEBPvp8x"), ".webp", true},
		{"svg", []byte("  <svg xmlns=\"http://www.w3.org/2000/svg\"></svg>"), ".svg", true},
		{"svg-bom", []byte("\xef\xbb\xbf<?xml version=\"1.0\"?><SVG></SVG>"), ".svg", true},
		{"pdf", []byte("%PDF-1.7"), "", false},
		{"html", []byte("<html><body>hi</body></html>"), "", false},
		{"xml-non-svg", []byte("<?xml version=\"1.0\"?><root/>"), "", false},
		{"short-riff", []byte("RIFF\x01\x02\x03\x04"), "", false},
		{"empty", nil, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := sniffImageExt(tc.data)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("sniffImageExt(%q) = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestDecodeImagePayload(t *testing.T) {
	pngBytes := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	rawB64 := base64.StdEncoding.EncodeToString(pngBytes)

	data, ext, err := decodeImagePayload(rawB64)
	if err != nil || ext != ".png" || string(data) != string(pngBytes) {
		t.Fatalf("raw base64 decode failed: ext=%q err=%v", ext, err)
	}

	dataURL := "data:image/png;base64," + rawB64
	data, ext, err = decodeImagePayload(dataURL)
	if err != nil || ext != ".png" || string(data) != string(pngBytes) {
		t.Fatalf("data url decode failed: ext=%q err=%v", ext, err)
	}

	if _, _, err := decodeImagePayload(""); err == nil {
		t.Fatal("expected error for empty payload")
	}
	if _, _, err := decodeImagePayload("data:text/plain;base64," + rawB64); err == nil {
		t.Fatal("expected error for non-image data url")
	}
	if _, _, err := decodeImagePayload(base64.StdEncoding.EncodeToString([]byte("%PDF-1.4"))); err == nil {
		t.Fatal("expected error for non-image magic bytes")
	}
	if _, _, err := decodeImagePayload("not-base64!!!"); err == nil {
		t.Fatal("expected error for invalid base64")
	}
}

func TestSanitizeImageFilename(t *testing.T) {
	cases := []struct {
		in   string
		ext  string
		want string
	}{
		{"diagram.png", ".png", "diagram.png"},
		{"diagram.jpeg", ".jpg", "diagram.jpg"},
		{"diagram.png", ".jpg", "diagram.jpg"},
		{"../../bad:name*?.webp", ".webp", "_.._bad_name__.webp"},
		{"CON", ".png", "图片.png"},
		{"nul.png", ".jpg", "图片.jpg"},
		{"  ...  ", ".gif", "图片.gif"},
		{"", ".svg", "图片.svg"},
		{strings.Repeat("图", 80) + ".png", ".png", strings.Repeat("图", 64) + ".png"},
		{"a\nb\tc", ".png", "a_b_c.png"},
	}
	for _, tc := range cases {
		got := sanitizeImageFilename(tc.in, tc.ext)
		if got != tc.want {
			t.Fatalf("sanitizeImageFilename(%q, %q) = %q, want %q", tc.in, tc.ext, got, tc.want)
		}
	}
}
