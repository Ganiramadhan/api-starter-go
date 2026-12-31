package httpx

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/ganiramadhan/starter-go/internal/constants"
	"github.com/ganiramadhan/starter-go/internal/dto"
	"github.com/ganiramadhan/starter-go/pkg/validator"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const (
	LocalUserID = "userID"
	LocalEmail  = "email"
	LocalRole   = "role"
)

func UserID(c *fiber.Ctx) (uuid.UUID, error) {
	uid, ok := c.Locals(LocalUserID).(uuid.UUID)
	if !ok {
		return uuid.Nil, fiber.NewError(http.StatusUnauthorized, constants.ErrUnauthorized)
	}
	return uid, nil
}

func Role(c *fiber.Ctx) string {
	r, _ := c.Locals(LocalRole).(string)
	return r
}

func Bind(c *fiber.Ctx, v *validator.Validator, dst any) error {
	media, _, err := mime.ParseMediaType(c.Get(fiber.HeaderContentType))
	if err != nil || media != "application/json" {
		return fiber.ErrUnsupportedMediaType
	}
	decoder := json.NewDecoder(bytes.NewReader(c.Body()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return fiber.NewError(http.StatusBadRequest, constants.ErrInvalidRequest)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fiber.NewError(http.StatusBadRequest, constants.ErrInvalidRequest)
	}
	if bytes.Equal(bytes.TrimSpace(c.Body()), []byte("null")) {
		return fiber.ErrBadRequest
	}
	if normalized, ok := dst.(interface{ Normalize() }); ok {
		normalized.Normalize()
	}
	if v == nil {
		return nil
	}
	if err := v.Struct(dst); err != nil {
		if ve, ok := validator.AsValidation(err); ok {
			fe := fiber.NewError(http.StatusUnprocessableEntity, ve.Error())
			c.Locals(localValidationKey, ve)
			return fe
		}
		return fiber.NewError(http.StatusBadRequest, err.Error())
	}
	return nil
}

func ParseUUID(c *fiber.Ctx, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params(param))
	if err != nil {
		return uuid.Nil, fiber.NewError(http.StatusBadRequest, constants.ErrInvalidUUID)
	}
	return id, nil
}

func OK(c *fiber.Ctx, msg string, data any) error {
	return write(c, http.StatusOK, "success", msg, data, nil)
}

func Created(c *fiber.Ctx, msg string, data any) error {
	return write(c, http.StatusCreated, "success", msg, data, nil)
}

func List(c *fiber.Ctx, msg string, data any, meta *dto.PaginationMeta) error {
	return write(c, http.StatusOK, "success", msg, data, meta)
}

func write(c *fiber.Ctx, code int, status, msg string, data any, meta *dto.PaginationMeta) error {
	return Respond(c, dto.APIResponse{
		Status:  status,
		Code:    code,
		Message: msg,
		Data:    data,
		Meta:    meta,
	})
}

const localValidationKey = "_httpx_validation"

func ValidationFromCtx(c *fiber.Ctx) *validator.ValidationError {
	if v, ok := c.Locals(localValidationKey).(*validator.ValidationError); ok {
		return v
	}
	return nil
}

func Respond(c *fiber.Ctx, response dto.APIResponse) error {
	c.Vary("X-Response-Version")
	if response.Code == fiber.StatusNoContent {
		return c.SendStatus(response.Code)
	}
	if c.Get("X-Response-Version") == "2" {
		return c.Status(response.Code).JSON(dto.BooleanResponse{
			Status: response.Code < 400, Code: response.Code, Message: response.Message,
			Data: response.Data, Meta: response.Meta,
		})
	}
	return c.Status(response.Code).JSON(response)
}

func Pagination(c *fiber.Ctx) (int, int, error) {
	values := []int{1, 10}
	for i, key := range []string{"page", "limit"} {
		if !c.Request().URI().QueryArgs().Has(key) {
			continue
		}
		n, err := strconv.Atoi(c.Query(key))
		if err != nil || n < 1 {
			return 0, 0, fiber.NewError(400, "Invalid pagination")
		}
		values[i] = n
	}
	if values[1] > 100 || values[0]-1 > int(^uint(0)>>1)/values[1] {
		return 0, 0, fiber.NewError(400, "Invalid pagination")
	}
	return values[0], values[1], nil
}
