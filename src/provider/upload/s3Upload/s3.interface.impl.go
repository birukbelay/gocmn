package s3Client

import (
	"fmt"
	"mime/multipart"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/s3"

	"github.com/birukbelay/gocmn/src/config"
	"github.com/birukbelay/gocmn/src/dtos"
	"github.com/birukbelay/gocmn/src/provider/upload"
	"github.com/birukbelay/gocmn/src/resp_const"
)

func NewLocS3FuncClient(config config.S3Config) (upload.FileUploadInterface, error) {
	sess, err := session.NewSession(&aws.Config{
		Endpoint:         aws.String(config.Endpoint),
		Region:           aws.String(config.Region),
		S3ForcePathStyle: aws.Bool(true),
		Credentials:      credentials.NewStaticCredentials(config.AccessKey, config.SecretKey, ""),
	})
	if err != nil {
		return nil, err
	}

	s3Client := s3.New(sess)
	return &GarageS3Client{
		client:     s3Client,
		bucketName: config.BucketName,
		webPath:    config.S3WebEndpoint,
		// uploads:    make(map[string]*multipartUpload),
	}, nil
}

func NewS3UploadWithPresigning(config config.S3Config) (upload.FileUploadWithPresigning, error) {
	sess, err := session.NewSession(&aws.Config{
		Endpoint:         aws.String(config.Endpoint),
		Region:           aws.String(config.Region),
		S3ForcePathStyle: aws.Bool(true),
		Credentials:      credentials.NewStaticCredentials(config.AccessKey, config.SecretKey, ""),
	})
	if err != nil {
		return nil, err
	}

	s3Client := s3.New(sess)
	return &GarageS3Client{
		client:     s3Client,
		bucketName: config.BucketName,
		webPath:    config.S3WebEndpoint,
		// uploads:    make(map[string]*multipartUpload),
	}, nil
}

func (g *GarageS3Client) UploadFileHeader(file *multipart.FileHeader, opt *upload.Opts) (dtos.GResp[*upload.UploadDto], error) {
	response, err := upload.ValidateFile(file)
	if err != nil {
		return response, err
	}
	file_name := file.Filename
	if opt != nil {
		if opt.FileName != nil {
			file_name = *opt.FileName
		}
	}
	fileName := upload.CreateCleanFileNameWithExt(file_name, response.Body.Ext)

	src, err := file.Open()
	if err != nil {
		return dtos.BadReqRespMsgCode[*upload.UploadDto](err.Error(), resp_const.CantReadFileType), err
	}
	defer src.Close()
	uploadRes, err := g.SaveFileFromReader(src, fileName)
	if err != nil {
		return dtos.BadReqRespMsgCode[*upload.UploadDto](err.Error(), resp_const.CantReadFileType), err
	}

	response.Body.Name = uploadRes.Name
	response.Body.Url = uploadRes.Url

	return response, nil
}

func (g *GarageS3Client) DeleteFileWithName(fileName string) error {
	_, err := g.client.DeleteObject(&s3.DeleteObjectInput{
		Bucket: aws.String(g.bucketName),
		Key:    aws.String(fileName),
	})
	if err != nil {
		return err
	}

	return nil
}

func (g *GarageS3Client) UploadFile(src multipart.File, opt *upload.Opts) (dtos.GResp[*upload.UploadDto], error) {
	response, err := upload.GetFileInfo(src)
	if err != nil {
		return response, err
	}

	filename := ""
	if opt != nil {
		if opt.FileName != nil {
			filename = *opt.FileName
		}
	}
	fileName := upload.CreateCleanFileNameWithExt(filename, response.Body.Ext)

	uploadRes, err := g.SaveFileFromReader(src, fileName)
	if err != nil {
		return dtos.BadReqRespMsgCode[*upload.UploadDto](err.Error(), resp_const.CantReadFileType), err
	}

	response.Body.Name = uploadRes.Name
	response.Body.Url = uploadRes.Url

	return response, nil
}

// GetPresignedUploadURL generates a temporary URL that allows a client to PUT an object directly.
func (g *GarageS3Client) GetPresignedUploadURL(key string, contentType string, expiry time.Duration) (string, error) {
	req, _ := g.client.PutObjectRequest(&s3.PutObjectInput{
		Bucket:      aws.String(g.bucketName),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	})

	urlStr, err := req.Presign(expiry)
	if err != nil {
		return "", fmt.Errorf("failed to sign upload URL: %w", err)
	}
	return urlStr, nil
}

// GetPresignedDownloadURL generates a temporary GET URL for reading private objects.
func (g *GarageS3Client) GetPresignedDownloadURL(key string, expiry time.Duration) (string, error) {
	req, _ := g.client.GetObjectRequest(&s3.GetObjectInput{
		Bucket: aws.String(g.bucketName),
		Key:    aws.String(key),
	})

	urlStr, err := req.Presign(expiry)
	if err != nil {
		return "", fmt.Errorf("failed to sign download URL: %w", err)
	}
	return urlStr, nil
}

// CheckFileExists calls HeadObject to verify file existence and return size/etag.
func (g *GarageS3Client) CheckFileExists(key string) (bool, *upload.FileMetadata, error) {
	out, err := g.client.HeadObject(&s3.HeadObjectInput{
		Bucket: aws.String(g.bucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		// Check if the error is a 404 (NotFound)
		if aerr, ok := err.(awserr.Error); ok && aerr.Code() == "NotFound" {
			return false, nil, nil
		}
		return false, nil, err
	}

	meta := &upload.FileMetadata{
		Size: aws.Int64Value(out.ContentLength),
		ETag: aws.StringValue(out.ETag),
	}
	return true, meta, nil
}
