// Package thumbs reads what ffprobe and a few bytes of EXIF say about a file,
// and renders its static previews with ffmpeg, always in a subprocess: the
// server never decodes an untrusted media itself.
package thumbs

import (
	"encoding/binary"
	"errors"
	"io"
	"time"
)

// exifReadLimit bounds what is read of a JPEG: the EXIF block comes first and
// holds at most 64 KiB, so a huge file costs the same as a small one.
const exifReadLimit = 64 << 10

// EXIF is what the app needs from the metadata of a photo.
type EXIF struct {
	TakenAt     time.Time // zero when absent; EXIF has no time zone, read as UTC
	Orientation int       // 1 to 8, or 0 when absent; 5 to 8 turn the picture by a quarter
}

// ReadEXIF finds the date and the orientation in the first bytes of a JPEG.
// It does not decode the image, unlike ffprobe, which has to decode a frame to
// show these tags (about 0.5 s more on a 48 MP photo). A file without EXIF
// gives a zero EXIF and no error; a damaged block gives an error.
func ReadEXIF(r io.Reader) (EXIF, error) {
	head, err := io.ReadAll(io.LimitReader(r, exifReadLimit))
	if err != nil {
		return EXIF{}, err
	}
	if len(head) < 2 || head[0] != 0xFF || head[1] != 0xD8 {
		return EXIF{}, errors.New("not a JPEG")
	}
	for i := 2; i+4 <= len(head); {
		if head[i] != 0xFF {
			return EXIF{}, errors.New("broken JPEG markers")
		}
		marker := head[i+1]
		if marker == 0xFF { // padding
			i++
			continue
		}
		if marker == 0xDA { // start of scan: the image data begins, no EXIF follows
			return EXIF{}, nil
		}
		size := int(binary.BigEndian.Uint16(head[i+2:]))
		if size < 2 || i+2+size > len(head) {
			return EXIF{}, nil // the segment goes beyond what we read
		}
		data := head[i+4 : i+2+size]
		if marker == 0xE1 && len(data) > 6 && string(data[:6]) == "Exif\x00\x00" {
			return parseTIFF(data[6:])
		}
		i += 2 + size
	}
	return EXIF{}, nil
}

const (
	tagOrientation      = 0x0112
	tagDateTime         = 0x0132
	tagExifIFD          = 0x8769
	tagDateTimeOriginal = 0x9003
	tagDateDigitized    = 0x9004
)

var errBadEXIF = errors.New("damaged EXIF block")

func parseTIFF(t []byte) (EXIF, error) {
	if len(t) < 8 {
		return EXIF{}, errBadEXIF
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return EXIF{}, errBadEXIF
	}
	ifd0, err := readIFD(t, order, order.Uint32(t[4:]))
	if err != nil {
		return EXIF{}, err
	}
	var out EXIF
	if e, ok := ifd0[tagOrientation]; ok && e.typ == 3 {
		if v := int(order.Uint16(e.value[:])); v >= 1 && v <= 8 {
			out.Orientation = v
		}
	}
	// The shooting date is in the Exif sub-IFD; the date of the last
	// modification of the file in IFD0 is the last resort.
	var exif map[uint16]entry
	if e, ok := ifd0[tagExifIFD]; ok {
		exif, _ = readIFD(t, order, order.Uint32(e.value[:])) // a damaged sub-IFD only loses the date
	}
	for _, c := range []struct {
		ifd map[uint16]entry
		tag uint16
	}{{exif, tagDateTimeOriginal}, {exif, tagDateDigitized}, {ifd0, tagDateTime}} {
		if e, ok := c.ifd[c.tag]; ok {
			if ts, ok := e.text(t, order); ok {
				if d, err := time.Parse("2006:01:02 15:04:05", ts); err == nil && d.Year() > 1970 {
					out.TakenAt = d
					break
				}
			}
		}
	}
	return out, nil
}

type entry struct {
	typ   uint16
	count uint32
	value [4]byte // the value itself if it fits, else the offset of the value
}

func readIFD(t []byte, order binary.ByteOrder, off uint32) (map[uint16]entry, error) {
	if uint64(off)+2 > uint64(len(t)) {
		return nil, errBadEXIF
	}
	n := int(order.Uint16(t[off:]))
	entries := make(map[uint16]entry, n)
	for i := range n {
		p := uint64(off) + 2 + uint64(i)*12
		if p+12 > uint64(len(t)) {
			return nil, errBadEXIF
		}
		raw := t[p : p+12]
		e := entry{typ: order.Uint16(raw[2:]), count: order.Uint32(raw[4:])}
		copy(e.value[:], raw[8:12])
		entries[order.Uint16(raw)] = e
	}
	return entries, nil
}

// text returns an ASCII value: inline when it fits in 4 bytes, else at the
// offset the entry holds.
func (e entry) text(t []byte, order binary.ByteOrder) (string, bool) {
	if e.typ != 2 || e.count == 0 {
		return "", false
	}
	data := e.value[:]
	if e.count > 4 {
		off := uint64(order.Uint32(e.value[:]))
		if off+uint64(e.count) > uint64(len(t)) {
			return "", false
		}
		data = t[off : off+uint64(e.count)]
	} else {
		data = data[:e.count]
	}
	for i, b := range data { // the value ends at the first NUL
		if b == 0 {
			return string(data[:i]), true
		}
	}
	return string(data), true
}
