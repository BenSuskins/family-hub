package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/cleanup"
	"github.com/google/uuid"
)

type UserRepository struct {
	database queryConnection
}

func NewUserRepository(database *sql.DB) *UserRepository {
	return &UserRepository{database: database}
}

const userColumns = "id, oidc_subject, email, name, avatar_url, role, created_at, updated_at, onboarded_at"

func (u *UserRepository) Find(ctx context.Context, id string) (userapp.User, error) {
	var user userapp.User
	err := u.database.QueryRowContext(ctx,
		fmt.Sprintf("SELECT %s FROM users WHERE id = ?", userColumns), id,
	).Scan(scanUserFields(&user)...)
	if errors.Is(err, sql.ErrNoRows) {
		return userapp.User{}, userapp.ErrNotFound
	}
	if err != nil {
		return userapp.User{}, fmt.Errorf("finding user by id: %w", err)
	}
	return user, nil
}

func (u *UserRepository) FindByOIDCSubject(ctx context.Context, subject string) (userapp.User, error) {
	var user userapp.User
	err := u.database.QueryRowContext(ctx,
		fmt.Sprintf("SELECT %s FROM users WHERE oidc_subject = ?", userColumns), subject,
	).Scan(scanUserFields(&user)...)
	if err != nil {
		return userapp.User{}, fmt.Errorf("finding user by oidc subject: %w", err)
	}
	return user, nil
}

func (u *UserRepository) List(ctx context.Context) ([]userapp.User, error) {
	rows, err := u.database.QueryContext(ctx,
		fmt.Sprintf("SELECT %s FROM users ORDER BY name, id", userColumns),
	)
	if err != nil {
		return nil, fmt.Errorf("finding all users: %w", err)
	}
	defer cleanup.Close(rows)

	var users []userapp.User
	for rows.Next() {
		var user userapp.User
		if err := rows.Scan(scanUserFields(&user)...); err != nil {
			return nil, fmt.Errorf("scanning user: %w", err)
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func scanUserFields(user *userapp.User) []any {
	return []any{
		&user.ID, &user.OIDCSubject, &user.Email, &user.Name,
		&user.AvatarURL, &user.Role, &user.CreatedAt, &user.UpdatedAt,
		&user.OnboardedAt,
	}
}

func (u *UserRepository) FindCandidateIDs(ctx context.Context) ([]string, error) {
	users, err := u.List(ctx)
	if users == nil {
		return nil, err
	}
	ids := make([]string, len(users))
	for i, user := range users {
		ids[i] = user.ID
	}
	return ids, err
}

func (u *UserRepository) Create(ctx context.Context, user userapp.User) (userapp.User, error) {
	if user.ID == "" {
		user.ID = uuid.New().String()
	}
	now := time.Now()
	user.CreatedAt = now
	user.UpdatedAt = now

	_, err := u.database.ExecContext(
		ctx,
		"INSERT INTO users (id, oidc_subject, email, name, avatar_url, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		user.ID,
		user.OIDCSubject,
		user.Email,
		user.Name,
		user.AvatarURL,
		user.Role,
		user.CreatedAt,
		user.UpdatedAt,
	)
	if err != nil {
		return userapp.User{}, fmt.Errorf("creating user: %w", err)
	}
	return user, nil
}

func (u *UserRepository) SetRole(ctx context.Context, id string, role userapp.Role) error {
	_, err := u.database.ExecContext(ctx,
		"UPDATE users SET role = ?, updated_at = ? WHERE id = ?",
		role, time.Now(), id,
	)
	if err != nil {
		return fmt.Errorf("updating user role: %w", err)
	}
	return nil
}

func (u *UserRepository) FindAvatarData(ctx context.Context, userID string) (string, error) {
	var avatarData string
	err := u.database.QueryRowContext(ctx,
		"SELECT avatar_data FROM users WHERE id = ?", userID,
	).Scan(&avatarData)
	if err != nil {
		return "", fmt.Errorf("finding avatar data: %w", err)
	}
	return avatarData, nil
}

func (u *UserRepository) SetAvatar(ctx context.Context, userID string, dataURI string) error {
	avatarURL := "/avatar/" + userID
	_, err := u.database.ExecContext(ctx,
		"UPDATE users SET avatar_data = ?, avatar_url = ?, updated_at = ? WHERE id = ?",
		dataURI, avatarURL, time.Now(), userID,
	)
	if err != nil {
		return fmt.Errorf("updating avatar: %w", err)
	}
	return nil
}

func (u *UserRepository) ClearAvatar(ctx context.Context, userID string) error {
	_, err := u.database.ExecContext(ctx,
		"UPDATE users SET avatar_data = '', avatar_url = '', updated_at = ? WHERE id = ?",
		time.Now(), userID,
	)
	if err != nil {
		return fmt.Errorf("clearing avatar: %w", err)
	}
	return nil
}

func (u *UserRepository) Count(ctx context.Context) (int, error) {
	var count int
	err := u.database.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("counting users: %w", err)
	}
	return count, nil
}
