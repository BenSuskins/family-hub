package recipes_test

import (
	"errors"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/application/recipes"
)

func TestCookLinkOpensOneRecipeUntilItExpires(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	links := recipes.NewCookLinks(func(payload string) string { return "signed-" + payload[:3] + payload[len(payload)-3:] }, func() time.Time { return now })
	code, expiresAt := links.Issue("curry")
	if want := now.Add(recipes.CookLinkLifetime); !expiresAt.Equal(want) {
		t.Fatalf("expires %v, want %v", expiresAt, want)
	}
	if id, err := links.RecipeID(code); err != nil || id != "curry" {
		t.Fatalf("got %q, %v", id, err)
	}
	for _, changed := range []string{"", "curry", code + "x", "x" + code, "a.b.c"} {
		if _, err := links.RecipeID(changed); !errors.Is(err, recipes.ErrNotFound) {
			t.Errorf("accepted %q: %v", changed, err)
		}
	}
	now = expiresAt
	if _, err := links.RecipeID(code); !errors.Is(err, recipes.ErrNotFound) {
		t.Errorf("accepted an expired link: %v", err)
	}
}
