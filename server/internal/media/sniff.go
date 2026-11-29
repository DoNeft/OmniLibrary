// Package media ingests files into the library: type detection, upload,
// external folders and their scan.
package media

import "bytes"

// Kinds of media, as stored in media.kind.
const (
	KindImage = "image"
	KindGIF   = "gif"
	KindVideo = "video"
)

// HeadSize is how many leading bytes Sniff needs to see.
const HeadSize = 512

// Type is what the first bytes of a file say it is. The extension is the one
// we give the stored file, never the one the client used.
type Type struct {
	Kind string
	Mime string
	Ext  string
}

// Sniff recognises the formats of the library from the first bytes of a file.
// The name and the declared type sent by the client are never looked at.
func Sniff(head []byte) (Type, bool) {
	switch {
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return Type{KindImage, "image/jpeg", ".jpg"}, true
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return Type{KindImage, "image/png", ".png"}, true
	case bytes.HasPrefix(head, []byte("GIF87a")), bytes.HasPrefix(head, []byte("GIF89a")):
		return Type{KindGIF, "image/gif", ".gif"}, true
	case isRIFF(head, "WEBP"):
		return Type{KindImage, "image/webp", ".webp"}, true
	case isRIFF(head, "AVI "):
		return Type{KindVideo, "video/x-msvideo", ".avi"}, true
	case isBMP(head):
		return Type{KindImage, "image/bmp", ".bmp"}, true
	case bytes.HasPrefix(head, []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return sniffEBML(head)
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		return sniffBrand(string(head[8:12]))
	}
	return Type{}, false
}

func isRIFF(head []byte, form string) bool {
	return len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == form
}

// isBMP checks the size of the DIB header too: "BM" alone is two letters that
// any text file may start with.
func isBMP(head []byte) bool {
	if len(head) < 18 || head[0] != 'B' || head[1] != 'M' {
		return false
	}
	switch head[14] { // size of the DIB header, little-endian
	case 12, 40, 52, 56, 64, 108, 124:
		return head[15] == 0 && head[16] == 0 && head[17] == 0
	}
	return false
}

// sniffEBML tells Matroska from WebM by the document type near the start.
func sniffEBML(head []byte) (Type, bool) {
	switch {
	case bytes.Contains(head, []byte("webm")):
		return Type{KindVideo, "video/webm", ".webm"}, true
	case bytes.Contains(head, []byte("matroska")):
		return Type{KindVideo, "video/x-matroska", ".mkv"}, true
	}
	return Type{}, false
}

// sniffBrand reads the brand of an ISO base media file (MP4, MOV, HEIC, AVIF).
// Video brands are listed one by one: the same container holds audio (M4A),
// RAW photos (Canon CR3) and JPEG 2000, which are not videos.
func sniffBrand(brand string) (Type, bool) {
	switch brand {
	case "avif", "avis":
		return Type{KindImage, "image/avif", ".avif"}, true
	case "heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1":
		return Type{KindImage, "image/heic", ".heic"}, true
	case "qt  ":
		return Type{KindVideo, "video/quicktime", ".mov"}, true
	case "avc1", "M4V ", "dash", "mmp4":
		return Type{KindVideo, "video/mp4", ".mp4"}, true
	}
	switch brand[:3] {
	case "iso", "mp4", "3gp", "3g2": // isom, iso2 to iso6, mp41, mp42, 3gp4 to 3gp6, 3g2a
		return Type{KindVideo, "video/mp4", ".mp4"}, true
	}
	return Type{}, false
}
