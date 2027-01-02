package database

import (
	"time"

	"github.com/ganiramadhan/starter-go/internal/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type UserModel struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey"`
	Name         string    `gorm:"type:varchar(255);not null"`
	Email        string    `gorm:"type:varchar(255);not null"`
	Photo        string    `gorm:"type:varchar(500)"`
	Password     string    `gorm:"type:varchar(255);not null"`
	Role         string    `gorm:"type:varchar(50);not null;default:'user'"`
	TokenVersion int64     `gorm:"not null;default:0"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    gorm.DeletedAt `gorm:"index:idx_users_deleted_at"`
}

func (UserModel) TableName() string { return "users" }

func UserRecord(u domain.User) UserModel {
	record := UserModel{ID: u.ID, Name: u.Name, Email: u.Email, Photo: u.Photo, Password: u.Password, Role: u.Role, TokenVersion: u.TokenVersion, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt}
	if u.DeletedAt != nil {
		record.DeletedAt = gorm.DeletedAt{Time: *u.DeletedAt, Valid: true}
	}
	return record
}
func (u UserModel) Domain() domain.User {
	result := domain.User{ID: u.ID, Name: u.Name, Email: u.Email, Photo: u.Photo, Password: u.Password, Role: u.Role, TokenVersion: u.TokenVersion, CreatedAt: u.CreatedAt.UTC(), UpdatedAt: u.UpdatedAt.UTC()}
	if u.DeletedAt.Valid {
		timestamp := u.DeletedAt.Time.UTC()
		result.DeletedAt = &timestamp
	}
	return result
}
