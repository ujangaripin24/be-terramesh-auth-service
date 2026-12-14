package shared

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"

	"github.com/go-playground/validator/v10"
)

var usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

var jsonFieldLabels = map[string]string{
	"Username":        "username",
	"Email":           "email",
	"Password":        "password",
	"ConfirmPassword": "confirmPassword",
}

func ParseBindError(err error) *AppError {
	if err == nil {
		return nil
	}

	if errors.Is(err, io.EOF) {
		return NewBadRequestError(
			"EMPTY_REQUEST_BODY",
			"Request body JSON tidak boleh kosong",
			err,
		)
	}

	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return NewBadRequestError(
			"INVALID_JSON_SYNTAX",
			fmt.Sprintf("Format JSON tidak valid pada posisi karakter %d", syntaxErr.Offset),
			err,
		)
	}

	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		fieldName := typeErr.Field
		if fieldName == "" {
			fieldName = "body"
		}
		return NewBadRequestError(
			"INVALID_FIELD_TYPE",
			fmt.Sprintf("Tipe data pada field '%s' tidak sesuai (harus berupa %s)", fieldName, typeErr.Type.String()),
			err,
		)
	}

	var validationErrs validator.ValidationErrors
	if errors.As(err, &validationErrs) {
		details := make([]ValidationFieldError, 0, len(validationErrs))
		for _, fe := range validationErrs {
			field := mapFieldName(fe.Field())
			details = append(details, ValidationFieldError{
				Field:   field,
				Message: formatValidationMessage(field, fe),
			})
		}
		return NewValidationError(details)
	}

	if strings.Contains(err.Error(), "unknown field") {
		return NewBadRequestError(
			"UNKNOWN_JSON_FIELD",
			fmt.Sprintf("Terdapat field JSON yang tidak dikenali: %s", err.Error()),
			err,
		)
	}

	return NewBadRequestError(
		"INVALID_REQUEST_PAYLOAD",
		"Format request tidak valid",
		err,
	)
}

func ValidateUsernameFormat(username string) *ValidationFieldError {
	if !usernameRegex.MatchString(username) {
		return &ValidationFieldError{
			Field:   "username",
			Message: "username hanya boleh mengandung huruf, angka, titik (.), garis bawah (_), atau strip (-)",
		}
	}
	return nil
}

func ValidatePasswordStrength(password string) *ValidationFieldError {
	if len([]byte(password)) > 72 {
		return &ValidationFieldError{
			Field:   "password",
			Message: "password maksimal 72 karakter",
		}
	}

	var hasLetter, hasDigit bool
	for _, r := range password {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if unicode.IsDigit(r) {
			hasDigit = true
		}
	}

	if !hasLetter || !hasDigit {
		return &ValidationFieldError{
			Field:   "password",
			Message: "password harus mengandung kombinasi huruf dan angka",
		}
	}

	return nil
}

func mapFieldName(structField string) string {
	if label, ok := jsonFieldLabels[structField]; ok {
		return label
	}
	return strings.ToLower(structField)
}

func formatValidationMessage(field string, fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s wajib diisi", field)
	case "email":
		return "format email tidak valid"
	case "min":
		return fmt.Sprintf("%s minimal %s karakter", field, fe.Param())
	case "max":
		return fmt.Sprintf("%s maksimal %s karakter", field, fe.Param())
	case "eqfield":
		if field == "confirmPassword" {
			return "konfirmasi password tidak cocok dengan password"
		}
		return fmt.Sprintf("%s harus sama dengan %s", field, strings.ToLower(fe.Param()))
	default:
		return fmt.Sprintf("%s tidak memenuhi aturan validasi (%s)", field, fe.Tag())
	}
}
