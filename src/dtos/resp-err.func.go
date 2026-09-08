package dtos

import (
	"net/http"

	"github.com/birukbelay/gocmn/src/resp_const"
)

//====================================   ERROR Messages =======================

func NotFoundErrS[T any](message string) GResp[T] {
	return GResp[T]{
		Status: http.StatusNotFound,
		Code:   resp_const.FAIL,
		Error:  message,
	}
}
func NotModifiedErr[T any](message string) GResp[T] {
	return GResp[T]{
		Status: http.StatusExpectationFailed,
		Code:   resp_const.NotModified,
		Error:  message,
	}
}
func NotModifiedErrPtr[T any](message string) *GResp[T] {
	return &GResp[T]{
		Status: http.StatusExpectationFailed,
		Code:   resp_const.NotModified,
		Error:  message,
	}
}

// ===============  Bad Request ======

func BadReqM[T any](errorMessage string) GResp[T] {
	return GResp[T]{
		Status: http.StatusBadRequest,
		Code:   resp_const.BadRequest,
		Error:  errorMessage,
		Ok:     false,
	}
}
func BadReqC[T any](code resp_const.RespCode) GResp[T] {
	return GResp[T]{
		Status:  http.StatusBadRequest,
		Code:    code,
		Error:   code.Msg(),
		Message: code.Msg(),
	}
}

// BadReqRespMsgCode accept message & response code,
func BadReqRespMsgCode[T any](message string, code resp_const.RespCode) GResp[T] {
	return GResp[T]{
		Status: http.StatusBadRequest,
		Code:   code,
		Error:  message,
	}
}

//=================  other errors

// InternalErrMS : m shows accepts Message
func InternalErrMS[T any](message string) GResp[T] {
	return GResp[T]{
		Status: http.StatusInternalServerError,
		Code:   resp_const.FAIL,
		Error:  message,
		//Item:         item,
	}
}

