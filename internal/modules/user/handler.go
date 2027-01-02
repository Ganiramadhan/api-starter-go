package user

import (
	"context"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/ganiramadhan/starter-go/internal/constants"
	"github.com/ganiramadhan/starter-go/internal/dto"
	"github.com/ganiramadhan/starter-go/pkg/httpx"
	"github.com/ganiramadhan/starter-go/pkg/validator"
	"github.com/gofiber/fiber/v2"
)

type Handler struct {
	service   Service
	storage   PhotoUploader
	validator *validator.Validator
}

func response(u *Result) *dto.UserResponse {
	if u == nil {
		return nil
	}
	return &dto.UserResponse{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, Photo: u.Photo, PhotoURL: u.PhotoURL}
}

func createInput(r dto.CreateUserRequest) CreateInput {
	return CreateInput{Name: r.Name, Email: r.Email, Password: r.Password, Role: r.Role, Photo: r.Photo}
}

func updateInput(r dto.UpdateUserRequest) UpdateInput {
	return UpdateInput{Name: r.Name, Email: r.Email, Password: r.Password, Role: r.Role, Photo: r.Photo}
}

type PhotoUploader interface {
	Upload(context.Context, *multipart.FileHeader, string) (string, error)
	PresignedURL(context.Context, string, time.Duration) (string, error)
	Delete(context.Context, string) error
}

func NewHandler(s Service, st PhotoUploader, v *validator.Validator) *Handler {
	return &Handler{service: s, storage: st, validator: v}
}

// Me godoc
// @Summary   Get my profile
// @Tags      Users
// @Produce   json
// @Failure 400 {object} dto.APIResponse
// @Failure 401 {object} dto.APIResponse
// @Failure 422 {object} dto.APIResponse
// @Failure 500 {object} dto.APIResponse
// @Success   200  {object}  dto.APIResponse{data=dto.UserResponse}
// @Security  BearerAuth
// @Router    /api/v1/users/me [get]
func (h *Handler) Me(c *fiber.Ctx) error {
	uid, err := httpx.UserID(c)
	if err != nil {
		return err
	}
	u, err := h.service.Get(c.UserContext(), uid)
	if err != nil {
		return err
	}
	return httpx.OK(c, constants.MsgGetUser, response(u))
}

// UpdateMe godoc
// @Summary   Update my profile
// @Description Self-service profile update. The role field is silently dropped to prevent privilege escalation.
// @Tags      Users
// @Accept    json
// @Produce   json
// @Failure 400 {object} dto.APIResponse
// @Failure 401 {object} dto.APIResponse
// @Failure 422 {object} dto.APIResponse
// @Failure 500 {object} dto.APIResponse
// @Param     request  body  dto.UpdateUserRequest  true  "User data"
// @Success   200  {object}  dto.APIResponse{data=dto.UserResponse}
// @Security  BearerAuth
// @Router    /api/v1/users/me [put]
func (h *Handler) UpdateMe(c *fiber.Ctx) error {
	uid, err := httpx.UserID(c)
	if err != nil {
		return err
	}
	var req dto.UpdateUserRequest
	if err := httpx.Bind(c, h.validator, &req); err != nil {
		return err
	}
	req.Role = "" // prevent self-elevation
	if req.Photo != "" && (path.Clean(req.Photo) != req.Photo || (!strings.HasPrefix(req.Photo, "temp/users/"+uid.String()+"/") && !strings.HasPrefix(req.Photo, "users/"+uid.String()+"/"))) {
		return fiber.NewError(400, "Photo must belong to the current user")
	}
	u, err := h.service.Update(c.UserContext(), uid, updateInput(req))
	if err != nil {
		return err
	}
	return httpx.OK(c, constants.MsgUpdateUser, response(u))
}

// UploadPhoto godoc
// @Summary   Upload user photo
// @Description Uploads a content-verified image to temp/users/{current-user-id}/. Returns the object key — pass it as `photo` to PUT /users/me (or admin Create/Update) to attach it to a user.
// @Tags      Users
// @Accept    multipart/form-data
// @Produce   json
// @Failure 400 {object} dto.APIResponse
// @Failure 401 {object} dto.APIResponse
// @Failure 422 {object} dto.APIResponse
// @Failure 500 {object} dto.APIResponse
// @Param     image  formData  file  true  "Image file (jpeg/png/webp, max 5MB)"
// @Success   200  {object}  dto.APIResponse{data=dto.UploadResponse}
// @Failure   400  {object}  dto.APIResponse
// @Failure   500  {object}  dto.APIResponse
// @Security  BearerAuth
// @Router    /api/v1/users/upload-photo [post]
func (h *Handler) UploadPhoto(c *fiber.Ctx) error {
	uid, err := httpx.UserID(c)
	if err != nil {
		return err
	}
	file, err := c.FormFile("image")
	if err != nil {
		return fiber.NewError(http.StatusBadRequest, constants.ErrImageRequired)
	}

	if file.Size > constants.MaxUploadSize {
		return fiber.NewError(413, constants.ErrFileTooLarge)
	}
	src, err := file.Open()
	if err != nil {
		return fiber.NewError(400, constants.ErrInvalidFileType)
	}
	header := make([]byte, 512)
	n, readErr := src.Read(header)
	_ = src.Close()
	if readErr != nil && readErr != io.EOF {
		return fiber.NewError(400, constants.ErrInvalidFileType)
	}
	contentType := http.DetectContentType(header[:n])
	allowed := map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}
	if !allowed[contentType] {
		return fiber.NewError(400, constants.ErrInvalidFileType)
	}
	file.Header.Set("Content-Type", contentType)

	ctx := c.UserContext()
	key, err := h.storage.Upload(ctx, file, "temp/users/"+uid.String())
	if err != nil {
		return fiber.NewError(http.StatusInternalServerError, constants.ErrUploadFailed)
	}

	preview, err := h.storage.PresignedURL(ctx, key, 7*24*time.Hour)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if deleteErr := h.storage.Delete(cleanupCtx, key); deleteErr != nil {
			log.Printf("user: cleanup failed after preview error: %v", deleteErr)
		}
		return fiber.NewError(http.StatusInternalServerError, constants.ErrPreviewFailed)
	}

	return httpx.OK(c, constants.MsgUploadImage, dto.UploadResponse{
		Image:            key,
		PreviewURL:       preview,
		PreviewExpiresIn: 7 * 24 * 60 * 60,
	})
}

// DeleteMyPhoto godoc
// @Summary   Delete my photo
// @Tags      Users
// @Produce   json
// @Failure 400 {object} dto.APIResponse
// @Failure 401 {object} dto.APIResponse
// @Failure 422 {object} dto.APIResponse
// @Failure 500 {object} dto.APIResponse
// @Success   200  {object}  dto.APIResponse{data=dto.UserResponse}
// @Security  BearerAuth
// @Router    /api/v1/users/me/photo [delete]
func (h *Handler) DeleteMyPhoto(c *fiber.Ctx) error {
	uid, err := httpx.UserID(c)
	if err != nil {
		return err
	}
	u, err := h.service.DeletePhoto(c.UserContext(), uid)
	if err != nil {
		return err
	}
	return httpx.OK(c, constants.MsgDeleteUserPhoto, response(u))
}

// List godoc
// @Summary   List users (admin)
// @Tags      Users
// @Produce   json
// @Failure 400 {object} dto.APIResponse
// @Failure 401 {object} dto.APIResponse
// @Failure 422 {object} dto.APIResponse
// @Failure 500 {object} dto.APIResponse
// @Param     page   query  int     false  "Positive page number; offset must fit an integer" default(1) minimum(1)
// @Param     limit  query  int     false  "Items per page (1-100)" default(10) minimum(1) maximum(100)
// @Param     search query  string  false  "Search by name or email"
// @Success   200  {object}  dto.APIResponse{data=[]dto.UserResponse}
// @Security  BearerAuth
// @Router    /api/v1/admin/users [get]
func (h *Handler) List(c *fiber.Ctx) error {
	page, limit, err := httpx.Pagination(c)
	if err != nil {
		return err
	}
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}
	users, meta, err := h.service.List(c.UserContext(), page, limit, search)
	if err != nil {
		return err
	}
	results := make([]dto.UserResponse, 0, len(users))
	for _, u := range users {
		results = append(results, *response(&u))
	}
	return httpx.List(c, constants.MsgGetUsers, results, &dto.PaginationMeta{Page: meta.Page, Limit: meta.Limit, Total: meta.Total, TotalPages: meta.TotalPages, HasNext: meta.HasNext, HasPrevious: meta.HasPrevious})
}

// Get godoc
// @Summary   Get user by ID (admin)
// @Tags      Users
// @Produce   json
// @Failure 400 {object} dto.APIResponse
// @Failure 401 {object} dto.APIResponse
// @Failure 422 {object} dto.APIResponse
// @Failure 500 {object} dto.APIResponse
// @Param     id   path  string  true  "User UUID"
// @Success   200  {object}  dto.APIResponse{data=dto.UserResponse}
// @Failure   404  {object}  dto.APIResponse
// @Security  BearerAuth
// @Router    /api/v1/admin/users/{id} [get]
func (h *Handler) Get(c *fiber.Ctx) error {
	id, err := httpx.ParseUUID(c, "id")
	if err != nil {
		return err
	}
	u, err := h.service.Get(c.UserContext(), id)
	if err != nil {
		return err
	}
	return httpx.OK(c, constants.MsgGetUser, response(u))
}

// Create godoc
// @Summary   Create user (admin)
// @Tags      Users
// @Accept    json
// @Produce   json
// @Failure 400 {object} dto.APIResponse
// @Failure 401 {object} dto.APIResponse
// @Failure 422 {object} dto.APIResponse
// @Failure 500 {object} dto.APIResponse
// @Param     request  body  dto.CreateUserRequest  true  "User data"
// @Success   201  {object}  dto.APIResponse{data=dto.UserResponse}
// @Failure   409  {object}  dto.APIResponse
// @Security  BearerAuth
// @Router    /api/v1/admin/users [post]
func (h *Handler) Create(c *fiber.Ctx) error {
	var req dto.CreateUserRequest
	if err := httpx.Bind(c, h.validator, &req); err != nil {
		return err
	}
	u, err := h.service.Create(c.UserContext(), createInput(req))
	if err != nil {
		return err
	}
	return httpx.Created(c, constants.MsgCreateUser, response(u))
}

// Update godoc
// @Summary   Update user (admin)
// @Tags      Users
// @Accept    json
// @Produce   json
// @Failure 400 {object} dto.APIResponse
// @Failure 401 {object} dto.APIResponse
// @Failure 422 {object} dto.APIResponse
// @Failure 500 {object} dto.APIResponse
// @Param     id       path  string                 true  "User UUID"
// @Param     request  body  dto.UpdateUserRequest  true  "User data"
// @Success   200  {object}  dto.APIResponse{data=dto.UserResponse}
// @Failure   404  {object}  dto.APIResponse
// @Failure   409  {object}  dto.APIResponse
// @Security  BearerAuth
// @Router    /api/v1/admin/users/{id} [put]
func (h *Handler) Update(c *fiber.Ctx) error {
	id, err := httpx.ParseUUID(c, "id")
	if err != nil {
		return err
	}
	var req dto.UpdateUserRequest
	if err := httpx.Bind(c, h.validator, &req); err != nil {
		return err
	}
	u, err := h.service.Update(c.UserContext(), id, updateInput(req))
	if err != nil {
		return err
	}
	return httpx.OK(c, constants.MsgUpdateUser, response(u))
}

// Delete godoc
// @Summary   Delete user (admin)
// @Tags      Users
// @Produce   json
// @Failure 400 {object} dto.APIResponse
// @Failure 401 {object} dto.APIResponse
// @Failure 422 {object} dto.APIResponse
// @Failure 500 {object} dto.APIResponse
// @Param     id   path  string  true  "User UUID"
// @Success   200  {object}  dto.APIResponse
// @Failure   404  {object}  dto.APIResponse
// @Security  BearerAuth
// @Router    /api/v1/admin/users/{id} [delete]
func (h *Handler) Delete(c *fiber.Ctx) error {
	id, err := httpx.ParseUUID(c, "id")
	if err != nil {
		return err
	}
	if err := h.service.Delete(c.UserContext(), id); err != nil {
		return err
	}
	return httpx.OK(c, constants.MsgDeleteUser, nil)
}
