package dtos

import (
	"net/http"

	"github.com/birukbelay/gocmn/src/resp_const"
)

func ReturnOffsetPaginatedS[T any](item T, count int64, hasMore bool, rowsAffected int64) PResp[T] {
	return PResp[T]{
		Status:       http.StatusOK,
		Code:         resp_const.Success,
		Message:      resp_const.Success.ToStr(),
		Body:         item,
		Count:        Ptr(count),
		HasMore:      Ptr(hasMore),
		RowsAffected: Ptr(rowsAffected),
	}
}
func ReturnCursorPaginatedS[T any](item T, cursor CursorStruct, count int64, rowsAffected int64) PResp[T] {
	return PResp[T]{
		Status:       http.StatusOK,
		Code:         resp_const.Success,
		Message:      resp_const.Success.ToStr(),
		Body:         item,
		Count:        Ptr(count),
		NextCursor:   cursor.NextCursor,
		PrevCursor:   cursor.PrevCursor,
		HasMore:      Ptr(cursor.HasMore),
		HasPrev:      Ptr(cursor.HasPrev),
		RowsAffected: Ptr(rowsAffected),
	}
}

// PInternalErr is internal error for paginated responses
func PInternalErrS[T any](message string) PResp[T] {
	return PResp[T]{
		Status: http.StatusInternalServerError,
		Code:   resp_const.FAIL,
		Error:  message,
		//Body:         item,
	}
}

// ====================================   Non Paginated messages =======================
// RespStatusMsg is GENERIC user supply msg and Status code
func RespStatusMsg[T any](message string, status int) *GResp[T] {
	return &GResp[T]{
		Status: status,
		Error:  message,
	}
}

// RespStatusMsg is GENERIC user supply msg and Status code
func RespStatusMsgS[T any](message string, status int) GResp[T] {
	return GResp[T]{
		Status: status,
		Error:  message,
	}
}

//====================================   Success Messages =======================

// SuccessCreated `PARAM: item, rowsaffected`   , mostly we dont need code for sucess `P!`
func SuccessCreated[T any](item T, rowsAffected int64) GResp[T] {
	return GResp[T]{
		Status:       http.StatusCreated,
		Code:         resp_const.Success,
		Message:      "success",
		Body:         item,
		RowsAffected: Ptr(rowsAffected),
	}
}

// SuccessCreated `PARAM: item, rowsaffected`   , mostly we dont need code for sucess `P!`
func SuccessCreatedCode[T any](item T, code resp_const.RespCode, rowsAffected int64) GResp[T] {
	return GResp[T]{
		Status:       http.StatusCreated,
		Code:         code,
		Message:      code.Msg(),
		Body:         item,
		RowsAffected: Ptr(rowsAffected),
	}
}

// SuccessOkCode used for  getOne, create, update & delete success, `Param: item,code, rowsaffected`
func SuccessOkCode[T any](item T, code resp_const.RespCode, rowsAffected int64) GResp[T] {
	return GResp[T]{
		Status:       http.StatusOK,
		Code:         code,
		Message:      code.Msg(),
		Body:         item,
		RowsAffected: Ptr(rowsAffected),
	}
}

// FetchSuccessWithCountS
func FetchSuccessWithCountS[T any](item T, message string, rowsAffected, count int64) GResp[T] {
	return GResp[T]{
		Status:       http.StatusOK,
		Code:         resp_const.Success,
		Message:      message,
		Body:         item,
		RowsAffected: Ptr(rowsAffected),
		Count:        Ptr(count),
	}

}

// Ptr returns a pointer to v, for the optional metadata fields of GResp and PResp
// (dtos.Ptr(int64(0)) sends "count": 0; nil leaves the field out).
func Ptr[T any](v T) *T { return &v }
