package dto

type APIResponse struct {
	Status  bool            `json:"status" example:"true"`
	Code    int             `json:"code" example:"200"`
	Message string          `json:"message" example:"Success"`
	Data    interface{}     `json:"data"`
	Meta    *PaginationMeta `json:"meta,omitempty"`
}

type PaginationMeta struct {
	Page        int   `json:"page" example:"1"`
	Limit       int   `json:"limit" example:"10"`
	Total       int64 `json:"total" example:"100"`
	TotalPages  int64 `json:"total_pages" example:"10"`
	HasNext     bool  `json:"has_next" example:"true"`
	HasPrevious bool  `json:"has_previous" example:"false"`
}
