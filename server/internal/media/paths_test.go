package media

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// symlink skips the test where the system does not allow links (Windows
// without developer mode).
func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a symbolic link here: %v", err)
	}
}

func TestResolveUnder(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(root, "a", "b"), 0o700))
	must(os.WriteFile(filepath.Join(root, "a", "b", "x.png"), nil, 0o600))
	must(os.WriteFile(filepath.Join(outside, "secret.png"), nil, 0o600))

	tests := []struct {
		name    string
		rel     string
		wantErr error
	}{
		{"file below the root", "a/b/x.png", nil},
		{"parent reference", "../secret.png", ErrOutside},
		{"parent reference in the middle", "a/../../secret.png", ErrOutside},
		{"backslash parent reference", `a\..\..\secret.png`, ErrOutside},
		{"absolute path", filepath.Join(outside, "secret.png"), ErrOutside},
		{"absolute path, forward slashes", filepath.ToSlash(filepath.Join(outside, "secret.png")), ErrOutside},
		{"missing file", "a/nothing.png", os.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resolveUnder(root, tt.rel)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("resolveUnder(%q) error = %v, want %v", tt.rel, err, tt.wantErr)
			}
		})
	}

	t.Run("link leaving the root", func(t *testing.T) {
		symlink(t, filepath.Join(outside, "secret.png"), filepath.Join(root, "link.png"))
		if _, err := resolveUnder(root, "link.png"); !errors.Is(err, ErrOutside) {
			t.Errorf("error = %v, want ErrOutside", err)
		}
	})
}

func TestWithin(t *testing.T) {
	base := t.TempDir()
	photos := filepath.Join(base, "photos")
	tests := []struct {
		name string
		p    string
		want bool
	}{
		{"same folder", photos, true},
		{"inside", filepath.Join(photos, "a", "b.png"), true},
		{"sibling sharing the prefix", photos + "2", false},
		{"parent", base, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := within(photos, tt.p); got != tt.want {
				t.Errorf("within(%q, %q) = %v, want %v", photos, tt.p, got, tt.want)
			}
		})
	}
}
