package models

import "time"

type Role string

const (
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

type User struct {
	ID          string
	OIDCSubject string
	Email       string
	Name        string
	AvatarURL   string
	Role        Role
	CreatedAt   time.Time
	UpdatedAt   time.Time
	OnboardedAt *time.Time
}

type Category struct {
	ID              string
	Name            string
	CreatedByUserID string
	CreatedAt       time.Time
}

type TokenScope string

var DisplayDefaultSections = []string{"calendar", "meals", "chores", "weather", "departures", "trains", "bins", "shopping", "inventory"}

const (
	TokenScopeAPI     TokenScope = "api"
	TokenScopeDisplay TokenScope = "display"
)

type APIToken struct {
	ID              string
	Name            string
	TokenHash       string
	Scope           TokenScope
	CreatedByUserID string
	ExpiresAt       *time.Time
	CreatedAt       time.Time
}

type IngredientGroup struct {
	Name  string   `json:"name"`
	Items []string `json:"items"`
}

type Recipe struct {
	ID           string
	Title        string
	Instructions string // legacy read-only; prefer Steps
	Steps        []string
	Ingredients  []IngredientGroup
	MealType     *RecipeMealType
	Servings     *int
	PrepTime     *string
	CookTime     *string
	SourceURL    *string
	CategoryID   *string
	HasImage     bool // computed: image_data != ''
	TimesPlanned int  // computed: meal plan entries linked to the recipe
	// StepDurations is computed, never persisted: a timer hint in seconds per
	// entry of Steps, positionally aligned, nil where a step has no timing.
	// Only the single-recipe endpoint populates it — the list endpoint omits
	// Steps, so there is nothing to align against.
	StepDurations   []*int
	CreatedByUserID string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type RecipeMealType string

const (
	RecipeMealTypeBreakfast RecipeMealType = "breakfast"
	RecipeMealTypeLunch     RecipeMealType = "lunch"
	RecipeMealTypeDinner    RecipeMealType = "dinner"
	RecipeMealTypeSide      RecipeMealType = "side"
	RecipeMealTypeDessert   RecipeMealType = "dessert"
)
