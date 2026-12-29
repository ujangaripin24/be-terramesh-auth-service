package shared

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	DefaultPage    = 1
	DefaultSize    = 10
	MaxSize        = 100
	SortFilterNews = "news"
	SortFilterOlds = "olds"
)

// ListQuery adalah parameter standar untuk seluruh endpoint GET list di TerraMesh.
type ListQuery struct {
	Search string
	Page   int
	Size   int
	Filter string
}

// Normalize memastikan nilai default dan aturan batas aman terpenuhi di layer Usecase.
func (q ListQuery) Normalize() (ListQuery, *AppError) {
	if q.Page <= 0 {
		q.Page = DefaultPage
	}
	if q.Size <= 0 {
		q.Size = DefaultSize
	}
	if q.Size > MaxSize {
		return q, NewValidationError([]ValidationFieldError{
			{
				Field:   "size",
				Message: fmt.Sprintf("size maksimal %d data per halaman", MaxSize),
			},
		})
	}

	cleanFilter := strings.ToLower(strings.TrimSpace(q.Filter))
	if cleanFilter == "" {
		cleanFilter = SortFilterNews
	}
	if cleanFilter != SortFilterNews && cleanFilter != SortFilterOlds {
		return q, NewValidationError([]ValidationFieldError{
			{
				Field:   "filter",
				Message: "filter harus bernilai 'news' (terbaru) atau 'olds' (terlama)",
			},
		})
	}

	q.Filter = cleanFilter
	q.Search = strings.TrimSpace(q.Search)
	return q, nil
}

func (q ListQuery) Offset() int {
	if q.Page <= 1 {
		return 0
	}
	return (q.Page - 1) * q.Size
}

func (q ListQuery) SortDirection() string {
	if strings.EqualFold(q.Filter, SortFilterOlds) {
		return "ASC"
	}
	return "DESC"
}

func (q ListQuery) LikePattern() string {
	return "%" + EscapeLikePattern(q.Search) + "%"
}

type PaginationMeta struct {
	Page        int    `json:"page"`
	Size        int    `json:"size"`
	TotalItems  int64  `json:"total_items"`
	TotalPages  int    `json:"total_pages"`
	HasNext     bool   `json:"has_next"`
	HasPrevious bool   `json:"has_previous"`
	Filter      string `json:"filter"`
	Search      string `json:"search,omitempty"`
}

type PaginatedResponse[T any] struct {
	Items      []T            `json:"items"`
	Pagination PaginationMeta `json:"pagination"`
}

// ParseListQuery membaca parameter query URL (?search=...&page=1&size=10&filter=news|olds) secara seragam di semua handler.
func ParseListQuery(c *gin.Context, searchAliases ...string) (ListQuery, *AppError) {
	var fieldErrors []ValidationFieldError

	page := DefaultPage
	if rawPage := strings.TrimSpace(c.Query("page")); rawPage != "" {
		parsedPage, err := strconv.Atoi(rawPage)
		if err != nil || parsedPage < 1 {
			fieldErrors = append(fieldErrors, ValidationFieldError{
				Field:   "page",
				Message: "page harus berupa angka bulat minimal 1",
			})
		} else {
			page = parsedPage
		}
	}

	size := DefaultSize
	if rawSize := strings.TrimSpace(c.Query("size")); rawSize != "" {
		parsedSize, err := strconv.Atoi(rawSize)
		if err != nil || parsedSize < 1 || parsedSize > MaxSize {
			fieldErrors = append(fieldErrors, ValidationFieldError{
				Field:   "size",
				Message: fmt.Sprintf("size harus berupa angka bulat antara 1 sampai %d", MaxSize),
			})
		} else {
			size = parsedSize
		}
	}

	filter := strings.ToLower(strings.TrimSpace(c.DefaultQuery("filter", SortFilterNews)))
	if filter != SortFilterNews && filter != SortFilterOlds {
		fieldErrors = append(fieldErrors, ValidationFieldError{
			Field:   "filter",
			Message: "filter harus bernilai 'news' (terbaru) atau 'olds' (terlama)",
		})
	}

	if len(fieldErrors) > 0 {
		return ListQuery{}, NewValidationError(fieldErrors)
	}

	search := strings.TrimSpace(c.Query("search"))
	if search == "" {
		for _, alias := range searchAliases {
			if val := strings.TrimSpace(c.Query(alias)); val != "" {
				search = val
				break
			}
		}
	}

	return ListQuery{
		Search: search,
		Page:   page,
		Size:   size,
		Filter: filter,
	}, nil
}

func ComputeTotalPages(totalItems int64, size int) int {
	if totalItems <= 0 || size <= 0 {
		return 0
	}
	return int((totalItems + int64(size) - 1) / int64(size))
}

func NewPaginatedResponse[T any](items []T, totalItems int64, query ListQuery) PaginatedResponse[T] {
	if items == nil {
		items = []T{}
	}
	totalPages := ComputeTotalPages(totalItems, query.Size)

	return PaginatedResponse[T]{
		Items: items,
		Pagination: PaginationMeta{
			Page:        query.Page,
			Size:        query.Size,
			TotalItems:  totalItems,
			TotalPages:  totalPages,
			HasNext:     totalPages > 0 && query.Page < totalPages,
			HasPrevious: query.Page > 1,
			Filter:      query.Filter,
			Search:      query.Search,
		},
	}
}

func EscapeLikePattern(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(strings.TrimSpace(value))
}
