package auth

import "github.com/google/uuid"

type LoginInput struct{ Email, Password string }
type RegisterInput struct{ Name, Email, Password string }
type ChangePasswordInput struct{ CurrentPassword, NewPassword string }
type UserResult struct {
	ID                uuid.UUID
	Name, Email, Role string
}
type Result struct {
	Token string
	User  UserResult
}
