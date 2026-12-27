package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bensuskins/family-hub/internal/cleanup"

	app "github.com/bensuskins/family-hub/internal/application/recipes"
	"github.com/google/uuid"
)

type SQLiteRecipeRepository struct {
	database *sql.DB
}

func NewRecipeRepository(database *sql.DB) *SQLiteRecipeRepository {
	return &SQLiteRecipeRepository{database: database}
}

// ingredientRecord is the stored form of an ingredient group.
type ingredientRecord struct {
	Name  string   `json:"name"`
	Items []string `json:"items"`
}

const (
	recipeHasImage     = "image_data != ''"
	recipeTimesPlanned = "(SELECT COUNT(*) FROM meal_plans WHERE meal_plans.recipe_id = recipes.id)"
)

func (repository *SQLiteRecipeRepository) FindByID(ctx context.Context, identifier string) (app.SavedRecipe, error) {
	var recipe app.SavedRecipe
	var ingredients, steps string
	err := repository.database.QueryRowContext(ctx,
		`SELECT id, title, ingredients, instructions, steps, servings, prep_time, cook_time,
			source_url, category_id, meal_type, `+recipeHasImage+`, `+recipeTimesPlanned+`,
			created_by_user_id, created_at, updated_at
		FROM recipes WHERE id = ?`, identifier,
	).Scan(
		&recipe.ID, &recipe.Title, &ingredients, &recipe.Instructions, &steps,
		&recipe.Servings, &recipe.PrepTime, &recipe.CookTime,
		&recipe.SourceURL, &recipe.CategoryID, &recipe.MealType, &recipe.HasImage, &recipe.TimesPlanned,
		&recipe.CreatedByUserID, &recipe.CreatedAt, &recipe.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return app.SavedRecipe{}, app.ErrNotFound
	}
	if err != nil {
		return app.SavedRecipe{}, fmt.Errorf("finding recipe by id: %w", err)
	}
	if recipe.Ingredients, err = decodeIngredients(ingredients); err != nil {
		return app.SavedRecipe{}, err
	}
	if err := json.Unmarshal([]byte(steps), &recipe.Steps); err != nil {
		return app.SavedRecipe{}, fmt.Errorf("unmarshalling steps: %w", err)
	}
	return recipe, nil
}

// FindAll leaves out instructions and steps, which only the recipe's own screen needs.
func (repository *SQLiteRecipeRepository) FindAll(ctx context.Context) ([]app.SavedRecipe, error) {
	rows, err := repository.database.QueryContext(ctx,
		`SELECT id, title, ingredients, servings, prep_time, cook_time,
			source_url, category_id, meal_type, `+recipeHasImage+`, `+recipeTimesPlanned+`,
			created_by_user_id, created_at, updated_at
		FROM recipes ORDER BY title ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("finding recipes: %w", err)
	}
	defer cleanup.Close(rows)

	var recipes []app.SavedRecipe
	for rows.Next() {
		var recipe app.SavedRecipe
		var ingredients string
		if err := rows.Scan(
			&recipe.ID, &recipe.Title, &ingredients,
			&recipe.Servings, &recipe.PrepTime, &recipe.CookTime,
			&recipe.SourceURL, &recipe.CategoryID, &recipe.MealType, &recipe.HasImage, &recipe.TimesPlanned,
			&recipe.CreatedByUserID, &recipe.CreatedAt, &recipe.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning recipe: %w", err)
		}
		if recipe.Ingredients, err = decodeIngredients(ingredients); err != nil {
			return nil, err
		}
		recipes = append(recipes, recipe)
	}
	return recipes, rows.Err()
}

func (repository *SQLiteRecipeRepository) Create(ctx context.Context, recipe app.SavedRecipe) (app.SavedRecipe, error) {
	if recipe.ID == "" {
		recipe.ID = uuid.New().String()
	}
	now := time.Now()
	recipe.CreatedAt = now
	recipe.UpdatedAt = now

	ingredients, steps, err := encodeRecipe(recipe)
	if err != nil {
		return app.SavedRecipe{}, err
	}
	_, err = repository.database.ExecContext(ctx,
		`INSERT INTO recipes (id, title, ingredients, instructions, steps, servings, prep_time, cook_time,
			source_url, category_id, meal_type, created_by_user_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		recipe.ID, recipe.Title, ingredients, recipe.Instructions, steps,
		recipe.Servings, recipe.PrepTime, recipe.CookTime,
		recipe.SourceURL, recipe.CategoryID, recipe.MealType,
		recipe.CreatedByUserID, recipe.CreatedAt, recipe.UpdatedAt,
	)
	if err != nil {
		return app.SavedRecipe{}, fmt.Errorf("creating recipe: %w", err)
	}
	if recipe.Ingredients != nil {
		recipe.Ingredients, err = decodeIngredients(ingredients)
	}
	return recipe, err
}

func (repository *SQLiteRecipeRepository) Update(ctx context.Context, recipe app.SavedRecipe) error {
	ingredients, steps, err := encodeRecipe(recipe)
	if err != nil {
		return err
	}
	_, err = repository.database.ExecContext(ctx,
		`UPDATE recipes SET title = ?, ingredients = ?, steps = ?, servings = ?,
			prep_time = ?, cook_time = ?, source_url = ?, category_id = ?, meal_type = ?, updated_at = ?
		WHERE id = ?`,
		recipe.Title, ingredients, steps, recipe.Servings,
		recipe.PrepTime, recipe.CookTime, recipe.SourceURL, recipe.CategoryID,
		recipe.MealType, time.Now(), recipe.ID,
	)
	if err != nil {
		return fmt.Errorf("updating recipe: %w", err)
	}
	return nil
}

func (repository *SQLiteRecipeRepository) Delete(ctx context.Context, id string) error {
	_, err := repository.database.ExecContext(ctx, "DELETE FROM recipes WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("deleting recipe: %w", err)
	}
	return nil
}

func (repository *SQLiteRecipeRepository) FindImageData(ctx context.Context, id string) (string, error) {
	var imageData string
	err := repository.database.QueryRowContext(ctx,
		`SELECT image_data FROM recipes WHERE id = ?`, id,
	).Scan(&imageData)
	if err != nil {
		return "", fmt.Errorf("finding image data: %w", err)
	}
	return imageData, nil
}

func (repository *SQLiteRecipeRepository) UpdateImage(ctx context.Context, id string, imageData string) error {
	_, err := repository.database.ExecContext(ctx,
		`UPDATE recipes SET image_data = ?, updated_at = ? WHERE id = ?`,
		imageData, time.Now(), id,
	)
	if err != nil {
		return fmt.Errorf("updating recipe image: %w", err)
	}
	return nil
}

func (repository *SQLiteRecipeRepository) ClearImage(ctx context.Context, id string) error {
	_, err := repository.database.ExecContext(ctx,
		`UPDATE recipes SET image_data = '', updated_at = ? WHERE id = ?`,
		time.Now(), id,
	)
	if err != nil {
		return fmt.Errorf("clearing recipe image: %w", err)
	}
	return nil
}

func decodeIngredients(value string) ([]app.IngredientGroup, error) {
	var records []ingredientRecord
	if err := json.Unmarshal([]byte(value), &records); err != nil {
		return nil, fmt.Errorf("unmarshalling ingredients: %w", err)
	}
	if records == nil {
		return nil, nil
	}
	groups := make([]app.IngredientGroup, len(records))
	for index, record := range records {
		groups[index] = app.IngredientGroup(record)
		if record.Items == nil {
			groups[index].Items = []string{}
		}
	}
	return groups, nil
}

func encodeRecipe(recipe app.SavedRecipe) (ingredients, steps string, err error) {
	records := make([]ingredientRecord, len(recipe.Ingredients))
	for index, group := range recipe.Ingredients {
		records[index] = ingredientRecord(group)
		if group.Items == nil {
			records[index].Items = []string{}
		}
	}
	encodedIngredients, err := json.Marshal(records)
	if err != nil {
		return "", "", fmt.Errorf("marshalling ingredients: %w", err)
	}
	encodedSteps, err := json.Marshal(append([]string{}, recipe.Steps...))
	if err != nil {
		return "", "", fmt.Errorf("marshalling steps: %w", err)
	}
	return string(encodedIngredients), string(encodedSteps), nil
}
