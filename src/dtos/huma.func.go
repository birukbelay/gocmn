package dtos

import (
	"net/http"

	"github.com/birukbelay/gocmn/src/httpx"
	cmn "github.com/birukbelay/gocmn/src/logger"
)

//===========================   Paginated Responses  ================

// PHumaReturn returns a paginated huma response
func PHumaReturn[T any](resp PResp[T], err error) (*HumaResponse[PResp[T]], error) {
	if err != nil {
		cmn.LogTraceN("error happned", err.Error(), 3) //server log only

		return &HumaResponse[PResp[T]]{
			Status: resp.Status,
			Body:   resp,
		}, humaErr(resp.Status, resp.Error, err)
	}
	return &HumaResponse[PResp[T]]{
		Status: resp.Status,
		Body:   resp,
	}, err
}

// PHumaErr returns ERROR for paginated huma resp
func PHumaErr[T any](err string, status int) (*HumaResponse[PResp[T]], error) {

	return &HumaResponse[PResp[T]]{
		Status: status,
		// Body:   *resp,
	}, humaErr(status, err)

}

//================  Non Paginated responses ========
// =================================================

//=============  Responses with the `Item, status & err param`

// HumaReturnTS takes `the Item, status & error`
func HumaReturnTS[T any](item T, status int, err error) (*HumaResponse[GResp[T]], error) {

	if err != nil {
		return &HumaResponse[GResp[T]]{
			Status: status,
			Body: GResp[T]{
				Status: status,
				Error:  safeMsg(status, err),
			},
		}, humaErr(status, err.Error(), err)
	}
	return &HumaResponse[GResp[T]]{
		Status: status,
		Body: GResp[T]{
			Body: item,
		},
	}, nil
}

//========================  Response With `Gresp param` ============

// HumaReturnG accepts Gresp, err
func HumaReturnG[T any](resp GResp[T], err error) (*HumaResponse[GResp[T]], error) {
	if err != nil {
		cmn.LogTraceN("error happned", err.Error(), 3) //server log only

		return &HumaResponse[GResp[T]]{
			Status: resp.Status,
			Body:   resp,
		}, humaErr(resp.Status, resp.Error, err)
	}
	return &HumaResponse[GResp[T]]{
		Status: resp.Status,
		Body:   resp,
	}, err
}

func HumaReturnGWithCookie[T any](resp GResp[T], err error, cookie []http.Cookie) (*HumaResponse[GResp[T]], error) {
	if err != nil {
		cmn.LogTraceN("error happned", err.Error(), 3) //server log only

		return &HumaResponse[GResp[T]]{
			Status: resp.Status,
			Body:   resp,
		}, humaErr(resp.Status, resp.Error, err)
	}
	return &HumaResponse[GResp[T]]{
		Status:    resp.Status,
		Body:      resp,
		SetCookie: cookie,
	}, err
}

// HumaReturnSE return huma error form the status & error message
func HumaReturnSE[T any](status int, errMsg string) (*HumaResponse[GResp[T]], error) {
	return &HumaResponse[GResp[T]]{
		Status: status,
		Body: GResp[T]{
			Status: status,
			Error:  errMsg,
		},
	}, humaErr(status, errMsg)
}

// =====================    unused   ==========================
// ============================================================

// ReturnGErrorB, NO ERROR
func ReturnGErrorB[T any](status int, errMsg string) *HumaResponse[GResp[T]] {
	return &HumaResponse[GResp[T]]{
		Status: status,
		Body: GResp[T]{
			Status: status,
			Error:  errMsg,
		},
	}
}

func ReturnBody[T any](item T, status int) *HumaResponse[T] {
	return &HumaResponse[T]{
		Status: status,
		Body:   item,
	}
}

// humaErr builds the problem+json error for a handler return. A status below
// 400 (a controller that returned an error without classifying it) is a 500.
// For 5xx the cause is logged, never sent.
func humaErr(status int, msg string, causes ...error) error {
	if status < http.StatusBadRequest {
		status = http.StatusInternalServerError
	}
	return httpx.NewError(status, msg, causes...)
}

func safeMsg(status int, err error) string {
	if status >= http.StatusInternalServerError {
		return http.StatusText(status)
	}
	return err.Error()
}
