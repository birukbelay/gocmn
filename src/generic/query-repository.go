package generic

import (
	"context"
	"errors"
	"fmt"

	"github.com/birukbelay/gocmn/src/dtos"
	cmn "github.com/birukbelay/gocmn/src/logger"
	respC "github.com/birukbelay/gocmn/src/resp_const"
	"github.com/birukbelay/gocmn/src/util"
	"github.com/mitchellh/mapstructure"
	"github.com/rs/zerolog/log"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type IRepo[T any, D any, F any] interface {
	DbCreateOne(ctx context.Context, body T, opt *Opt) (dtos.GResp[T], error)
	DbUpdateOneById(ctx context.Context, id string, body F, opt *Opt) (dtos.GResp[T], error)
	DbDeleteOneById(ctx context.Context, id string, opt *Opt) (dtos.GResp[T], error)
	//
	DbFetchManyWithOffset(ctx context.Context, filter D, pagi dtos.PaginationInput, opt *Opt) (dtos.PResp[[]T], error)
	DbGetOneByID(ctx context.Context, id string, opt *Opt) (dtos.GResp[T], error)
	DbGetOne(ctx context.Context, filter F, opt *Opt) (dtos.GResp[T], error)
	//
	DbCount(ctx context.Context, filter F, opt *Opt) (dtos.GResp[int64], error)
	DbFetchManyWithCursor(ctx context.Context, filter F, pagi dtos.PaginationInput, opt *Opt) (dtos.PResp[[]T], error)
	DbCreateMany(ctx context.Context, body []T, opt *Opt) (dtos.GResp[[]T], error)
}
type GormRepo[T any, D any, F any] struct {
	DB *gorm.DB
}

func NewGormRepo[T any, D any, F any](db *gorm.DB) IRepo[T, D, F] {
	return &GormRepo[T, D, F]{DB: db}
}

// = ====== Implementations
func (u *GormRepo[T, D, F]) DbCreateOne(ctx context.Context, body T, options *Opt) (dtos.GResp[T], error) {
	result := new(T)
	if err := mapstructure.Decode(body, &result); err != nil {
		return dtos.BadReqM[T](err.Error()), err
	}
	query := u.DB.WithContext(ctx).Clauses(clause.Returning{})
	if options != nil {

		if options.Debug {
			query = query.Debug()
		}
		for _, pre := range options.Preloads {
			query = query.Preload(pre)
		}
	}
	resp := query.Model(&result).Create(&result)
	if resp.Error != nil {
		return dtos.InternalErrMS[T](resp.Error.Error()), resp.Error
	}
	return dtos.SuccessCreated(*result, resp.RowsAffected), nil
}
func (u *GormRepo[T, D, F]) DbFetchManyWithOffset(ctx context.Context, filter D, pagi dtos.PaginationInput, options *Opt) (dtos.PResp[[]T], error) {
	orderedBy, sortDir, limit, page := util.GetPagiValues(pagi)
	orderString := orderedBy + " " + sortDir
	var lst []T
	query := u.DB.WithContext(ctx)
	//select, preload and debug
	query = DebugPreloadSelect(query, options, pagi.Select)
	query = query.Model(lst).Where(filter)
	//tags
	query = searchTags(query, pagi.Tags)
	query = addAllOfTags(query, pagi.AllTags)
	query = addAnyOfTags(query, pagi.AnyTags)
	//start & end date
	query, err := addStartEndDate(query, pagi.StartDate, pagi.EndDate)
	if err != nil {
		return dtos.PInternalErrS[[]T](err.Error()), err
	}

	//========== .  Authorization & where Queries. ==========
	if options != nil {
		if options.AuthKey != nil && options.AuthVal != nil {
			queryStr := fmt.Sprintf("%s = ?", *options.AuthKey)
			query = query.Where(queryStr, options.AuthVal)
		}
		if len(options.WhereQuery) > 0 {
			for _, where := range options.WhereQuery {
				query = query.Where(where.Query, where.Args...)
			}
		}
	}
	//text search & like queries
	query = addSearchFilters(query, pagi)
	query = AddInQueries(query, options)
	query = AddNotInQueries(query, options)

	//use a differnet session after this
	if options != nil && options.OrderExp != nil {
		query = query.Order(options.OrderExp)
	} else {
		query = query.Order(orderString)
	}
	query = query.Session(&gorm.Session{})
	resp := query.Limit(limit + 1).Offset(page * limit).Find(&lst)
	if resp.Error != nil {
		log.Err(resp.Error).Msg("fetch Error")
		return dtos.PInternalErrS[[]T](resp.Error.Error()), resp.Error
	}
	hasMore := false
	if len(lst) > limit {
		lst = lst[:len(lst)-1]
		hasMore = true
	}

	var count int64
	cnt := query.Count(&count)
	if cnt.Error != nil {
		return dtos.PInternalErrS[[]T](cnt.Error.Error()), cnt.Error
	}

	return dtos.ReturnOffsetPaginatedS[[]T](lst, count, hasMore, resp.RowsAffected), nil
}

func (u *GormRepo[T, D, F]) DbGetOneByID(ctx context.Context, id string, options *Opt) (dtos.GResp[T], error) {
	result := new(T)
	query := u.DB.WithContext(ctx)
	query = DebugPreloadSelect(query, options, nil)
	query = query.Model(result).Where("id = ?", id)

	//========== .  Authorization & where Queries. ==========
	if options != nil {
		if options.AuthKey != nil && options.AuthVal != nil {
			queryStr := fmt.Sprintf("%s = ?", *options.AuthKey)
			query = query.Where(queryStr, options.AuthVal)
		}
		if len(options.WhereQuery) > 0 {
			for _, where := range options.WhereQuery {
				query = query.Where(where.Query, where.Args...)
			}
		}
	}

	resp := query.Take(result)
	if resp.Error != nil {
		if errors.Is(resp.Error, gorm.ErrRecordNotFound) {
			return dtos.NotFoundErrS[T](resp.Error.Error()), resp.Error
		}
		return dtos.InternalErrMS[T](resp.Error.Error()), resp.Error
	}
	return dtos.SuccessCreated(*result, resp.RowsAffected), nil
}

func (u *GormRepo[T, D, F]) DbUpdateOneById(ctx context.Context, id string, body F, options *Opt) (dtos.GResp[T], error) {

	result := new(T)
	query := u.DB.WithContext(ctx)
	if options != nil {
		if options.Debug {
			query = query.Debug()
		}
		for _, pre := range options.Preloads {
			query = query.Preload(pre)
		}
		//================.  Authorization Queries. ==========
		if options.AuthKey != nil && options.AuthVal != nil {
			queryStr := fmt.Sprintf("%s = ?", *options.AuthKey)
			query = query.Where(queryStr, options.AuthVal)
		}

	}
	resp := query.Clauses(clause.Returning{}).Model(&result).Where("id = ?", id).Updates(body)
	if resp.Error != nil {
		return dtos.InternalErrMS[T](resp.Error.Error()), resp.Error
	}
	if resp.RowsAffected == 0 {
		return dtos.NotModifiedErr[T](respC.NoRecordsUpdated.Msg()), errors.New(respC.NoRecordsUpdated.Msg())
	}
	return dtos.SuccessOkCode(*result, respC.UpdateSuccess, resp.RowsAffected), nil
}

func (u *GormRepo[T, D, F]) DbDeleteOneById(ctx context.Context, id string, options *Opt) (dtos.GResp[T], error) {
	result := new(T)
	query := u.DB.WithContext(ctx)
	if options != nil {

		if options.Debug {
			query = query.Debug()
		}
		for _, pre := range options.Preloads {
			query = query.Preload(pre)
		}
		//================.  Authorization Queries. ==========
		if options.AuthKey != nil && options.AuthVal != nil {
			queryStr := fmt.Sprintf("%s = ?", *options.AuthKey)
			query = query.Where(queryStr, options.AuthVal)
		}
	}

	resp := query.Clauses(clause.Returning{}).Model(result).Where("id = ?", id).Delete(&result)

	if resp.Error != nil {
		if errors.Is(resp.Error, gorm.ErrRecordNotFound) {
			return dtos.NotFoundErrS[T](resp.Error.Error()), resp.Error
		}
		cmn.ErrorCtx(ctx, "Delete Error", resp, nil)
		return dtos.NotFoundErrS[T](resp.Error.Error()), resp.Error
	}
	if resp.RowsAffected == 0 {
		return dtos.NotModifiedErr[T]("NO records were deleted"), errors.New("NO records were deleted")
	}
	return dtos.SuccessOkCode(*result, respC.DeleteSuccess, resp.RowsAffected), nil
}

// ============
func (u *GormRepo[T, D, F]) DbGetOne(ctx context.Context, filter F, options *Opt) (dtos.GResp[T], error) {
	result := new(T)
	query := u.DB.WithContext(ctx)
	query = DebugPreloadSelect(query, options, nil)
	query = query.Model(result).Where(filter)

	//========== .  Authorization & where Queries. ==========
	if options != nil {
		if options.AuthKey != nil && options.AuthVal != nil {
			queryStr := fmt.Sprintf("%s = ?", *options.AuthKey)
			query = query.Where(queryStr, options.AuthVal)
		}
		if len(options.WhereQuery) > 0 {
			for _, where := range options.WhereQuery {
				query = query.Where(where.Query, where.Args...)
			}
		}
	}

	resp := query.Take(result)
	if resp.Error != nil {
		if errors.Is(resp.Error, gorm.ErrRecordNotFound) {
			return dtos.NotFoundErrS[T](resp.Error.Error()), resp.Error
		}
		//cmn.LogTrace("the error is", resp)
		return dtos.InternalErrMS[T](resp.Error.Error()), resp.Error
	}
	return dtos.SuccessCreated(*result, resp.RowsAffected), nil
}

func (u *GormRepo[T, D, F]) DbCount(ctx context.Context, filter F, options *Opt) (dtos.GResp[int64], error) {
	var mdl T
	var count int64
	cntQuery := u.DB.WithContext(ctx)

	if options != nil {
		if options.Debug {
			cntQuery = cntQuery.Debug()
		}
		//================.  Authorization Queries. ==========
		if options.AuthKey != nil && options.AuthVal != nil {
			queryStr := fmt.Sprintf("%s = ?", *options.AuthKey)
			cntQuery = cntQuery.Where(queryStr, options.AuthVal)
		}
		if len(options.WhereQuery) > 0 {
			for _, where := range options.WhereQuery {
				cntQuery = cntQuery.Where(where.Query, where.Args...)
			}
		}

	}
	cntQuery = AddInQueries(cntQuery, options)
	cntQuery = AddNotInQueries(cntQuery, options)
	cnt := cntQuery.Model(mdl).Where(filter).Count(&count)
	if cnt.Error != nil {
		return dtos.InternalErrMS[int64](cnt.Error.Error()), cnt.Error
	}
	return dtos.SuccessCreated(count, cnt.RowsAffected), nil
}

func (u *GormRepo[T, D, F]) DbFetchManyWithCursor(ctx context.Context, filter F, pagi dtos.PaginationInput, opt *Opt) (dtos.PResp[[]T], error) {
	return DbFetchManyWithCursor[T](u.DB, ctx, filter, pagi, opt)
}

func (u *GormRepo[T, D, F]) DbCreateMany(ctx context.Context, body []T, opt *Opt) (dtos.GResp[[]T], error) {
	return DbCreateMany[T](u.DB, ctx, body, opt)
}
