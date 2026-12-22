package identity

import (
	"cmp"
	"context"
	"errors"
	"fmt"
)

var (
	ErrProviderRequest     = errors.New("invalid identity provider request")
	ErrProviderUnavailable = errors.New("identity provider unavailable")
	ErrProviderResponse    = errors.New("invalid identity provider response")
	ErrInvalidToken        = errors.New("invalid identity token")
	ErrLookup              = errors.New("failed to look up user")
	ErrCount               = errors.New("failed to determine user role")
	ErrCreateUser          = errors.New("failed to create user")
	ErrReplaceToken        = errors.New("failed to replace client token")
	ErrGenerateToken       = errors.New("failed to generate token")
	ErrCreateToken         = errors.New("failed to create token")
)

type (
	UserInfo struct{ Subject, Email, Name, PreferredUsername, Picture string }
	Provider interface {
		UserInfo(context.Context, string) (UserInfo, error)
	}
)

type Users interface {
	LookupIdentityUser(context.Context, string) (User, bool, error)
	Count(context.Context) (int, error)
	CreateIdentityUser(context.Context, User) (User, error)
}
type Tokens interface {
	FindClientTokens(context.Context, string, string) ([]TokenRecord, error)
	Delete(context.Context, string) error
	CreateManagedToken(context.Context, TokenRecord) (TokenRecord, error)
}
type Result struct {
	Token string
	User  User
}
type Service struct {
	provider Provider
	users    Users
	tokens   Tokens
	secret   func() (string, error)
	hash     func(string) string
}

func New(provider Provider, users Users, tokens Tokens, secret func() (string, error), hash func(string) string) *Service {
	return &Service{provider: provider, users: users, tokens: tokens, secret: secret, hash: hash}
}

func (service *Service) Exchange(ctx context.Context, oidcToken, client string) (Result, error) {
	info, err := service.provider.UserInfo(ctx, oidcToken)
	if err != nil {
		return Result{}, err
	}
	user, exists, err := service.users.LookupIdentityUser(ctx, info.Subject)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrLookup, err)
	}
	if !exists {
		user, err = service.register(ctx, info)
		if err != nil {
			return Result{}, err
		}
	}
	name := "iOS App"
	if client == "web" {
		name = "Web App"
	}
	if err := service.revokeTokens(ctx, user.ID, name); err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrReplaceToken, err)
	}
	secret, err := service.secret()
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrGenerateToken, err)
	}
	if _, err := service.tokens.CreateManagedToken(ctx, TokenRecord{Name: name, TokenHash: service.hash(secret), Scope: tokenScopeAPI, CreatedByUserID: user.ID}); err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrCreateToken, err)
	}
	return Result{Token: secret, User: user}, nil
}

// register creates an account. The first person becomes the admin.
func (service *Service) register(ctx context.Context, info UserInfo) (User, error) {
	count, err := service.users.Count(ctx)
	if err != nil {
		return User{}, fmt.Errorf("%w: %w", ErrCount, err)
	}
	role := RoleMember
	if count == 0 {
		role = RoleAdmin
	}
	name := cmp.Or(info.Name, info.PreferredUsername, info.Email)
	user, err := service.users.CreateIdentityUser(ctx, User{OIDCSubject: info.Subject, Email: info.Email, Name: name, AvatarURL: info.Picture, Role: role})
	if err != nil {
		return User{}, fmt.Errorf("%w: %w", ErrCreateUser, err)
	}
	return user, nil
}

func (service *Service) revokeTokens(ctx context.Context, userID, name string) error {
	existing, err := service.tokens.FindClientTokens(ctx, userID, name)
	if err != nil {
		return err
	}
	for _, token := range existing {
		if err := service.tokens.Delete(ctx, token.ID); err != nil {
			return err
		}
	}
	return nil
}
