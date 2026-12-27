package users

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type Role string

const (
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

type User struct {
	ID, OIDCSubject, Email, Name, AvatarURL string
	Role                                    Role
	CreatedAt, UpdatedAt                    time.Time
	OnboardedAt                             *time.Time
}
type Store interface {
	List(context.Context) ([]User, error)
	Find(context.Context, string) (User, error)
	SetRole(context.Context, string, Role) error
	SetAvatar(context.Context, string, string) error
	ClearAvatar(context.Context, string) error
}

var (
	ErrReload   = errors.New("reload user")
	ErrNotFound = errors.New("user not found")
)

type Service struct{ store Store }

func New(store Store) *Service { return &Service{store: store} }
func (s *Service) List(ctx context.Context) ([]User, error) {
	users, err := s.store.List(ctx)
	if err != nil || users == nil {
		return users, err
	}
	result := make([]User, len(users))
	for index, user := range users {
		result[index] = copyUser(user)
	}
	return result, nil
}

func (s *Service) Find(ctx context.Context, id string) (User, error) {
	user, err := s.store.Find(ctx, id)
	return copyUser(user), err
}

func (s *Service) ChangeRole(ctx context.Context, id string, role Role) (User, error) {
	if err := s.store.SetRole(ctx, id, role); err != nil {
		return User{}, err
	}
	return s.reload(ctx, id)
}

func (s *Service) SaveAvatar(ctx context.Context, id, data string) (User, error) {
	if err := s.store.SetAvatar(ctx, id, data); err != nil {
		return User{}, err
	}
	return s.reload(ctx, id)
}

func (s *Service) RemoveAvatar(ctx context.Context, id string) error {
	return s.store.ClearAvatar(ctx, id)
}

func (s *Service) reload(ctx context.Context, id string) (User, error) {
	user, err := s.store.Find(ctx, id)
	if err != nil {
		return User{}, fmt.Errorf("%w: %w", ErrReload, err)
	}
	return copyUser(user), nil
}

func copyUser(user User) User {
	if user.OnboardedAt != nil {
		value := *user.OnboardedAt
		user.OnboardedAt = &value
	}
	return user
}
