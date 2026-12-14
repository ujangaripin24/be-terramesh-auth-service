package usecase

import (
	"context"
	"fmt"
	"log"
	"net/mail"
	"strings"
	"time"

	"be-terramesh-auth-service/internal/config"
	"be-terramesh-auth-service/internal/domain/entity"
	"be-terramesh-auth-service/internal/domain/repository"
	"be-terramesh-auth-service/internal/shared"

	"golang.org/x/crypto/bcrypt"
)

type RegisterInput struct {
	Username        string
	Email           string
	Password        string
	ConfirmPassword string
}

type ResendActivationOutput struct {
	Email            string
	ExpiresInSeconds int
}

type LoginInput struct {
	Email    string
	Password string
}

type AuthUsecase interface {
	Register(ctx context.Context, input RegisterInput) (*entity.Auth, error)
	ActivateAccount(ctx context.Context, token string) (*entity.Auth, error)
	ResendActivation(ctx context.Context, email string) (*ResendActivationOutput, error)
	Login(ctx context.Context, input LoginInput) (*entity.Auth, error)
}

type authUsecase struct {
	authRepo       repository.AuthRepository
	activationRepo repository.ActivationCacheRepository

	mailer         shared.Mailer
	appBaseURL     string
	activationTTL  time.Duration
	resendCooldown time.Duration
}

func NewAuthUsecase(
	authRepo repository.AuthRepository,
	activationRepo repository.ActivationCacheRepository,
	mailer shared.Mailer,
	mailerCfg *config.MailerConfig,
) AuthUsecase {
	baseURL := "http://localhost:8420"
	activationTTL := 5 * time.Minute
	resendCooldown := 60 * time.Second

	if mailerCfg != nil {
		if mailerCfg.AppBaseURL != "" {
			baseURL = strings.TrimRight(mailerCfg.AppBaseURL, "/")
		}
		if mailerCfg.ActivationTTL > 0 {
			activationTTL = mailerCfg.ActivationTTL
		}
		if mailerCfg.ResendCooldown > 0 {
			resendCooldown = mailerCfg.ResendCooldown
		}
	}

	return &authUsecase{
		authRepo:       authRepo,
		activationRepo: activationRepo,
		mailer:         mailer,
		appBaseURL:     baseURL,
		activationTTL:  activationTTL,
		resendCooldown: resendCooldown,
	}
}

func (u *authUsecase) Register(ctx context.Context, input RegisterInput) (*entity.Auth, error) {
	username := strings.TrimSpace(input.Username)
	email := strings.ToLower(strings.TrimSpace(input.Email))

	if validationErrs := validateRegisterRules(username, email, input.Password, input.ConfirmPassword); len(validationErrs) > 0 {
		return nil, shared.NewValidationError(validationErrs)
	}

	existingByEmail, err := u.authRepo.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if existingByEmail != nil {
		if !existingByEmail.IsActive {
			return nil, shared.ErrAccountNotActivated
		}
		return nil, shared.ErrEmailAlreadyExists
	}

	usernameExists, err := u.authRepo.ExistsByUsername(ctx, username)
	if err != nil {
		return nil, err
	}
	if usernameExists {
		return nil, shared.ErrUsernameAlreadyExists
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, shared.NewInternalError("Gagal mengenkripsi password pengguna", err)
	}

	newAuth := &entity.Auth{
		EventType: entity.EventUserRegistered,
		Username:  username,
		Email:     email,
		Password:  string(hashedPassword),
		Role:      entity.RoleUser,
		Provider:  entity.ProviderManual,
		IsActive:  false,
	}

	createdUser, err := u.authRepo.Create(ctx, newAuth)
	if err != nil {
		return nil, err
	}

	token, err := shared.GenerateActivationToken()
	if err != nil {
		u.rollbackCreatedUser(createdUser.ID, "")
		return nil, shared.NewInternalError("Gagal membuat token aktivasi", err)
	}

	if err := u.activationRepo.SaveActivationToken(ctx, token, createdUser.ID, u.activationTTL); err != nil {
		u.rollbackCreatedUser(createdUser.ID, "")
		return nil, err
	}

	log.Printf("[auth.usecase.go] activation sending: %v | %v | %v", token, createdUser.ID, u.activationTTL)

	activationURL := fmt.Sprintf("%s/auth/activation?token=%s", u.appBaseURL, token)
	if err := u.mailer.SendActivationEmail(ctx, createdUser.Email, createdUser.Username, activationURL, u.activationTTL); err != nil {
		u.rollbackCreatedUser(createdUser.ID, token)
		return nil, shared.NewEmailSendError(err)
	}

	_ = u.activationRepo.SetResendCooldown(ctx, createdUser.ID, u.resendCooldown)

	return createdUser, nil
}

func (u *authUsecase) ActivateAccount(ctx context.Context, token string) (*entity.Auth, error) {
	cleanToken := strings.TrimSpace(token)
	if cleanToken == "" {
		return nil, shared.NewBadRequestError(
			"MISSING_ACTIVATION_TOKEN",
			"Token aktivasi wajib disertakan pada parameter URL (?token=...)",
			nil,
		)
	}

	if !shared.IsValidActivationTokenFormat(cleanToken) {
		return nil, shared.ErrInvalidOrExpiredToken
	}

	userID, err := u.activationRepo.GetUserIDByToken(ctx, cleanToken)
	if err != nil {
		return nil, err
	}

	user, err := u.authRepo.FindByID(ctx, userID)
	if err != nil {
		if appErr, ok := shared.AsAppError(err); ok && appErr.Code == shared.ErrUserNotFound.Code {
			_ = u.activationRepo.DeleteActivationToken(ctx, cleanToken, userID)
		}
		return nil, err
	}

	if user.IsActive {
		_ = u.activationRepo.DeleteActivationToken(ctx, cleanToken, userID)
		return nil, shared.ErrAccountAlreadyActive
	}

	activatedUser, err := u.authRepo.ActivateUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	_ = u.activationRepo.DeleteActivationToken(ctx, cleanToken, userID)

	return activatedUser, nil
}

func (u *authUsecase) ResendActivation(ctx context.Context, rawEmail string) (*ResendActivationOutput, error) {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if emailErr := validateEmailOnly(email); emailErr != nil {
		return nil, shared.NewValidationError([]shared.ValidationFieldError{*emailErr})
	}

	user, err := u.authRepo.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, shared.ErrUserNotFound
	}
	if user.IsActive {
		return nil, shared.ErrAccountAlreadyActive
	}

	cooldownTTL, err := u.activationRepo.GetResendCooldownTTL(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if cooldownTTL > 0 {
		waitSeconds := max(int(cooldownTTL.Seconds()), 1)
		return nil, shared.NewTooManyRequestsError(
			"RESEND_COOLDOWN_ACTIVE",
			fmt.Sprintf("Mohon tunggu %d detik sebelum meminta kirim ulang email aktivasi", waitSeconds),
		)
	}

	token, err := shared.GenerateActivationToken()
	if err != nil {
		return nil, shared.NewInternalError("Gagal membuat token aktivasi baru", err)
	}

	if err := u.activationRepo.SaveActivationToken(ctx, token, user.ID, u.activationTTL); err != nil {
		return nil, err
	}

	activationURL := fmt.Sprintf("%s/auth/activation?token=%s", u.appBaseURL, token)
	if err := u.mailer.SendActivationEmail(ctx, user.Email, user.Username, activationURL, u.activationTTL); err != nil {
		return nil, shared.NewEmailSendError(err)
	}

	_ = u.activationRepo.SetResendCooldown(ctx, user.ID, u.resendCooldown)

	return &ResendActivationOutput{
		Email:            user.Email,
		ExpiresInSeconds: int(u.activationTTL.Seconds()),
	}, nil
}

func (u *authUsecase) rollbackCreatedUser(userID, token string) {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if token != "" {
		_ = u.activationRepo.DeleteActivationToken(cleanupCtx, token, userID)
	}
	if userID != "" {
		_ = u.authRepo.DeleteByID(cleanupCtx, userID)
	}
}

func (u *authUsecase) Login(ctx context.Context, input LoginInput) (*entity.Auth, error) {
	email := strings.TrimSpace(input.Email)
	password := input.Password

	if validationErrs := validateLogin(email, password); len(validationErrs) > 0 {
		return nil, shared.NewValidationError(validationErrs)
	}

	user, err := u.authRepo.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, shared.ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return nil, shared.ErrInvalidCredentials
	}

	if !user.IsActive {
		return nil, shared.ErrAccountNotActivated
	}

	return user, nil
}

func validateEmailOnly(email string) *shared.ValidationFieldError {
	if email == "" {
		return &shared.ValidationFieldError{
			Field:   "email",
			Message: "email wajib diisi",
		}
	}
	if len(email) > 100 {
		return &shared.ValidationFieldError{
			Field:   "email",
			Message: "email maksimal 100 karakter",
		}
	}
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email {
		return &shared.ValidationFieldError{
			Field:   "email",
			Message: "format email tidak valid",
		}
	}
	return nil
}

func validateRegisterRules(username, email, password, confirmPassword string) []shared.ValidationFieldError {
	var errs []shared.ValidationFieldError

	if len(username) < 3 {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "username",
			Message: "username minimal 3 karakter",
		})
	} else if len(username) > 100 {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "username",
			Message: "username maksimal 100 karakter",
		})
	} else if fieldErr := shared.ValidateUsernameFormat(username); fieldErr != nil {
		errs = append(errs, *fieldErr)
	}

	if emailErr := validateEmailOnly(email); emailErr != nil {
		errs = append(errs, *emailErr)
	}

	if len(password) < 8 {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "password",
			Message: "password minimal 8 karakter",
		})
	} else if fieldErr := shared.ValidatePasswordStrength(password); fieldErr != nil {
		errs = append(errs, *fieldErr)
	}

	if confirmPassword == "" {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "confirm_password",
			Message: "confirm_password wajib diisi",
		})
	} else if password != confirmPassword {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "confirm_password",
			Message: "konfirmasi password tidak cocok dengan password",
		})
	}

	return errs
}

func validateLogin(email, password string) []shared.ValidationFieldError {
	var errs []shared.ValidationFieldError

	if emailErr := validateEmailOnly(email); emailErr != nil {
		errs = append(errs, *emailErr)
	}

	if password == "" {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "password",
			Message: "password wajib diisi",
		})
	}

	return errs
}
