package entity

import "time"

type UserRole string

const (
	RoleSuperAdmin UserRole = "SUPERADMIN"
	RoleAdmin      UserRole = "ADMIN"
	RoleUser       UserRole = "USER"
	RoleGuest      UserRole = "GUEST"
)

type AuthProvider string

const (
	ProviderManual   AuthProvider = "MANUAL"
	ProviderGoogle   AuthProvider = "GOOGLE"
	ProviderFacebook AuthProvider = "FACEBOOK"
)

const (
	EventUserRegistered = "USER_REGISTERED"
	EventUserActivated  = "USER_ACTIVATED"
)

type Auth struct {
	ID        string
	EventType string
	Username  string
	Email     string
	Password  string
	Role      UserRole
	Provider  AuthProvider
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}
