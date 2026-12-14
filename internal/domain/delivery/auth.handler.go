package delivery

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"be-terramesh-auth-service/internal/domain/usecase"
	"be-terramesh-auth-service/internal/shared"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

type AuthHandler struct {
	authUsecase usecase.AuthUsecase
}

func NewAuthHandler(authUsecase usecase.AuthUsecase) *AuthHandler {
	return &AuthHandler{authUsecase: authUsecase}
}

func (h *AuthHandler) RegisterRoutes(r *gin.Engine) {
	authGroup := r.Group("/auth")
	{
		authGroup.POST("/register", h.Register)
	}
}

func (h *AuthHandler) Register(c *gin.Context) {
	if c.Request.Body == nil {
		shared.ErrorResponse(c, shared.NewBadRequestError(
			"EMPTY_REQUEST_BODY",
			"Request body JSON tidak boleh kosong",
			nil,
		))
		return
	}

	var req RegisterRequest
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&req); err != nil {
		shared.ErrorResponse(c, shared.ParseBindError(err))
		return
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		shared.ErrorResponse(c, shared.NewBadRequestError(
			"INVALID_JSON_SYNTAX",
			"Request body hanya boleh berisi satu objek JSON yang valid",
			err,
		))
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	var fieldErrors []shared.ValidationFieldError
	if err := binding.Validator.ValidateStruct(&req); err != nil {
		bindErr := shared.ParseBindError(err)
		if len(bindErr.Details) > 0 {
			fieldErrors = append(fieldErrors, bindErr.Details...)
		} else {
			shared.ErrorResponse(c, bindErr)
			return
		}
	}

	if len(req.Username) >= 3 && len(req.Username) <= 100 {
		if usernameErr := shared.ValidateUsernameFormat(req.Username); usernameErr != nil {
			fieldErrors = append(fieldErrors, *usernameErr)
		}
	}

	if len(req.Password) >= 8 {
		if passwordErr := shared.ValidatePasswordStrength(req.Password); passwordErr != nil {
			fieldErrors = append(fieldErrors, *passwordErr)
		}
	}

	if len(fieldErrors) > 0 {
		shared.ErrorResponse(c, shared.NewValidationError(fieldErrors))
		return
	}

	_, err := h.authUsecase.Register(c.Request.Context(), usecase.RegisterInput{
		Username:        req.Username,
		Email:           req.Email,
		Password:        req.Password,
		ConfirmPassword: req.ConfirmPassword,
	})
	if err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	shared.SuccessResponse(
		c,
		http.StatusCreated,
		"[SERVICE-AUTH] Registrasi pengguna berhasil",
		nil,
	)
}
