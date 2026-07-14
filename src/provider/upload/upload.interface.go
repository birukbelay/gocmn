package upload

import (
	"mime/multipart"
	"time"

	"github.com/birukbelay/gocmn/src/dtos"
)

type FileMetadata struct {
	Size int64
	ETag string
}

// FileUploadInterface is only concerned with the file upload, not the authentication or database
type FileUploadInterface interface {
	UploadFile(src multipart.File, opt *Opts) (dtos.GResp[*UploadDto], error)
	//UploadFileHeader TODO accept allowed FileTypes & prefix as a param
	UploadFileHeader(file *multipart.FileHeader, opt *Opts) (dtos.GResp[*UploadDto], error)
	// UploadWithGivenName(file *multipart.FileHeader, name string) (dtos.GResp[UploadDto], error)
	DeleteFileWithName(fileName string) error
}

// FileUploadInterface is only concerned with the file upload, not the authentication or database
type FileUploadWithPresigning interface {
	UploadFile(src multipart.File, opt *Opts) (dtos.GResp[*UploadDto], error)
	//UploadFileHeader TODO accept allowed FileTypes & prefix as a param
	UploadFileHeader(file *multipart.FileHeader, opt *Opts) (dtos.GResp[*UploadDto], error)
	// UploadWithGivenName(file *multipart.FileHeader, name string) (dtos.GResp[UploadDto], error)
	DeleteFileWithName(fileName string) error

	// NEW: Presigning capabilities
	GetPresignedUploadURL(key string, contentType string, expiry time.Duration) (string, error)
	GetPresignedDownloadURL(key string, expiry time.Duration) (string, error)
	CheckFileExists(key string) (bool, *FileMetadata, error)
}
type UploadDto struct {
	Name     string `gorm:"index:,unique;not null" json:"name,omitempty"`
	Url      string `json:"url"`
	Path     string `json:"-"`
	UploadId string `json:"uploadId,omitempty"`
	Hash     string `json:"hash"`
	FileType string `json:"file_type"`
	Size     int64  `json:"size"`
	ETag     string
	Ext      string `json:"ext"`
}

type Opts struct {
	FileName *string
}
