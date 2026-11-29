package thumbs

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

// withEXIF inserts an EXIF block with an orientation and a shooting date right
// after the start of a JPEG, the way a camera does.
func withEXIF(jpeg []byte, order binary.ByteOrder, orientation uint16, date string) []byte {
	var t bytes.Buffer
	put := func(vs ...any) {
		for _, v := range vs {
			binary.Write(&t, order, v)
		}
	}
	if order == binary.LittleEndian {
		t.WriteString("II")
	} else {
		t.WriteString("MM")
	}
	put(uint16(42))
	put(uint32(8))
	// IFD0 at 8: two entries (orientation, pointer to the Exif IFD), 2+24+4 bytes.
	put(uint16(2))
	put(uint16(tagOrientation), uint16(3), uint32(1), orientation, uint16(0))
	put(uint16(tagExifIFD), uint16(4), uint32(1), uint32(38))
	put(uint32(0))
	// Exif IFD at 38: one entry, the date, stored right after at 56.
	put(uint16(1))
	put(uint16(tagDateTimeOriginal), uint16(2), uint32(len(date)+1), uint32(56))
	put(uint32(0))
	t.WriteString(date + "\x00")

	segment := append([]byte("Exif\x00\x00"), t.Bytes()...)
	app1 := []byte{0xFF, 0xE1, byte((len(segment) + 2) >> 8), byte(len(segment) + 2)}
	return append(append(append(jpeg[:2:2], app1...), segment...), jpeg[2:]...)
}

func TestReadEXIF(t *testing.T) {
	soi := []byte{0xFF, 0xD8, 0xFF, 0xDA, 0, 2} // a JPEG that goes straight to its data
	want := time.Date(2019, 7, 14, 16, 45, 3, 0, time.UTC)
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		got, err := ReadEXIF(bytes.NewReader(withEXIF(soi, order, 6, "2019:07:14 16:45:03")))
		if err != nil {
			t.Fatalf("%v: %v", order, err)
		}
		if got.Orientation != 6 || !got.TakenAt.Equal(want) {
			t.Errorf("%v: got %+v, want orientation 6 and %v", order, got, want)
		}
	}
}

func TestReadEXIFWithoutOrWithBadData(t *testing.T) {
	good := withEXIF([]byte{0xFF, 0xD8, 0xFF, 0xDA, 0, 2}, binary.LittleEndian, 1, "2019:07:14 16:45:03")
	cases := []struct {
		name    string
		file    []byte
		wantErr bool
	}{
		{"no EXIF", []byte{0xFF, 0xD8, 0xFF, 0xDA, 0, 2}, false},
		{"not a JPEG", []byte("GIF89a"), true},
		{"bad date", withEXIF([]byte{0xFF, 0xD8, 0xFF, 0xDA, 0, 2}, binary.LittleEndian, 1, "0000:00:00 00:00:00"), false},
		{"block cut short", good[:30], false},
		{"offsets pointing outside", corrupt(good), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ReadEXIF(bytes.NewReader(c.file))
			if (err != nil) != c.wantErr {
				t.Errorf("error = %v, want error: %v", err, c.wantErr)
			}
			if !got.TakenAt.IsZero() {
				t.Errorf("TakenAt = %v, want none", got.TakenAt)
			}
		})
	}
}

// corrupt points the date past the end of the block: its offset is the value
// field of the last entry, 32 bytes before the end (4 of next-IFD pointer, 20
// of date, 4 of JPEG tail, 4 of the field itself).
func corrupt(jpeg []byte) []byte {
	out := bytes.Clone(jpeg)
	binary.LittleEndian.PutUint32(out[len(out)-8-20-4:], 0xFFFFFF) // offset of the date
	return out
}

func TestReadEXIFReadsOnlyTheStart(t *testing.T) {
	// A photo of 50 MB must cost the same as a small one: only the first
	// 64 KiB are read, even when the EXIF block is not there.
	r := &countingReader{r: bytes.NewReader(append([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0xFF, 0xFF}, make([]byte, 1<<20)...))}
	if _, err := ReadEXIF(r); err != nil {
		t.Fatal(err)
	}
	if r.n > exifReadLimit {
		t.Errorf("read %d bytes, limit %d", r.n, exifReadLimit)
	}
}

type countingReader struct {
	r interface{ Read([]byte) (int, error) }
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}
