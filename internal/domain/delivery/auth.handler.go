package delivery

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"be-terramesh-auth-service/internal/config"
	"be-terramesh-auth-service/internal/domain/usecase"
	"be-terramesh-auth-service/internal/shared"
	interceptor "be-terramesh-auth-service/internal/shared/interceptor"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

const (
	RefreshTokenCookieName = "refresh_token"
	RefreshTokenCookiePath = "/auth"
	ClientTypeHeaderName   = "X-Client-Type"
)

type AuthHandler struct {
	authUsecase    usecase.AuthUsecase
	authMiddleware gin.HandlerFunc
	cookieSecure   bool
	cookieDomain   string
}

func NewAuthHandler(
	authUsecase usecase.AuthUsecase,
	authMiddleware gin.HandlerFunc,
	tokenCfg *config.TokenConfig,
) *AuthHandler {
	var cookieSecure bool
	var cookieDomain string
	if tokenCfg != nil {
		cookieSecure = tokenCfg.CookieSecure
		cookieDomain = tokenCfg.CookieDomain
	}

	return &AuthHandler{
		authUsecase:    authUsecase,
		authMiddleware: authMiddleware,
		cookieSecure:   cookieSecure,
		cookieDomain:   cookieDomain,
	}
}

func (h *AuthHandler) RegisterRoutes(r *gin.Engine) {
	authGroup := r.Group("/auth")
	{
		authGroup.POST("/register", h.Register)
		authGroup.GET("/activation", h.Activate)
		authGroup.POST("/resend-activation", h.ResendActivation)
		authGroup.POST("/login", h.Login)
		authGroup.POST("/refresh", h.RefreshToken)
		authGroup.POST("/logout", h.Logout)
		authGroup.GET("/profile", h.authMiddleware, h.GetProfile)
		authGroup.GET("/adminonly", h.authMiddleware, interceptor.RequireRoles(interceptor.RoleAdmin), h.AdminOnly)
		authGroup.GET("/superadminonly", h.authMiddleware, interceptor.RequireRoles(interceptor.RoleSuperAdmin), h.SuperadminOnly)
		authGroup.GET("/superandadmin", h.authMiddleware, interceptor.RequireRoles(interceptor.RoleSuperAdmin, interceptor.RoleAdmin), h.AdminAndSuperadminOnly)
		authGroup.GET("/useronly", h.authMiddleware, interceptor.RequireRoles(interceptor.RoleUser), h.UserOnly)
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
		"[SERVICE-AUTH] Registrasi berhasil. Silakan cek email Anda untuk aktivasi akun (berlaku 5 menit)",
		nil,
	)
}

func (h *AuthHandler) Activate(c *gin.Context) {
	token := c.Query("token")

	_, err := h.authUsecase.ActivateAccount(c.Request.Context(), token)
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

	if err := binding.Validator.ValidateStruct(&req); err != nil {
		shared.ErrorResponse(c, shared.ParseBindError(err))
		return
	}

	_, err := h.authUsecase.ResendActivation(c.Request.Context(), req.Email)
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
	clientType, clientErr := interceptor.ParseClientType(c.GetHeader(ClientTypeHeaderName))
	if clientErr != nil {
		shared.ErrorResponse(c, clientErr)
		return
	}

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
		Email:      req.Email,
		Password:   req.Password,
		ClientType: clientType,
	})
	if err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	log.Printf("[auth.handler] Login berhasil untuk user ID: %s (client: %s)", result.User.ID, result.ClientType)

	if result.ClientType == interceptor.ClientTypeMobile {
		shared.SuccessResponse(
			c,
			http.StatusOK,
			"[SERVICE-AUTH] Login berhasil",
			MobileLoginResponse{
				AccessToken:  result.AccessToken,
				RefreshToken: result.RefreshToken,
				TokenType:    "Bearer",
				ExpiresIn:    result.AccessExpiresIn,
			},
		)
		return
	}

	h.setRefreshTokenCookie(c, result.RefreshToken, result.RefreshMaxAge)
	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Login berhasil",
		WebLoginResponse{
			AccessToken: result.AccessToken,
			ExpiresIn:   result.AccessExpiresIn,
		},
	)
}

func (h *AuthHandler) GetProfile(c *gin.Context) {
	userID := interceptor.GetUserIDFromContext(c)

	user, err := h.authUsecase.GetProfile(c.Request.Context(), userID)
	if err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Data profil pengguna berhasil diambil",
		ToProfileResponse(user),
	)
}

func (h *AuthHandler) RefreshToken(c *gin.Context) {
	clientType, clientErr := interceptor.ParseClientType(c.GetHeader(ClientTypeHeaderName))
	if clientErr != nil {
		shared.ErrorResponse(c, clientErr)
		return
	}

	var rawRefreshToken string

	if clientType == interceptor.ClientTypeMobile {
		var req RefreshTokenRequest
		if err := decodeStrictJSON(c, &req); err != nil {
			shared.ErrorResponse(c, err)
			return
		}
		if err := binding.Validator.ValidateStruct(&req); err != nil {
			shared.ErrorResponse(c, shared.ParseBindError(err))
			return
		}
		rawRefreshToken = strings.TrimSpace(req.RefreshToken)
	} else {
		cookieToken, err := c.Cookie(RefreshTokenCookieName)
		if err != nil || strings.TrimSpace(cookieToken) == "" {
			shared.ErrorResponse(c, shared.ErrMissingRefreshToken)
			return
		}
		rawRefreshToken = strings.TrimSpace(cookieToken)
	}

	result, err := h.authUsecase.RefreshToken(c.Request.Context(), rawRefreshToken, clientType)
	if err != nil {
		if clientType == interceptor.ClientTypeWeb {
			h.clearRefreshTokenCookie(c)
		}
		shared.ErrorResponse(c, err)
		return
	}

	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Access token berhasil diperbarui",
		RefreshTokenResponse{
			AccessToken: result.AccessToken,
			ExpiresIn:   result.AccessExpiresIn,
		},
	)
}

func (h *AuthHandler) SuperadminOnly(c *gin.Context) {
	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Superadmin only",
		nil,
	)
}

func (h *AuthHandler) AdminOnly(c *gin.Context) {
	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Admin only",
		nil,
	)
}

func (h *AuthHandler) AdminAndSuperadminOnly(c *gin.Context) {
	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Admin and superadmin only",
		nil,
	)
}

func (h *AuthHandler) UserOnly(c *gin.Context) {
	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] User only",
		nil,
	)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	clientType, clientErr := interceptor.ParseClientType(c.GetHeader(ClientTypeHeaderName))
	if clientErr != nil {
		shared.ErrorResponse(c, clientErr)
		return
	}

	rawAccessToken := interceptor.ExtractBearerToken(c.GetHeader("Authorization"))
	var rawRefreshToken string

	if clientType == interceptor.ClientTypeMobile {
		if c.Request.Body != nil {
			var req LogoutRequest
			dec := json.NewDecoder(c.Request.Body)
			dec.DisallowUnknownFields()
			if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
				shared.ErrorResponse(c, shared.ParseBindError(err))
				return
			}
			rawRefreshToken = strings.TrimSpace(req.RefreshToken)
		}
	} else {
		if cookieToken, err := c.Cookie(RefreshTokenCookieName); err == nil {
			rawRefreshToken = strings.TrimSpace(cookieToken)
		}
		h.clearRefreshTokenCookie(c)
	}

	if err := h.authUsecase.Logout(c.Request.Context(), usecase.LogoutInput{
		RawAccessToken:  rawAccessToken,
		RawRefreshToken: rawRefreshToken,
		ClientType:      clientType,
	}); err != nil {
		shared.ErrorResponse(c, err)
		return
	}

	shared.SuccessResponse(
		c,
		http.StatusOK,
		"[SERVICE-AUTH] Logout berhasil",
		nil,
	)
}

func (h *AuthHandler) setRefreshTokenCookie(c *gin.Context, token string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		RefreshTokenCookieName,
		token,
		maxAge,
		RefreshTokenCookiePath,
		h.cookieDomain,
		h.cookieSecure,
		true,
	)
}

func (h *AuthHandler) clearRefreshTokenCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		RefreshTokenCookieName,
		"",
		-1,
		RefreshTokenCookiePath,
		h.cookieDomain,
		h.cookieSecure,
		true,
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
