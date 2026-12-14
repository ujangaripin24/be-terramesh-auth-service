package delivery

import (
	"time"

	"be-terramesh-auth-service/internal/domain/entity"
)

type RegisterRequest struct {
	Username        string `json:"username" binding:"required,min=3,max=100"`
	Email           string `json:"email" binding:"required,email,max=100"`
	Password        string `json:"password" binding:"required,min=8,max=72"`
	ConfirmPassword string `json:"confirmPassword" binding:"required,eqfield=Password"`
}

type RegisterResponse struct {
	ID        string    `json:"id"`
	EventType string    `json:"event_type"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Provider  string    `json:"provider"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

func ToRegisterResponse(auth *entity.Auth) RegisterResponse {
	return RegisterResponse{
		ID:        auth.ID,
		EventType: auth.EventType,
		Username:  auth.Username,
		Email:     auth.Email,
		Role:      string(auth.Role),
		Provider:  string(auth.Provider),
		IsActive:  auth.IsActive,
		CreatedAt: auth.CreatedAt,
	}
}
