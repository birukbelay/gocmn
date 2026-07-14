package diskUpload

import (
	"fmt"
	"mime/multipart"
	"os"
	"path/filepath"
	"time"

	"github.com/birukbelay/gocmn/src/consts"
	resp "github.com/birukbelay/gocmn/src/dtos"
	"github.com/birukbelay/gocmn/src/provider/upload"
	"github.com/birukbelay/gocmn/src/resp_const"
	"github.com/rs/zerolog/log"
)

func (u LocalUpload) UploadFile(file multipart.File, opt *upload.Opts) (resp.GResp[*upload.UploadDto], error) {
	//returns file with, fileSize, hash & contentType
	response, err := upload.GetFileInfo(file)
	if err != nil {
		return response, err
	}
	//TODO: compress file Here Before Save, & shift size & hash Calculation to here, may be hash should not be moved

	file_name := ""
	if opt != nil {
		if opt.FileName != nil {
			file_name = *opt.FileName
		}
	}
	fileName, filePath, err := upload.CreateUploadPath(file_name, response.Body.Ext)
	if err != nil {
		return resp.BadReqRespMsgCode[*upload.UploadDto](err.Error(), resp_const.CantReadFileType), err
	}

	if err := SaveFileToDisk(file, filePath); err != nil {
		return resp.BadReqRespMsgCode[*upload.UploadDto](err.Error(), resp_const.UpdateSuccess), err
	}
	response.Body.Name = fileName
	response.Body.Path = filePath
	response.Body.Url = consts.FileServingUrl + fileName
	return response, nil
}
func (u LocalUpload) UploadFileHeader(file *multipart.FileHeader, opt *upload.Opts) (resp.GResp[*upload.UploadDto], error) {
	//returns file with, fileSize, hash & contentType
	response, err := upload.ValidateFile(file)
	if err != nil {
		return response, err
	}
	//TODO: compress file Here Before Save, & shift size & hash Calculation to here, may be hash should not be moved

	file_name := file.Filename
	if opt != nil {
		if opt.FileName != nil {
			file_name = *opt.FileName
		}
	}
	fileName, filePath, err := upload.CreateUploadPath(file_name, response.Body.Ext)
	if err != nil {
		return resp.BadReqRespMsgCode[*upload.UploadDto](err.Error(), resp_const.CantReadFileType), err
	}

	if err := SaveFileOnDisk(file, filePath); err != nil {
		return resp.BadReqRespMsgCode[*upload.UploadDto](err.Error(), resp_const.UpdateSuccess), err
	}
	response.Body.Name = fileName
	response.Body.Path = filePath
	response.Body.Url = consts.FileServingUrl + fileName
	return response, nil
}

func (u LocalUpload) DeleteFileWithName(fileName string) error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	filesPath := filepath.Join(wd, consts.FileUploadPath, fileName)
	//cmn.LogTrace("filePath To remove", filesPath)
	if err := os.Remove(filesPath); err != nil {
		//cmn.LogTrace("Deleting File Error", err)
		log.Err(err).Str("PATH_TO_REMOVE", filesPath).Msg("SingleImage Remove Error")
		return err
	}
	return nil
}

func (u LocalUpload) GetPresignedUploadURL(key string, contentType string, expiry time.Duration) (string, error) {
	return "", fmt.Errorf("GetPresignedUploadURL not supported for local storage")
}

func (u LocalUpload) GetPresignedDownloadURL(key string, expiry time.Duration) (string, error) {
	return consts.FileServingUrl + key, nil
}

func (u LocalUpload) CheckFileExists(key string) (bool, *upload.FileMetadata, error) {
	wd, err := os.Getwd()
	if err != nil {
		return false, nil, err
	}
	filesPath := filepath.Join(wd, consts.FileUploadPath, key)
	info, err := os.Stat(filesPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil, nil
		}
		return false, nil, err
	}
	meta := &upload.FileMetadata{
		Size: info.Size(),
		ETag: "",
	}
	return true, meta, nil
}

