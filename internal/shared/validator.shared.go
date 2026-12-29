package shared

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

var (
	uuidRegex     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
)

func init() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		v.RegisterTagNameFunc(func(fld reflect.StructField) string {
			name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
			if name == "-" {
				return ""
			}
			if name == "" {
				return strings.ToLower(fld.Name)
			}
			return name
		})
	}
}

func IsValidUUID(value string) bool {
	return uuidRegex.MatchString(strings.TrimSpace(value))
}

// DecodeStrictJSON membaca request body JSON secara ketat (menolak unknown field dan JSON ganda).
func DecodeStrictJSON(c *gin.Context, dst any) *AppError {
	if c.Request.Body == nil {
		return NewBadRequestError(
			"EMPTY_REQUEST_BODY",
			"Request body JSON tidak boleh kosong",
			nil,
		)
	}

	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return ParseBindError(err)
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return NewBadRequestError(
			"INVALID_JSON_SYNTAX",
			"Request body hanya boleh berisi satu objek JSON yang valid",
			err,
		)
	}

	return nil
}

// ValidateStruct memvalidasi tag binding:"..." menggunakan engine validator/v10 Gin.
func ValidateStruct(dst any) *AppError {
	if err := binding.Validator.ValidateStruct(dst); err != nil {
		return ParseBindError(err)
	}
	return nil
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
			field := fe.Field()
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

func formatValidationMessage(field string, fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s wajib diisi", field)
	case "email":
		return "format email tidak valid"
	case "uuid":
		return fmt.Sprintf("%s harus berformat UUID yang valid", field)
	case "url":
		return fmt.Sprintf("%s harus berformat URL yang valid", field)
	case "numeric":
		return fmt.Sprintf("%s harus berupa angka", field)
	case "latitude":
		return fmt.Sprintf("%s harus berupa koordinat latitude yang valid (-90 s/d 90)", field)
	case "longitude":
		return fmt.Sprintf("%s harus berupa koordinat longitude yang valid (-180 s/d 180)", field)
	case "oneof":
		return fmt.Sprintf("%s harus salah satu dari: %s", field, fe.Param())
	case "min":
		return fmt.Sprintf("%s minimal %s", field, fe.Param())
	case "max":
		return fmt.Sprintf("%s maksimal %s", field, fe.Param())
	case "eqfield":
		if field == "confirm_password" || field == "confirmPassword" {
			return "konfirmasi password tidak cocok dengan password"
		}
		return fmt.Sprintf("%s harus sama dengan %s", field, strings.ToLower(fe.Param()))
	default:
		return fmt.Sprintf("%s tidak memenuhi aturan validasi (%s)", field, fe.Tag())
	}
}
