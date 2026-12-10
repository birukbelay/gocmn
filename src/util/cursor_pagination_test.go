package util

import (
	"testing"

	"github.com/birukbelay/gocmn/src/dtos"
)

func TestGetPagiValues(t *testing.T) {
	cases := []struct {
		in         dtos.PaginationInput
		by, dir    string
		limit, off int
	}{
		{dtos.PaginationInput{}, "created_at", "desc", 20, 0},
		{dtos.PaginationInput{Limit: -5, Page: -3}, "created_at", "desc", 20, 0},
		{dtos.PaginationInput{Limit: 100000, Page: 3, SortDir: "ASC"}, "created_at", "asc", 100, 2},
		{dtos.PaginationInput{Limit: 1, Page: 1}, "created_at", "desc", 1, 0},
		{dtos.PaginationInput{SortBy: "name; DROP TABLE x"}, "created_at", "desc", 20, 0},
		{dtos.PaginationInput{SortBy: "name"}, "name", "desc", 20, 0},
		{dtos.PaginationInput{SortBy: "secret", AllowedSort: []string{"name"}}, "created_at", "desc", 20, 0},
		{dtos.PaginationInput{SortBy: "name", AllowedSort: []string{"name"}, SortDir: "x"}, "name", "desc", 20, 0},
	}
	for i, c := range cases {
		by, dir, l, o := GetPagiValues(c.in)
		if by != c.by || dir != c.dir || l != c.limit || o != c.off {
			t.Errorf("case %d: got %s %s %d %d", i, by, dir, l, o)
		}
	}
}
