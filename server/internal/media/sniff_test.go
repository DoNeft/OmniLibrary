package media

import "testing"

func TestSniff(t *testing.T) {
	ftyp := func(brand string) []byte {
		return append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p'}, []byte(brand+"\x00\x00\x00\x00")...)
	}
	riff := func(form string) []byte {
		return append([]byte("RIFF\x24\x00\x00\x00"), []byte(form+"    ")...)
	}
	ebml := func(doctype string) []byte {
		return append([]byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42, 0x82, 0x84}, []byte(doctype)...)
	}
	bmp := []byte{'B', 'M', 0x36, 0, 0, 0, 0, 0, 0, 0, 0x36, 0, 0, 0, 40, 0, 0, 0}

	tests := []struct {
		name     string
		head     []byte
		wantKind string
		wantMime string
		wantExt  string
	}{
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10}, KindImage, "image/jpeg", ".jpg"},
		{"png", []byte("\x89PNG\r\n\x1a\n\x00\x00"), KindImage, "image/png", ".png"},
		{"gif89a", []byte("GIF89a\x01\x00\x01\x00"), KindGIF, "image/gif", ".gif"},
		{"gif87a", []byte("GIF87a\x01\x00\x01\x00"), KindGIF, "image/gif", ".gif"},
		{"webp", riff("WEBP"), KindImage, "image/webp", ".webp"},
		{"bmp", bmp, KindImage, "image/bmp", ".bmp"},
		{"avif", ftyp("avif"), KindImage, "image/avif", ".avif"},
		{"heic", ftyp("heic"), KindImage, "image/heic", ".heic"},
		{"mp4", ftyp("isom"), KindVideo, "video/mp4", ".mp4"},
		{"mov", ftyp("qt  "), KindVideo, "video/quicktime", ".mov"},
		{"mp4 version 2", ftyp("mp42"), KindVideo, "video/mp4", ".mp4"},
		{"iso base media 6", ftyp("iso6"), KindVideo, "video/mp4", ".mp4"},
		{"m4v", ftyp("M4V "), KindVideo, "video/mp4", ".mp4"},
		{"3gp", ftyp("3gp5"), KindVideo, "video/mp4", ".mp4"},
		{"avc", ftyp("avc1"), KindVideo, "video/mp4", ".mp4"},
		{"avi", riff("AVI "), KindVideo, "video/x-msvideo", ".avi"},
		{"webm", ebml("webm"), KindVideo, "video/webm", ".webm"},
		{"mkv", ebml("matroska"), KindVideo, "video/x-matroska", ".mkv"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Sniff(tt.head)
			if !ok {
				t.Fatal("not recognised")
			}
			if got.Kind != tt.wantKind || got.Mime != tt.wantMime || got.Ext != tt.wantExt {
				t.Errorf("Sniff = %+v, want %s %s %s", got, tt.wantKind, tt.wantMime, tt.wantExt)
			}
		})
	}
}

func TestSniffRefuses(t *testing.T) {
	tests := []struct {
		name string
		head []byte
	}{
		{"empty", nil},
		{"text", []byte("hello, this is not a picture")},
		{"html pretending to be an image", []byte("<html><img src=x onerror=alert(1)>")},
		{"two letters that look like bmp", []byte("BM and then plain text, not a bitmap header")},
		{"audio in an mp4 container", append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p'}, "M4A \x00\x00\x00\x00"...)},
		{"canon raw (cr3)", append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p'}, "crx \x00\x00\x00\x00"...)},
		{"jpeg 2000", append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p'}, "jp2 \x00\x00\x00\x00"...)},
		{"wav", append([]byte("RIFF\x24\x00\x00\x00"), "WAVEfmt "...)},
		{"truncated png signature", []byte("\x89PNG")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := Sniff(tt.head); ok {
				t.Errorf("Sniff recognised %+v", got)
			}
		})
	}
}
