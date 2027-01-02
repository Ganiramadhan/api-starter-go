package user

import "github.com/google/uuid"

type CreateInput struct{ Name, Email, Password, Role, Photo string }
type UpdateInput struct{ Name, Email, Password, Role, Photo string }
type Result struct {
	ID                                 uuid.UUID
	Name, Email, Role, Photo, PhotoURL string
}
type Page struct {
	Page, Limit          int
	Total, TotalPages    int64
	HasNext, HasPrevious bool
}

func newPage(number, limit int, total int64) *Page {
	pages := int64(0)
	if limit > 0 {
		pages = total / int64(limit)
		if total%int64(limit) != 0 {
			pages++
		}
	}
	return &Page{Page: number, Limit: limit, Total: total, TotalPages: pages, HasNext: int64(number) < pages, HasPrevious: number > 1}
}
