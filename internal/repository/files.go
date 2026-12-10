package repository

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// MaxDocumentSize is the largest ADR or instruction file read, in bytes.
// Larger inputs are rejected, never truncated.
const MaxDocumentSize = 16 << 20

// ReadAll reads r completely, failing when the input exceeds MaxDocumentSize.
func ReadAll(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxDocumentSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxDocumentSize {
		return nil, fmt.Errorf("input exceeds the maximum size of %d bytes", MaxDocumentSize)
	}
	return data, nil
}

// ReadRegularFile reads a file that must be a regular file (after following
// symbolic links, as the path was named explicitly). Named pipes, devices and
// directories are rejected before they are opened.
func ReadRegularFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	return readFile(path)
}

// ReadExisting reads an instruction file. It returns nil, nil when the file
// does not exist. Symbolic links and non-regular files are rejected.
func ReadExisting(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return nil, fmt.Errorf("%s: is a symbolic link; refusing to follow it", path)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	data, err := readFile(path)
	if data == nil && err == nil {
		data = []byte{}
	}
	return data, err
}

func readFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return data, nil
}

// WriteFileAtomic writes data to path by writing a temporary file in the
// same directory and renaming it over the target, so readers never observe a
// partially written file. Missing parent directories are created. The
// permissions of an existing file are preserved; new files get 0644 (subject
// to the umask).
func WriteFileAtomic(path string, data []byte) (err error) {
	perm := fs.FileMode(0o644)
	if info, statErr := os.Lstat(path); statErr == nil {
		perm = info.Mode().Perm()
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".adr-instructions-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ResolvePath resolves p (relative to root unless absolute) and requires the
// result to be inside root.
func ResolvePath(root, p string) (string, error) {
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	p = filepath.Clean(p)
	if _, ok := relativeInside(root, p); !ok {
		return "", fmt.Errorf("path %q is outside the repository root %q", p, root)
	}
	return p, nil
}

// CheckOutputPath verifies that path (absolute, inside root) can be used as
// an instruction file: no existing component below root may be a symbolic
// link, and an existing path must be a regular file.
func CheckOutputPath(root, path string) error {
	rel, ok := relativeInside(root, path)
	if !ok || rel == "." {
		return fmt.Errorf("output path %q is not a file inside the repository root", path)
	}
	current := root
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("output path %q: %q is a symbolic link; refusing to follow it", rel, filepath.ToSlash(current))
		}
		last := i == len(parts)-1
		if last && !info.Mode().IsRegular() {
			return fmt.Errorf("output path %q exists and is not a regular file", rel)
		}
		if !last && !info.IsDir() {
			return fmt.Errorf("output path %q: %q is not a directory", rel, filepath.ToSlash(current))
		}
	}
	return nil
}

// SamePath reports whether two cleaned absolute paths name the same file,
// comparing case-insensitively on platforms whose default filesystems are
// case-insensitive.
func SamePath(a, b string) bool {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// RelativePath returns path relative to root with forward slashes, or the
// slash form of path when it is outside root.
func RelativePath(root, path string) string {
	if rel, ok := relativeInside(root, path); ok {
		return rel
	}
	return filepath.ToSlash(path)
}

// Within returns path relative to root with forward slashes and whether path
// is root or inside it.
func Within(root, path string) (string, bool) {
	return relativeInside(root, path)
}

// relativeInside returns the slash-separated path of target relative to base
// and whether target is base or inside it.
func relativeInside(base, target string) (string, bool) {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}
