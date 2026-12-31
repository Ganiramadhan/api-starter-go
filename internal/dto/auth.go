package dto

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email,max=255" example:"john@example.com"`
	Password string `json:"password" validate:"required" example:"password123"`
}

type RegisterRequest struct {
	Name     string `json:"name" validate:"required,min=2,max=120" example:"John Doe"`
	Email    string `json:"email" validate:"required,email,max=255" example:"john@example.com"`
	Password string `json:"password" validate:"required,min=6,maxbytes=72" example:"password123"`
}

type AuthResponse struct {
	Token string       `json:"token" example:"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."`
	User  UserResponse `json:"user"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required" example:"oldSecret123"`
	NewPassword     string `json:"new_password" validate:"required,min=6,maxbytes=72,nefield=CurrentPassword" example:"newSecret123"`
}
