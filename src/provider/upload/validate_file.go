package upload

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"

	file_const "github.com/birukbelay/gocmn/src/consts"
	"github.com/birukbelay/gocmn/src/dtos"
	"github.com/birukbelay/gocmn/src/resp_const"
)

// ValidateFile validates & calculate size, detect filetype, calculate hash.
// The size limit is enforced on the bytes actually read, not on the
// client-supplied header.Size.
func ValidateFile(header *multipart.FileHeader) (dtos.GResp[*UploadDto], error) {
	if header.Size > file_const.MaxSingleUploadSize.Int64() {
		return dtos.BadReqRespMsgCode[*UploadDto](resp_const.FileTooBig.Msg(), resp_const.FileTooBig),
			errors.New("single file size exceeded limit of 10 MB: " + fmt.Sprint(header.Size))
	}
	file, err := header.Open()
	if err != nil {
		return dtos.BadReqRespMsgCode[*UploadDto](err.Error(), resp_const.InvalidFileType), err
	}
	defer file.Close()

	return GetFileInfo(file)
}

var (
	allowMu sync.RWMutex
	// allowedTypes is the content-type allowlist (sniffed, without parameters).
	allowedTypes = map[string]bool{
		"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true,
		"image/bmp": true, "image/x-icon": true, "image/tiff": true,
		"application/pdf": true, "application/zip": true, "application/gzip": true,
		"text/plain": true,
		"video/mp4":  true, "video/webm": true, "video/mpeg": true, "video/ogg": true,
		"audio/mpeg": true, "audio/ogg": true, "audio/wav": true, "audio/webm": true,
		"audio/aac": true, "audio/flac": true,
	}
)

// AllowContentTypes adds content types to the upload allowlist. This is the
// opt-in for risky types such as "image/svg+xml", "text/html" or
// "application/octet-stream".
func AllowContentTypes(types ...string) {
	allowMu.Lock()
	defer allowMu.Unlock()
	for _, t := range types {
		allowedTypes[strings.ToLower(t)] = true
	}
}

// DisallowContentTypes removes content types from the upload allowlist.
func DisallowContentTypes(types ...string) {
	allowMu.Lock()
	defer allowMu.Unlock()
	for _, t := range types {
		delete(allowedTypes, strings.ToLower(t))
	}
}

// IsContentTypeAllowed reports whether a sniffed content type may be uploaded.
func IsContentTypeAllowed(contentType string) bool {
	allowMu.RLock()
	defer allowMu.RUnlock()
	return allowedTypes[strings.ToLower(contentType)]
}

// GetFileInfo calculates size and hash (reading at most MaxSingleUploadSize
// bytes), sniffs the content type and checks it against the allowlist. The
// file is rewound to the start before returning.
func GetFileInfo(file multipart.File) (dtos.GResp[*UploadDto], error) {
	limit := file_const.MaxSingleUploadSize.Int64()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, limit+1))
	if err != nil {
		return dtos.BadReqRespMsgCode[*UploadDto](err.Error(), resp_const.InvalidFileType), err
	}
	if n > limit {
		return dtos.BadReqRespMsgCode[*UploadDto](resp_const.FileTooBig.Msg(), resp_const.FileTooBig),
			errors.New("file size exceeded limit of 10 MB")
	}
	hashString := hex.EncodeToString(hash.Sum(nil))
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return dtos.BadReqRespMsgCode[*UploadDto](err.Error(), resp_const.InvalidFileType), err
	}
	contentType, err := DetectFileType(file)
	if err != nil {
		return dtos.BadReqRespMsgCode[*UploadDto](err.Error(), resp_const.InvalidFileType), err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return dtos.BadReqRespMsgCode[*UploadDto](err.Error(), resp_const.InvalidFileType), err
	}
	if !IsContentTypeAllowed(contentType) {
		err := errors.New("unsupported file type " + contentType)
		return dtos.BadReqRespMsgCode[*UploadDto](err.Error(), resp_const.InvalidFileType), err
	}
	return dtos.SuccessCreated(&UploadDto{
		FileType: contentType,
		Hash:     hashString,
		Ext:      MimeToExtension(contentType),
		Size:     n,
	}, 1), nil
}

type FileType string

const (
	FImageJpg  = FileType("image/jpg")
	FImageJpeg = FileType("image/jpeg")
	FImagePng  = FileType("image/png")
	FImageGif  = FileType("image/gif")
	FImageWebp = FileType("image/webp")
	FilePdf    = FileType("application/pdf")
)

// DetectFileType sniffs the content type from the first 512 bytes. Short
// files are fine; empty files are an error. SVG is reported as image/svg+xml
// (net/http reports it as text/xml or text/plain). Parameters such as
// charset are stripped.
func DetectFileType(img multipart.File) (string, error) {
	buffer := make([]byte, 512)
	n, err := io.ReadFull(img, buffer)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", err
	}
	if n == 0 {
		return "", errors.New("empty file")
	}
	return sniff(buffer[:n]), nil
}

func sniff(b []byte) string {
	ct := http.DetectContentType(b)
	if mt, _, err := mime.ParseMediaType(ct); err == nil {
		ct = mt
	}
	if ct == "text/xml" || ct == "text/plain" {
		if bytes.Contains(bytes.ToLower(b), []byte("<svg")) {
			return "image/svg+xml"
		}
	}
	return ct
}

var MimeMap = map[string]string{
	// Images
	"image/png":     ".png",
	"image/jpeg":    ".jpg",
	"image/jpg":     ".jpg",
	"image/gif":     ".gif",
	"image/webp":    ".webp",
	"image/bmp":     ".bmp",
	"image/x-icon":  ".ico",
	"image/tiff":    ".tiff",
	"image/svg+xml": ".svg",

	// Video
	"video/mp4":        ".mp4",
	"video/mpeg":       ".mpeg",
	"video/ogg":        ".ogv",
	"video/webm":       ".webm",
	"video/x-msvideo":  ".avi",
	"video/x-matroska": ".mkv",

	// Audio
	"audio/mpeg":  ".mp3",
	"audio/ogg":   ".ogg",
	"audio/wav":   ".wav",
	"audio/webm":  ".weba",
	"audio/aac":   ".aac",
	"audio/flac":  ".flac",
	"audio/x-wav": ".wav",

	// Documents
	"text/plain":         ".txt",
	"text/html":          ".html",
	"text/css":           ".css",
	"text/csv":           ".csv",
	"application/json":   ".json",
	"application/xml":    ".xml",
	"application/pdf":    ".pdf",
	"application/msword": ".doc",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": ".docx",
	"application/vnd.ms-excel": ".xls",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         ".xlsx",
	"application/vnd.ms-powerpoint":                                             ".ppt",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": ".pptx",

	// Archives
	"application/zip":              ".zip",
	"application/x-rar-compressed": ".rar",
	"application/x-tar":            ".tar",
	"application/gzip":             ".gz",
	"application/x-7z-compressed":  ".7z",

	// Executables & Code
	"application/x-msdownload":  ".exe",
	"application/x-sh":          ".sh",
	"application/x-python-code": ".py",
	"application/javascript":    ".js",
	"text/x-java-source":        ".java",
	"text/x-c":                  ".c",
	"text/x-c++":                ".cpp",
	"text/x-go":                 ".go",
}

func MimeToExtension(mimeType string) string {

	// Lookup the extension
	if ext, found := MimeMap[mimeType]; found {
		return ext
	}

	return "" // Fallback: Unknown extension
}
