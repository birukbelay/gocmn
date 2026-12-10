package upload

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	file_const "github.com/birukbelay/gocmn/src/consts"
)

// ErrPathEscape is returned by SafeJoin when a path would leave its base.
var ErrPathEscape = errors.New("path escapes base directory")

// SafeJoin joins base and elems and guarantees the result stays inside base.
// Absolute elements, ".." segments and NUL bytes are rejected.
func SafeJoin(base string, elems ...string) (string, error) {
	for _, e := range elems {
		if strings.ContainsRune(e, 0) || filepath.IsAbs(e) || strings.HasPrefix(e, "/") || strings.HasPrefix(e, `\`) || filepath.VolumeName(e) != "" {
			return "", ErrPathEscape
		}
		for _, seg := range strings.FieldsFunc(e, func(r rune) bool { return r == '/' || r == '\\' }) {
			if seg == ".." {
				return "", ErrPathEscape
			}
		}
	}
	base = filepath.Clean(base)
	full := filepath.Join(append([]string{base}, elems...)...)
	if full != base && !strings.HasPrefix(full, base+string(filepath.Separator)) {
		return "", ErrPathEscape
	}
	return full, nil
}

// UploadDir returns the absolute upload root (working dir + FileUploadPath).
func UploadDir() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(wd, file_const.FileUploadPath), nil
}

// UploadPath resolves name inside the upload root, rejecting escapes.
func UploadPath(name string) (string, error) {
	root, err := UploadDir()
	if err != nil {
		return "", err
	}
	return SafeJoin(root, name)
}
