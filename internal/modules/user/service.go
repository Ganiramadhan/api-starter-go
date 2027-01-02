package user

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path"
	"strings"
	"time"

	"github.com/ganiramadhan/starter-go/internal/domain"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	photoURLTTL         = 24 * time.Hour
	uploadFolderUserTmp = "temp/users"
	userPhotoTemplate   = "users/%s/%s"
)

type Service interface {
	List(ctx context.Context, page, limit int, search string) ([]Result, *Page, error)
	Get(ctx context.Context, id uuid.UUID) (*Result, error)
	Create(ctx context.Context, req CreateInput) (*Result, error)
	Update(ctx context.Context, id uuid.UUID, req UpdateInput) (*Result, error)
	Delete(ctx context.Context, id uuid.UUID) error
	DeletePhoto(ctx context.Context, id uuid.UUID) (*Result, error)
}

type service struct {
	repo    domain.UserRepository
	storage PhotoStorage
}

// PhotoStorage is the object storage port required by user use cases.
type PhotoStorage interface {
	Copy(context.Context, string, string) error
	Delete(context.Context, string) error
	PresignedURL(context.Context, string, time.Duration) (string, error)
}

func NewService(r domain.UserRepository, s PhotoStorage) Service {
	return &service{repo: r, storage: s}
}

func (s *service) List(ctx context.Context, page, limit int, search string) ([]Result, *Page, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	users, total, err := s.repo.FindAll(ctx, page, limit, search)
	if err != nil {
		return nil, nil, err
	}
	out := make([]Result, 0, len(users))
	for _, u := range users {
		out = append(out, s.toResponse(ctx, u))
	}
	return out, newPage(page, limit, total), nil
}

func (s *service) Get(ctx context.Context, id uuid.UUID) (*Result, error) {
	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	r := s.toResponse(ctx, *u)
	return &r, nil
}

func (s *service) Create(ctx context.Context, req CreateInput) (*Result, error) {
	if req.Photo != "" && !validTemporaryPhoto(req.Photo) {
		return nil, domain.ErrInvalidInput
	}
	if existing, err := s.repo.FindByEmail(ctx, req.Email); err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	} else if existing != nil {
		return nil, domain.ErrAlreadyExists
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	role := req.Role
	if role == "" {
		role = "user"
	}
	u := domain.User{
		ID:       uuid.New(),
		Name:     req.Name,
		Email:    req.Email,
		Photo:    req.Photo,
		Password: string(hashed),
		Role:     role,
	}

	copied := false
	if strings.HasPrefix(u.Photo, uploadFolderUserTmp+"/") {
		permanent := buildUserPhotoKey(u.ID, u.Photo)
		if err := s.storage.Copy(ctx, u.Photo, permanent); err != nil {
			return nil, fmt.Errorf("user: promote photo: %w", err)
		}
		u.Photo = permanent
		copied = true
	}

	if err := s.repo.Create(ctx, &u); err != nil {
		if copied {
			s.cleanupPhoto(u.Photo)
		}
		return nil, err
	}
	if copied {
		s.cleanupPhoto(req.Photo)
	}

	r := s.toResponse(ctx, u)
	return &r, nil
}

func (s *service) Update(ctx context.Context, id uuid.UUID, req UpdateInput) (*Result, error) {
	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != "" {
		u.Name = req.Name
	}
	if req.Email != "" {
		if existing, err := s.repo.FindByEmail(ctx, req.Email); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		} else if existing != nil && existing.ID != id {
			return nil, domain.ErrAlreadyExists
		}
		if req.Email != u.Email {
			u.TokenVersion++
		}
		u.Email = req.Email
	}
	if req.Password != "" {
		hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		u.Password = string(hashed)
		u.TokenVersion++
	}
	if req.Role != "" {
		if req.Role != u.Role {
			u.TokenVersion++
		}
		u.Role = req.Role
	}

	oldPhoto := u.Photo
	newPhoto := req.Photo
	if newPhoto != "" && newPhoto != oldPhoto && !validTemporaryPhoto(newPhoto) {
		return nil, domain.ErrInvalidInput
	}
	promoted := false
	if newPhoto != "" && strings.HasPrefix(newPhoto, uploadFolderUserTmp+"/") {
		permanent := buildUserPhotoKey(u.ID, newPhoto)
		if err := s.storage.Copy(ctx, newPhoto, permanent); err != nil {
			return nil, fmt.Errorf("user: promote photo: %w", err)
		}
		newPhoto = permanent
		promoted = true
	}
	if newPhoto != "" {
		u.Photo = newPhoto
	}

	if err := s.repo.Update(ctx, u); err != nil {
		if promoted {
			s.cleanupPhoto(newPhoto)
		}
		return nil, err
	}
	if promoted {
		s.cleanupPhoto(req.Photo)
	}

	if newPhoto != "" && oldPhoto != "" && oldPhoto != newPhoto {
		s.cleanupPhoto(oldPhoto)
	}

	r := s.toResponse(ctx, *u)
	return &r, nil
}

func (s *service) Delete(ctx context.Context, id uuid.UUID) error {
	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id, u.UpdatedAt); err != nil {
		return err
	}
	if u.Photo != "" {
		s.cleanupPhoto(u.Photo)
	}
	return nil
}

func (s *service) DeletePhoto(ctx context.Context, id uuid.UUID) (*Result, error) {
	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if u.Photo == "" {
		r := s.toResponse(ctx, *u)
		return &r, nil
	}
	oldPhoto := u.Photo
	u.Photo = ""
	if err := s.repo.Update(ctx, u); err != nil {
		return nil, err
	}
	s.cleanupPhoto(oldPhoto)

	r := s.toResponse(ctx, *u)
	return &r, nil
}

func (s *service) toResponse(ctx context.Context, u domain.User) Result {
	resp := Result{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, Photo: u.Photo}
	if u.Photo != "" {
		if url, err := s.storage.PresignedURL(ctx, u.Photo, photoURLTTL); err == nil {
			resp.PhotoURL = url
		}
	}
	return resp
}

func buildUserPhotoKey(id uuid.UUID, srcKey string) string {
	filename := srcKey[strings.LastIndex(srcKey, "/")+1:]
	return fmt.Sprintf(userPhotoTemplate, id.String(), uuid.NewString()+"-"+filename)
}

func validTemporaryPhoto(key string) bool {
	return path.Clean(key) == key && strings.HasPrefix(key, uploadFolderUserTmp+"/") &&
		len(strings.Split(key, "/")) == 4 && key != uploadFolderUserTmp+"/"
}

// Cleanup after a database decision must not be canceled with the HTTP request.
func (s *service) cleanupPhoto(key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.storage.Delete(ctx, key); err != nil {
		log.Printf("user: failed to delete photo %q: %v", key, err)
	}
}
