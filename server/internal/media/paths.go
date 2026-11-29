package media

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// ErrOutside means a path would leave the folder it must stay in.
var ErrOutside = errors.New("path outside the source folder")

// within reports whether p is root or below it. It compares path elements, not
// characters: "/photos2" is not inside "/photos". Both must already be clean
// and have their symbolic links resolved.
func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolveUnder turns the relative path stored for a file into its real path,
// or fails with ErrOutside if it would leave root (already resolved). It
// refuses ".." and absolute paths outright, then checks again after following
// the symbolic links, which could lead anywhere.
func resolveUnder(root, rel string) (string, error) {
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || filepath.VolumeName(rel) != "" {
		return "", ErrOutside
	}
	for _, part := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return "", ErrOutside
		}
	}
	p, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "", stripPath(err)
	}
	if !within(root, p) {
		return "", ErrOutside
	}
	return p, nil
}

// stripPath removes the full path that file system errors carry: errors end
// up in logs and in the jobs table, which must not show the owner's folders.
func stripPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("%s: %w", pe.Op, pe.Err)
	}
	return err
}
