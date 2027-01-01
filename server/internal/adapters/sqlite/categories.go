package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	categoryapp "github.com/bensuskins/family-hub/internal/application/categories"
	"github.com/georgysavva/scany/v2/sqlscan"
	"github.com/google/uuid"
)

type CategoryRepository struct {
	database *sql.DB
}

func NewCategoryRepository(database *sql.DB) *CategoryRepository {
	return &CategoryRepository{database: database}
}

func (c *CategoryRepository) FindByID(ctx context.Context, id string) (categoryapp.Category, error) {
	var category categoryapp.Category
	err := sqlscan.Get(ctx, c.database, &category,
		"SELECT id, name, created_by_user_id, created_at FROM categories WHERE id = ?", id,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return categoryapp.Category{}, categoryapp.ErrNotFound
	}
	if err != nil {
		return categoryapp.Category{}, fmt.Errorf("finding category by id: %w", err)
	}
	return category, nil
}

func (c *CategoryRepository) FindAll(ctx context.Context) ([]categoryapp.Category, error) {
	var categories []categoryapp.Category
	err := sqlscan.Select(ctx, c.database, &categories,
		"SELECT id, name, created_by_user_id, created_at FROM categories ORDER BY name",
	)
	if err != nil {
		return nil, fmt.Errorf("finding all categories: %w", err)
	}
	return categories, nil
}

func (c *CategoryRepository) Create(ctx context.Context, category categoryapp.Category) (categoryapp.Category, error) {
	if category.ID == "" {
		category.ID = uuid.New().String()
	}
	category.CreatedAt = time.Now()

	_, err := c.database.ExecContext(ctx,
		"INSERT INTO categories (id, name, created_by_user_id, created_at) VALUES (?, ?, ?, ?)",
		category.ID, category.Name, category.CreatedByUserID, category.CreatedAt,
	)
	if err != nil {
		return categoryapp.Category{}, fmt.Errorf("creating category: %w", err)
	}
	return category, nil
}

func (c *CategoryRepository) Update(ctx context.Context, id string, name string) error {
	_, err := c.database.ExecContext(ctx,
		"UPDATE categories SET name = ? WHERE id = ?", name, id,
	)
	if err != nil {
		return fmt.Errorf("updating category: %w", err)
	}
	return nil
}

func (c *CategoryRepository) Delete(ctx context.Context, id string) error {
	_, err := c.database.ExecContext(ctx, "DELETE FROM categories WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting category: %w", err)
	}
	return nil
}
