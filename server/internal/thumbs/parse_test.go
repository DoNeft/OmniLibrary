package thumbs

import (
	"errors"
	"testing"
	"time"
)

// What ffprobe prints, cut down to the fields we read. The tile grid is a
// phone HEIC: its first stream is one 640x360 tile of a 1440x960 photo.
func TestParseProbe(t *testing.T) {
	cases := []struct {
		name    string
		json    string
		want    Info
		wantErr error
	}{
		{"tile grid", `{"stream_groups":[{"type":"Tile Grid","nb_streams":2}],
			"streams":[{"codec_type":"video","width":640,"height":360}],"format":{}}`, Info{}, ErrUnsupported},
		{"cover picture of a song is not a video", `{"streams":[
			{"codec_type":"audio"},
			{"codec_type":"video","width":500,"height":500,"disposition":{"attached_pic":1}}],"format":{}}`, Info{}, ErrUnsupported},
		{"rotated video", `{"streams":[{"codec_type":"video","width":1920,"height":1080,
			"side_data_list":[{"rotation":-90}]}],
			"format":{"duration":"12.500000","tags":{"creation_time":"2021-03-04T10:11:12.000000Z"}}}`,
			Info{Width: 1080, Height: 1920, Duration: 12500 * time.Millisecond,
				TakenAt: time.Date(2021, 3, 4, 10, 11, 12, 0, time.UTC)}, nil},
		{"upside down is not turned by a quarter", `{"streams":[{"codec_type":"video","width":640,"height":480,
			"side_data_list":[{"rotation":180}]}],"format":{}}`, Info{Width: 640, Height: 480}, nil},
		{"creation date in the stream", `{"streams":[{"codec_type":"video","width":4,"height":3,
			"tags":{"CREATION_TIME":"2020-01-02T03:04:05Z"}}],"format":{}}`,
			Info{Width: 4, Height: 3, TakenAt: time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)}, nil},
		{"no video stream", `{"streams":[{"codec_type":"audio"}],"format":{}}`, Info{}, ErrUnsupported},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseProbe([]byte(c.json))
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("error = %v, want %v", err, c.wantErr)
			}
			if got.Width != c.want.Width || got.Height != c.want.Height || got.Duration != c.want.Duration ||
				!got.TakenAt.Equal(c.want.TakenAt) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}
