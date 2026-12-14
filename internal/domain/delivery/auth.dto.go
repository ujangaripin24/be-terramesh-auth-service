package delivery

import (
	"time"

	"be-terramesh-auth-service/internal/domain/entity"
)

type RegisterRequest struct {
	Username        string `json:"username" binding:"required,min=3,max=100"`
	Email           string `json:"email" binding:"required,email,max=100"`
	Password        string `json:"password" binding:"required,min=8,max=72"`
	ConfirmPassword string `json:"confirm_password" binding:"required,eqfield=Password"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email,max=100"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

type ResendActivationRequest struct {
	Email string `json:"email" binding:"required,email,max=100"`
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

type ActivationResponse struct {
	ID        string    `json:"id"`
	EventType string    `json:"event_type"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Provider  string    `json:"provider"`
	IsActive  bool      `json:"is_active"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ResendActivationResponse struct {
	Email            string `json:"email"`
	ExpiresInSeconds int    `json:"expires_in_seconds"`
}

type LoginResponse struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Provider string `json:"provider"`
	IsActive bool   `json:"is_active"`
}

func ToLoginResponse(auth *entity.Auth) LoginResponse {
	return LoginResponse{
		ID:       auth.ID,
		Username: auth.Username,
		Email:    auth.Email,
		Role:     string(auth.Role),
		Provider: string(auth.Provider),
		IsActive: auth.IsActive,
	}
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

func ToActivationResponse(auth *entity.Auth) ActivationResponse {
	return ActivationResponse{
		ID:        auth.ID,
		EventType: auth.EventType,
		Username:  auth.Username,
		Email:     auth.Email,
		Role:      string(auth.Role),
		Provider:  string(auth.Provider),
		IsActive:  auth.IsActive,
		UpdatedAt: auth.UpdatedAt,
	}
}
