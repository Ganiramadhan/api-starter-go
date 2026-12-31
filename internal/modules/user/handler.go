package user

import (
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/ganiramadhan/starter-go/internal/constants"
	"github.com/ganiramadhan/starter-go/internal/dto"
	"github.com/ganiramadhan/starter-go/internal/platform/storage"
	"github.com/ganiramadhan/starter-go/pkg/httpx"
	"github.com/ganiramadhan/starter-go/pkg/validator"
	"github.com/gofiber/fiber/v2"
)

type Handler struct {
	service   Service
	storage   storage.Storage
	validator *validator.Validator
}

func NewHandler(s Service, st storage.Storage, v *validator.Validator) *Handler {
	return &Handler{service: s, storage: st, validator: v}
}

// Me godoc
// @Summary   Get my profile
// @Tags      Users
// @Produce   json
// @Param X-Response-Version header string false "Use 2 for boolean status; default retains string status"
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
	return httpx.OK(c, constants.MsgGetUser, u)
}

// UpdateMe godoc
// @Summary   Update my profile
// @Description Self-service profile update. The role field is silently dropped to prevent privilege escalation.
// @Tags      Users
// @Accept    json
// @Produce   json
// @Param X-Response-Version header string false "Use 2 for boolean status; default retains string status"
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
	u, err := h.service.Update(c.UserContext(), uid, req)
	if err != nil {
		return err
	}
	return httpx.OK(c, constants.MsgUpdateUser, u)
}

// UploadPhoto godoc
// @Summary   Upload user photo
// @Description Uploads a content-verified image to temp/users/{current-user-id}/. Returns the object key — pass it as `photo` to PUT /users/me (or admin Create/Update) to attach it to a user.
// @Tags      Users
// @Accept    multipart/form-data
// @Produce   json
// @Param X-Response-Version header string false "Use 2 for boolean status; default retains string status"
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
// @Param X-Response-Version header string false "Use 2 for boolean status; default retains string status"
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
	return httpx.OK(c, constants.MsgDeleteUserPhoto, u)
}

// List godoc
// @Summary   List users (admin)
// @Tags      Users
// @Produce   json
// @Param X-Response-Version header string false "Use 2 for boolean status; default retains string status"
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
	return httpx.List(c, constants.MsgGetUsers, users, meta)
}

// Get godoc
// @Summary   Get user by ID (admin)
// @Tags      Users
// @Produce   json
// @Param X-Response-Version header string false "Use 2 for boolean status; default retains string status"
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
	return httpx.OK(c, constants.MsgGetUser, u)
}

// Create godoc
// @Summary   Create user (admin)
// @Tags      Users
// @Accept    json
// @Produce   json
// @Param X-Response-Version header string false "Use 2 for boolean status; default retains string status"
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
	u, err := h.service.Create(c.UserContext(), req)
	if err != nil {
		return err
	}
	return httpx.Created(c, constants.MsgCreateUser, u)
}

// Update godoc
// @Summary   Update user (admin)
// @Tags      Users
// @Accept    json
// @Produce   json
// @Param X-Response-Version header string false "Use 2 for boolean status; default retains string status"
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
	u, err := h.service.Update(c.UserContext(), id, req)
	if err != nil {
		return err
	}
	return httpx.OK(c, constants.MsgUpdateUser, u)
}

// Delete godoc
// @Summary   Delete user (admin)
// @Tags      Users
// @Produce   json
// @Param X-Response-Version header string false "Use 2 for boolean status; default retains string status"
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
