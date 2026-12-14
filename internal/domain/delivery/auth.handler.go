package delivery

import (
	"encoding/json"
	"io"
	"log"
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
		authGroup.GET("/activation", h.Activate)
		authGroup.POST("/resend-activation", h.ResendActivation)
		authGroup.POST("/login", h.Login)
	}
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := decodeStrictJSON(c, &req); err != nil {
		shared.ErrorResponse(c, err)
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

	log.Printf("[auth.handler] activatedUser: %v", req.Email)

	if len(req.Username) >= 3 && len(req.Username) <= 100 {
		if usernameErr := shared.ValidateUsernameFormat(req.Username); usernameErr != nil {
			fieldErrors = append(fieldErrors, *usernameErr)
		}
	}

	log.Printf("[auth.handler] activatedUser: %v", req.Username)

	if len(req.Password) >= 8 {
		if passwordErr := shared.ValidatePasswordStrength(req.Password); passwordErr != nil {
			fieldErrors = append(fieldErrors, *passwordErr)
		}
	}

	log.Printf("[auth.handler] activatedUser: %v", req.Password)

	if len(fieldErrors) > 0 {
		shared.ErrorResponse(c, shared.NewValidationError(fieldErrors))
		return
	}

	createdUser, err := h.authUsecase.Register(c.Request.Context(), usecase.RegisterInput{
		Username:        req.Username,
		Email:           req.Email,
		Password:        req.Password,
		ConfirmPassword: req.ConfirmPassword,
	})

	log.Printf("[auth.handler] activatedUser: %v", req.ConfirmPassword)

	log.Printf("[auth.handler] activatedUser: %v", createdUser)

	if err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	shared.SuccessResponse(
		c,
		http.StatusCreated,
		"[SERVICE-AUTH] Registrasi berhasil. Silakan cek email Anda untuk aktivasi akun (berlaku 5 menit)",
		nil,
	)
}

func (h *AuthHandler) Activate(c *gin.Context) {
	token := c.Query("token")

	activatedUser, err := h.authUsecase.ActivateAccount(c.Request.Context(), token)
	log.Printf("[auth.handler] activatedUser: %v", activatedUser)
	if err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Aktivasi akun berhasil, akun Anda kini sudah aktif",
		nil,
	)
}

func (h *AuthHandler) ResendActivation(c *gin.Context) {
	var req ResendActivationRequest
	if err := decodeStrictJSON(c, &req); err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	log.Printf("[auth.handler] data email: %s", req.Email)

	if err := binding.Validator.ValidateStruct(&req); err != nil {
		shared.ErrorResponse(c, shared.ParseBindError(err))
		return
	}

	result, err := h.authUsecase.ResendActivation(c.Request.Context(), req.Email)
	log.Printf("[auth.handler] data result: %v", result)
	if err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Email aktivasi baru berhasil dikirim, berlaku selama 5 menit",
		nil,
	)
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := decodeStrictJSON(c, &req); err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	if err := binding.Validator.ValidateStruct(&req); err != nil {
		shared.ErrorResponse(c, shared.ParseBindError(err))
		return
	}

	result, err := h.authUsecase.Login(c.Request.Context(), usecase.LoginInput{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	log.Printf("[auth.handler] Login berhasil untuk user ID: %s", result.ID)

	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Login berhasil",
		ToLoginResponse(result),
	)
}

func decodeStrictJSON(c *gin.Context, dst any) *shared.AppError {
	if c.Request.Body == nil {
		return shared.NewBadRequestError(
			"EMPTY_REQUEST_BODY",
			"Request body JSON tidak boleh kosong",
			nil,
		)
	}

	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return shared.ParseBindError(err)
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return shared.NewBadRequestError(
			"INVALID_JSON_SYNTAX",
			"Request body hanya boleh berisi satu objek JSON yang valid",
			err,
		)
	}

	return nil
}
