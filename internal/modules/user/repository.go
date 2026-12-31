package user

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/ganiramadhan/starter-go/internal/domain"
	"github.com/ganiramadhan/starter-go/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type Repository interface {
	FindAll(ctx context.Context, page, limit int, search string) ([]domain.User, int64, error)
	FindByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	Create(ctx context.Context, u *domain.User) error
	Update(ctx context.Context, u *domain.User) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) FindAll(ctx context.Context, page, limit int, search string) ([]domain.User, int64, error) {
	users := make([]domain.User, 0)
	var records []database.UserModel
	var total int64
	if page < 1 || limit < 1 || limit > 100 || page-1 > int(^uint(0)>>1)/limit {
		return nil, 0, domain.ErrInvalidInput
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&database.UserModel{})
		if term := strings.TrimSpace(search); term != "" {
			q = q.Where("name ILIKE ? OR email ILIKE ?", "%"+term+"%", "%"+term+"%")
		}
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		return q.Order("created_at DESC, id DESC").Limit(limit).Offset((page - 1) * limit).Find(&records).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	for _, record := range records {
		users = append(users, record.Domain())
	}
	return users, total, err
}

func (r *repository) FindByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	var u database.UserModel
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&u).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	result := u.Domain()
	return &result, nil
}

func (r *repository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	var u database.UserModel
	if err := r.db.WithContext(ctx).Where("email = ?", email).First(&u).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	result := u.Domain()
	return &result, nil
}

func (r *repository) Create(ctx context.Context, u *domain.User) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if u.CreatedAt.IsZero() {
		u.CreatedAt = now
	}
	if u.UpdatedAt.IsZero() {
		u.UpdatedAt = now
	}
	record := database.UserRecord(*u)
	if err := r.db.WithContext(ctx).Create(&record).Error; err != nil {
		return translateError(err)
	}
	*u = record.Domain()
	return nil
}

func (r *repository) Update(ctx context.Context, u *domain.User) error {
	previous := u.UpdatedAt
	next := time.Now().UTC().Truncate(time.Microsecond)
	if !next.After(previous) {
		next = previous.Add(time.Microsecond)
	}
	result := r.db.WithContext(ctx).Model(&database.UserModel{}).Where("id = ? AND updated_at = ?", u.ID, previous).
		Updates(map[string]any{"name": u.Name, "email": u.Email, "password": u.Password, "role": u.Role, "photo": u.Photo, "updated_at": next})
	if result.Error != nil {
		return translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		if _, err := r.FindByID(ctx, u.ID); err != nil {
			return err
		}
		return domain.ErrConflict
	}
	u.UpdatedAt = next
	return nil
}

func (r *repository) Delete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Where("id = ?", id).Delete(&database.UserModel{})
	if result.Error != nil {
		return translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func translateError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrAlreadyExists
	}
	return err
}
