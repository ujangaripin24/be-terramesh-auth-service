package entity

import "time"

type UserRole string
type AuthProvider string

const (
	RoleSuperAdmin UserRole = "SUPERADMIN"
	RoleAdmin      UserRole = "ADMIN"
	RoleUser       UserRole = "USER"
	RoleGuest      UserRole = "GUEST"
)

const (
	ProviderManual   AuthProvider = "MANUAL"
	ProviderGoogle   AuthProvider = "GOOGLE"
	ProviderFacebook AuthProvider = "FACEBOOK"
)

const (
	EventUserRegistered        = "USER_REGISTERED"
	EventUserActivated         = "USER_ACTIVATED"
	EventUserRoleUpdated       = "USER_ROLE_UPDATED"
	UserActivatedSchemaVersion = 1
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

// UserActivatedEventData adalah payload bersih (tanpa password) yang dikirim ke service lain saat user sah aktif.
type UserActivatedEventData struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Provider  string    `json:"provider"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// UserRoleUpdatedEventData adalah payload sinkronisasi perubahan role user dari user-service ke auth-service.
type UserRoleUpdatedEventData struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Provider  string    `json:"provider"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
