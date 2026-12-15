package shared

import (
	"errors"
	"net/http"
)

type ValidationFieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type AppError struct {
	StatusCode int                    `json:"-"`
	Code       string                 `json:"code"`
	Message    string                 `json:"message"`
	Details    []ValidationFieldError `json:"details,omitempty"`
	Err        error                  `json:"-"`
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// Sentinel domain errors
var (
	ErrUsernameAlreadyExists = &AppError{
		StatusCode: http.StatusConflict,
		Code:       "USERNAME_ALREADY_EXISTS",
		Message:    "Username sudah digunakan, silakan pilih username lain",
	}
	ErrEmailAlreadyExists = &AppError{
		StatusCode: http.StatusConflict,
		Code:       "EMAIL_ALREADY_EXISTS",
		Message:    "Email sudah terdaftar, silakan gunakan email lain",
	}
	ErrAccountNotActivated = &AppError{
		StatusCode: http.StatusConflict,
		Code:       "ACCOUNT_NOT_ACTIVATED",
		Message:    "Email sudah terdaftar namun akun belum diaktivasi. Silakan cek email Anda atau gunakan fitur kirim ulang aktivasi",
	}
	ErrPasswordNotMatch = &AppError{
		StatusCode: http.StatusConflict,
		Code:       "PASSWORD_NOT_MATCH",
		Message:    "Password yang dimasukkan tidak sesuai",
	}
	ErrAccountAlreadyActive = &AppError{
		StatusCode: http.StatusConflict,
		Code:       "ACCOUNT_ALREADY_ACTIVE",
		Message:    "Akun sudah aktif, tidak perlu aktivasi ulang",
	}
	ErrInvalidOrExpiredToken = &AppError{
		StatusCode: http.StatusBadRequest,
		Code:       "INVALID_OR_EXPIRED_TOKEN",
		Message:    "Token aktivasi tidak valid atau sudah kedaluwarsa (lebih dari 5 menit). Silakan minta kirim ulang aktivasi",
	}
	ErrUserNotFound = &AppError{
		StatusCode: http.StatusNotFound,
		Code:       "USER_NOT_FOUND",
		Message:    "Akun pengguna tidak ditemukan",
	}
	ErrInvalidCredentials = &AppError{
		StatusCode: http.StatusUnauthorized,
		Code:       "INVALID_CREDENTIALS",
		Message:    "Email atau password salah",
	}
	ErrMissingAuthToken = &AppError{
		StatusCode: http.StatusUnauthorized,
		Code:       "MISSING_AUTH_TOKEN",
		Message:    "Token otorisasi (Bearer token) wajib disertakan",
	}
	ErrInvalidAccessToken = &AppError{
		StatusCode: http.StatusUnauthorized,
		Code:       "INVALID_ACCESS_TOKEN",
		Message:    "Access token tidak valid",
	}
	ErrExpiredAccessToken = &AppError{
		StatusCode: http.StatusUnauthorized,
		Code:       "ACCESS_TOKEN_EXPIRED",
		Message:    "Access token sudah kedaluwarsa, silakan lakukan refresh token",
	}
	ErrRevokedAccessToken = &AppError{
		StatusCode: http.StatusUnauthorized,
		Code:       "ACCESS_TOKEN_REVOKED",
		Message:    "Sesi Anda telah berakhir atau akun login di perangkat lain, silakan login kembali",
	}
	ErrMissingRefreshToken = &AppError{
		StatusCode: http.StatusUnauthorized,
		Code:       "MISSING_REFRESH_TOKEN",
		Message:    "Refresh token tidak ditemukan, silakan login kembali",
	}
	ErrInvalidRefreshToken = &AppError{
		StatusCode: http.StatusUnauthorized,
		Code:       "INVALID_REFRESH_TOKEN",
		Message:    "Refresh token tidak valid atau sudah kedaluwarsa, silakan login kembali",
	}
	ErrSessionExpired = &AppError{
		StatusCode: http.StatusUnauthorized,
		Code:       "SESSION_EXPIRED",
		Message:    "Sesi login telah berakhir atau akun telah login di perangkat lain, silakan login kembali",
	}
	ErrAccountInactive = &AppError{
		StatusCode: http.StatusForbidden,
		Code:       "ACCOUNT_INACTIVE",
		Message:    "Akun Anda belum aktif",
	}
	ErrForbiddenAccess = &AppError{
		StatusCode: http.StatusForbidden,
		Code:       "FORBIDDEN_ACCESS",
		Message:    "Akses ditolak, role Anda tidak memiliki izin untuk mengakses endpoint ini",
	}
	ErrDatabaseUnavailable = &AppError{
		StatusCode: http.StatusServiceUnavailable,
		Code:       "DATABASE_UNAVAILABLE",
		Message:    "Layanan database sedang tidak tersedia",
	}
	ErrCacheUnavailable = &AppError{
		StatusCode: http.StatusServiceUnavailable,
		Code:       "CACHE_UNAVAILABLE",
		Message:    "Layanan cache Redis sedang tidak tersedia",
	}
)

func NewBadRequestError(code, message string, err error) *AppError {
	return &AppError{
		StatusCode: http.StatusBadRequest,
		Code:       code,
		Message:    message,
		Err:        err,
	}
}

func NewValidationError(details []ValidationFieldError) *AppError {
	return &AppError{
		StatusCode: http.StatusUnprocessableEntity,
		Code:       "VALIDATION_ERROR",
		Message:    "Validasi data gagal, periksa kembali input Anda",
		Details:    details,
	}
}

func NewConflictError(code, message string) *AppError {
	return &AppError{
		StatusCode: http.StatusConflict,
		Code:       code,
		Message:    message,
	}
}

func NewTooManyRequestsError(code, message string) *AppError {
	return &AppError{
		StatusCode: http.StatusTooManyRequests,
		Code:       code,
		Message:    message,
	}
}

func NewEmailSendError(err error) *AppError {
	return &AppError{
		StatusCode: http.StatusBadGateway,
		Code:       "EMAIL_SEND_FAILED",
		Message:    "Gagal mengirim email aktivasi, periksa konfigurasi SMTP atau coba beberapa saat lagi",
		Err:        err,
	}
}

func NewInternalError(message string, err error) *AppError {
	if message == "" {
		message = "Terjadi kesalahan internal pada server"
	}
	return &AppError{
		StatusCode: http.StatusInternalServerError,
		Code:       "INTERNAL_SERVER_ERROR",
		Message:    message,
		Err:        err,
	}
}

func AsAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}
