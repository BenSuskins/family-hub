package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	"github.com/georgysavva/scany/v2/sqlscan"
)

type MealPlanRepository struct {
	database *sql.DB
}

func NewMealPlanRepository(database *sql.DB) *MealPlanRepository {
	return &MealPlanRepository{database: database}
}

func (m *MealPlanRepository) FindByDateAndType(
	ctx context.Context,
	date string,
	mealType mealapp.Type,
) (mealapp.Meal, error) {
	var meal mealapp.Meal
	err := sqlscan.Get(
		ctx,
		m.database,
		&meal,
		`SELECT date, meal_type, recipe_id, name, notes, COALESCE(created_by_user_id,'') AS created_by_user_id, created_at, updated_at
		FROM meal_plans WHERE date = ? AND meal_type = ?`,
		date,
		mealType,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return mealapp.Meal{}, fmt.Errorf("finding meal plan: %w", mealapp.ErrNotFound)
		}
		return mealapp.Meal{}, fmt.Errorf("finding meal plan: %w", err)
	}
	return meal, nil
}

func (m *MealPlanRepository) FindAll(ctx context.Context, filter mealapp.Filter) ([]mealapp.Meal, error) {
	query := `SELECT date, meal_type, recipe_id, name, notes, COALESCE(created_by_user_id,'') AS created_by_user_id, created_at, updated_at
	FROM meal_plans WHERE 1=1`

	var args []any

	if filter.DateFrom != "" {
		query += " AND date >= ?"
		args = append(args, filter.DateFrom)
	}
	if filter.DateTo != "" {
		query += " AND date <= ?"
		args = append(args, filter.DateTo)
	}

	query += " ORDER BY date ASC, CASE meal_type WHEN 'breakfast' THEN 1 WHEN 'lunch' THEN 2 WHEN 'dinner' THEN 3 END"

	var meals []mealapp.Meal
	if err := sqlscan.Select(ctx, m.database, &meals, query, args...); err != nil {
		return nil, fmt.Errorf("finding meal plans: %w", err)
	}
	return meals, nil
}

func (m *MealPlanRepository) Upsert(ctx context.Context, meal mealapp.Meal) error {
	now := time.Now()
	_, err := m.database.ExecContext(ctx,
		`INSERT INTO meal_plans (date, meal_type, recipe_id, name, notes, created_by_user_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)
		ON CONFLICT (date, meal_type) DO UPDATE SET
			recipe_id = excluded.recipe_id,
			name = excluded.name,
			notes = excluded.notes,
			updated_at = excluded.updated_at`,
		meal.Date, meal.MealType, meal.RecipeID, meal.Name, meal.Notes,
		meal.CreatedByUserID, now, now,
	)
	if err != nil {
		return fmt.Errorf("upserting meal plan: %w", err)
	}
	return nil
}

func (m *MealPlanRepository) Delete(ctx context.Context, date string, mealType mealapp.Type) error {
	_, err := m.database.ExecContext(ctx,
		"DELETE FROM meal_plans WHERE date = ? AND meal_type = ?", date, mealType,
	)
	if err != nil {
		return fmt.Errorf("deleting meal plan: %w", err)
	}
	return nil
}

func (m *MealPlanRepository) ClearRecipeID(ctx context.Context, recipeID string) error {
	_, err := m.database.ExecContext(ctx,
		"UPDATE meal_plans SET recipe_id = NULL, updated_at = ? WHERE recipe_id = ?",
		time.Now(), recipeID,
	)
	if err != nil {
		return fmt.Errorf("clearing recipe id from meal plans: %w", err)
	}
	return nil
}
