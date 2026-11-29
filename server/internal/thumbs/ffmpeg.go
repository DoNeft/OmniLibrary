package thumbs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// runTimeout is the longest an ffmpeg or ffprobe process may run (section 9).
const runTimeout = 30 * time.Second

// ErrUnsupported means ffprobe understood the file, but not as one picture or
// video we can show.
var ErrUnsupported = errors.New("no picture or video to show")

// FFmpeg runs the ffmpeg and ffprobe programs found at New.
type FFmpeg struct{ ffmpeg, ffprobe string }

// New looks for ffmpeg and ffprobe in the PATH. It refuses an ffprobe that
// cannot list stream groups: without them a picture made of tiles (a phone
// HEIC) would be taken for its first tile, and an ffprobe that does not know
// the option fails on every file, which would mark the whole library as failed.
func New() (*FFmpeg, error) {
	f := &FFmpeg{}
	var err error
	if f.ffmpeg, err = exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("ffmpeg not found: %w", err)
	}
	if f.ffprobe, err = exec.LookPath("ffprobe"); err != nil {
		return nil, fmt.Errorf("ffprobe not found: %w", err)
	}
	help, err := f.run(context.Background(), f.ffprobe, nil, "-hide_banner", "-h", "long")
	if err != nil {
		return nil, fmt.Errorf("ask ffprobe for its options: %w", err)
	}
	if !bytes.Contains(help, []byte("-show_stream_groups")) {
		return nil, errors.New("ffprobe is too old: it lacks -show_stream_groups (tested with ffmpeg 9.0)")
	}
	return f, nil
}

// Info is what ffprobe says about a file. Width and Height are those of the
// picture as it is shown: a video recorded with the phone upright is taller
// than wide here, as it is in the viewer.
type Info struct {
	Width, Height int
	Duration      time.Duration // as ffprobe says: 40 ms for a still picture, so only a video's counts
	TakenAt       time.Time     // creation_time of a video; zero if absent
}

type probeOutput struct {
	Streams []struct {
		CodecType   string `json:"codec_type"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
		SideData []struct {
			Rotation float64 `json:"rotation"`
		} `json:"side_data_list"`
		Tags map[string]string `json:"tags"`
	} `json:"streams"`
	Groups []struct {
		Type string `json:"type"`
	} `json:"stream_groups"`
	Format struct {
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}

// Probe reads the size, duration and creation date of a file without decoding
// any picture, so that the caller can refuse a huge one before ffmpeg opens it.
func (f *FFmpeg) Probe(ctx context.Context, path string) (Info, error) {
	out, err := f.run(ctx, f.ffprobe, []string{path}, "-v", "error", "-protocol_whitelist", "file",
		"-print_format", "json", "-show_format", "-show_streams", "-show_stream_groups", "file:"+path)
	if err != nil {
		return Info{}, err
	}
	return parseProbe(out)
}

func parseProbe(out []byte) (Info, error) {
	var p probeOutput
	if err := json.Unmarshal(out, &p); err != nil {
		return Info{}, fmt.Errorf("read ffprobe output: %w", err)
	}
	// A picture made of tiles (most phone HEIC and AVIF) is several streams
	// that ffmpeg does not put back together by itself: its first stream is
	// one tile, not the photo. ffprobe names the type "Tile Grid".
	for _, g := range p.Groups {
		if strings.ReplaceAll(g.Type, " ", "") == "TileGrid" {
			return Info{}, fmt.Errorf("%w: picture made of tiles", ErrUnsupported)
		}
	}
	for _, s := range p.Streams {
		if s.CodecType != "video" || s.Disposition.AttachedPic != 0 || s.Width <= 0 || s.Height <= 0 {
			continue // audio, subtitles, a cover picture
		}
		info := Info{Width: s.Width, Height: s.Height}
		for _, sd := range s.SideData {
			if r := int(sd.Rotation); r%180 != 0 { // 90 or -90 turns the picture by a quarter
				info.Width, info.Height = info.Height, info.Width
			}
		}
		if secs, err := strconv.ParseFloat(p.Format.Duration, 64); err == nil && secs > 0 {
			info.Duration = time.Duration(secs * float64(time.Second))
		}
		info.TakenAt = creationTime(p.Format.Tags, s.Tags)
		return info, nil
	}
	return Info{}, ErrUnsupported
}

// creationTime reads the creation_time tag, as ffmpeg writes it (RFC 3339),
// from the container, or from the video stream failing that.
func creationTime(tagSets ...map[string]string) time.Time {
	for _, tags := range tagSets {
		for key, v := range tags {
			if strings.EqualFold(key, "creation_time") {
				if t, err := time.Parse(time.RFC3339Nano, v); err == nil && t.Year() > 1970 {
					return t
				}
			}
		}
	}
	return time.Time{}
}

// Output is one picture to write: a static WebP whose longer side is at most
// LongSide pixels (a smaller picture is never enlarged).
type Output struct {
	Path     string
	LongSide int
}

// Render decodes the file once and writes every output from that one decoding,
// with one thread for the decoder, the filters and each encoder: the pool of
// workers is what uses the cores.
// A video is read from the instant seek; a GIF or any other picture gives its
// first frame. The picture is turned upright, as the viewer will show it.
func (f *FFmpeg) Render(ctx context.Context, path string, seek time.Duration, outs ...Output) error {
	args := []string{"-nostdin", "-hide_banner", "-v", "error", "-threads", "1", "-protocol_whitelist", "file"}
	if seek > 0 {
		// Before -i, so that ffmpeg jumps instead of decoding up to there.
		args = append(args, "-ss", strconv.FormatFloat(seek.Seconds(), 'f', 3, 64))
	}
	args = append(args, "-i", "file:"+path, "-an", "-sn", "-dn")

	graph := fmt.Sprintf("[0:v:0]split=%d", len(outs))
	for i := range outs {
		graph += fmt.Sprintf("[s%d]", i)
	}
	for i, o := range outs {
		graph += fmt.Sprintf(";[s%d]scale=w='if(gt(iw,ih),min(%[2]d,iw),-2)':h='if(gt(iw,ih),-2,min(%[2]d,ih))'[o%[1]d]", i, o.LongSide)
	}
	args = append(args, "-filter_complex_threads", "1", "-filter_complex", graph)
	// compression_level 2 instead of the default 4: a 1920 px preview takes a
	// third less time to encode, for a file 2 % bigger (measured, M5).
	for i, o := range outs {
		args = append(args, "-map", fmt.Sprintf("[o%d]", i), "-frames:v", "1", "-threads", "1",
			"-c:v", "libwebp", "-quality", "75", "-compression_level", "2", "-f", "webp", "-y", o.Path)
	}
	hide := []string{path}
	for _, o := range outs {
		hide = append(hide, filepath.Dir(o.Path)) // inside the data folder
	}
	_, err := f.run(ctx, f.ffmpeg, hide, args...)
	return err
}

// run executes a program with a time limit and returns its standard output.
// The error carries what the program said, without the paths in hide (and the
// folders of the files among them): errors end up in logs and in the jobs table.
func (f *FFmpeg) run(ctx context.Context, program string, hide []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &limitWriter{w: &stderr, left: 2048}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(program), ctx.Err())
		}
		msg := strings.TrimSpace(stderr.String())
		for _, p := range hide {
			for _, q := range []string{p, filepath.ToSlash(p), filepath.Dir(p), filepath.ToSlash(filepath.Dir(p))} {
				msg = strings.ReplaceAll(msg, q, "<file>")
			}
		}
		return nil, fmt.Errorf("%s failed: %v: %s", filepath.Base(program), err, msg)
	}
	return stdout.Bytes(), nil
}

// limitWriter keeps the start of what is written and drops the rest, so that
// a program that talks a lot cannot fill the memory.
type limitWriter struct {
	w    *bytes.Buffer
	left int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.left > 0 {
		n := min(len(p), l.left)
		l.w.Write(p[:n])
		l.left -= n
	}
	return len(p), nil
}
