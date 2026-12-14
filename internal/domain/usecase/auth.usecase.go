package usecase

import (
	"context"
	"net/mail"
	"strings"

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

type AuthUsecase interface {
	Register(ctx context.Context, input RegisterInput) (*entity.Auth, error)
}

type authUsecase struct {
	authRepo repository.AuthRepository
}

func NewAuthUsecase(authRepo repository.AuthRepository) AuthUsecase {
	return &authUsecase{authRepo: authRepo}
}

func (u *authUsecase) Register(ctx context.Context, input RegisterInput) (*entity.Auth, error) {
	username := strings.TrimSpace(input.Username)
	email := strings.ToLower(strings.TrimSpace(input.Email))

	if validationErrs := validateRegisterRules(username, email, input.Password, input.ConfirmPassword); len(validationErrs) > 0 {
		return nil, shared.NewValidationError(validationErrs)
	}

	usernameExists, err := u.authRepo.ExistsByUsername(ctx, username)
	if err != nil {
		return nil, err
	}
	if usernameExists {
		return nil, shared.ErrUsernameAlreadyExists
	}

	emailExists, err := u.authRepo.ExistsByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if emailExists {
		return nil, shared.ErrEmailAlreadyExists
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
		IsActive:  true,
	}

	return u.authRepo.Create(ctx, newAuth)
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

	if email == "" {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "email",
			Message: "email wajib diisi",
		})
	} else if len(email) > 100 {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "email",
			Message: "email maksimal 100 karakter",
		})
	} else if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "email",
			Message: "format email tidak valid",
		})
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
			Field:   "confirmPassword",
			Message: "confirmPassword wajib diisi",
		})
	} else if password != confirmPassword {
		errs = append(errs, shared.ValidationFieldError{
			Field:   "confirmPassword",
			Message: "konfirmasi password tidak cocok dengan password",
		})
	}

	return errs
}
