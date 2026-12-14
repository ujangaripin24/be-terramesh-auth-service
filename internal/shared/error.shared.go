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
	ErrDatabaseUnavailable = &AppError{
		StatusCode: http.StatusServiceUnavailable,
		Code:       "DATABASE_UNAVAILABLE",
		Message:    "Layanan database sedang tidak tersedia",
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
