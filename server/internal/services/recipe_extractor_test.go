package services_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	recipeapp "github.com/bensuskins/family-hub/internal/application/recipes"

	"github.com/bensuskins/family-hub/internal/services"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func intPtr(n int) *int { return &n }

type recipeExtractorExtractCase struct {
	name string
	html string
	want recipeapp.Recipe
}

func TestRecipeExtractor_Extract(t *testing.T) {
	tests := []recipeExtractorExtractCase{
		{
			name: "JSON-LD top-level Recipe",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Pancakes",
				"recipeIngredient": ["2 cups flour", "1 cup milk", "2 eggs"],
				"recipeInstructions": [
					{"@type": "HowToStep", "text": "Mix dry ingredients."},
					{"@type": "HowToStep", "text": "Add wet ingredients."},
					{"@type": "HowToStep", "text": "Cook on griddle."}
				],
				"prepTime": "PT10M",
				"cookTime": "PT20M",
				"recipeYield": "4",
				"image": "https://example.com/pancakes.jpg"
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:       "Pancakes",
				Ingredients: []string{"2 cups flour", "1 cup milk", "2 eggs"},
				Steps:       []string{"Mix dry ingredients.", "Add wet ingredients.", "Cook on griddle."},
				PrepTime:    "10 mins",
				CookTime:    "20 mins",
				Servings:    intPtr(4),
				ImageURL:    "https://example.com/pancakes.jpg",
			},
		},
		{
			name: "JSON-LD in @graph array",
			html: `<html><head><script type="application/ld+json">{
				"@graph": [
					{"@type": "WebPage", "name": "My Blog"},
					{
						"@type": "Recipe",
						"name": "Soup",
						"recipeIngredient": ["1 onion", "2 carrots"],
						"recipeInstructions": [{"@type": "HowToStep", "text": "Chop vegetables."}, {"@type": "HowToStep", "text": "Simmer for 30 minutes."}]
					}
				]
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:       "Soup",
				Ingredients: []string{"1 onion", "2 carrots"},
				Steps:       []string{"Chop vegetables.", "Simmer for 30 minutes."},
			},
		},
		{
			name: "JSON-LD plain array",
			html: `<html><head><script type="application/ld+json">[
				{"@type": "Recipe", "name": "Toast", "recipeIngredient": ["2 slices bread"]}
			]</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:       "Toast",
				Ingredients: []string{"2 slices bread"},
			},
		},
		{
			name: "HowToSection instructions",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Layered Cake",
				"recipeInstructions": [
					{
						"@type": "HowToSection",
						"name": "Make the batter",
						"itemListElement": [
							{"@type": "HowToStep", "text": "Cream butter and sugar."},
							{"@type": "HowToStep", "text": "Add eggs one at a time."}
						]
					},
					{
						"@type": "HowToSection",
						"name": "Bake",
						"itemListElement": [
							{"@type": "HowToStep", "text": "Pour into pan."},
							{"@type": "HowToStep", "text": "Bake at 350F for 30 minutes."}
						]
					}
				]
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title: "Layered Cake",
				Steps: []string{
					"Cream butter and sugar.",
					"Add eggs one at a time.",
					"Pour into pan.",
					"Bake at 350F for 30 minutes.",
				},
			},
		},
		{
			name: "string instructions split by newlines",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Quick Salad",
				"recipeInstructions": "Chop lettuce.\nAdd tomatoes.\nDrizzle dressing."
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title: "Quick Salad",
				Steps: []string{"Chop lettuce.", "Add tomatoes.", "Drizzle dressing."},
			},
		},
		{
			name: "plain string array instructions",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Simple Recipe",
				"recipeInstructions": ["Step one.", "Step two.", "Step three."]
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title: "Simple Recipe",
				Steps: []string{"Step one.", "Step two.", "Step three."},
			},
		},
		{
			name: "ISO 8601 duration with hours and minutes",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Slow Roast",
				"prepTime": "PT1H30M",
				"cookTime": "PT2H"
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:    "Slow Roast",
				PrepTime: "1 hr 30 mins",
				CookTime: "2 hrs",
			},
		},
		{
			name: "recipeYield as integer",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Cookies",
				"recipeYield": 24
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:    "Cookies",
				Servings: intPtr(24),
			},
		},
		{
			name: "recipeYield as string with text",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Stew",
				"recipeYield": "6 servings"
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:    "Stew",
				Servings: intPtr(6),
			},
		},
		{
			name: "recipeYield as array",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Pizza",
				"recipeYield": ["8 slices"]
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:    "Pizza",
				Servings: intPtr(8),
			},
		},
		{
			name: "image as object with url",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Risotto",
				"image": {"@type": "ImageObject", "url": "https://example.com/risotto.jpg"}
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:    "Risotto",
				ImageURL: "https://example.com/risotto.jpg",
			},
		},
		{
			name: "image as string array",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Tacos",
				"image": ["https://example.com/tacos1.jpg", "https://example.com/tacos2.jpg"]
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:    "Tacos",
				ImageURL: "https://example.com/tacos1.jpg",
			},
		},
		{
			name: "@type as array",
			html: `<html><head><script type="application/ld+json">{
				"@type": ["Recipe", "Thing"],
				"name": "Multi-Type Recipe",
				"recipeIngredient": ["flour"]
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:       "Multi-Type Recipe",
				Ingredients: []string{"flour"},
			},
		},
		{
			name: "no recipe data falls back to the document title",
			html: `<html><head><title>Blog Post</title></head><body><p>Hello world</p></body></html>`,
			want: recipeapp.Recipe{Title: "Blog Post"},
		},
		{
			name: "Open Graph fallback supplies title and image",
			html: `<html><head>
				<meta property="og:title" content="Sticky Toffee Pudding">
				<meta property="og:image" content="https://cdn.example.com/pudding.jpg">
			</head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:    "Sticky Toffee Pudding",
				ImageURL: "https://cdn.example.com/pudding.jpg",
			},
		},
		{
			name: "Instagram style caption yields ingredients and steps",
			html: `<html><head>
				<meta property="og:title" content="joe_cooks on Instagram: &quot;Marry Me Chicken&quot;">
				<meta property="og:image" content="https://cdn.example.com/reel.jpg">
				<meta property="og:description" content="120K likes, 2,100 comments - joe_cooks on January 3, 2026: &quot;Marry Me Chicken 🍗 Serves 4 Ingredients: 4 chicken thighs 200ml double cream 100g sun-dried tomatoes Method: 1. Sear the chicken. 2. Add the cream and simmer. #dinner #recipe&quot;">
			</head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:       "Marry Me Chicken",
				Ingredients: []string{"4 chicken thighs 200ml double cream 100g sun-dried tomatoes"},
				Steps:       []string{"Sear the chicken.", "Add the cream and simmer."},
				Servings:    intPtr(4),
				ImageURL:    "https://cdn.example.com/reel.jpg",
			},
		},
		{
			name: "prose description does not invent ingredients or steps",
			html: `<html><head>
				<meta property="og:title" content="Best Ever Brownies">
				<meta property="og:description" content="These fudgy brownies are the result of ten years of testing. Read on for my tips and tricks.">
			</head><body></body></html>`,
			want: recipeapp.Recipe{Title: "Best Ever Brownies"},
		},
		{
			name: "VideoObject JSON-LD supplies title and thumbnail",
			html: `<html><head><script type="application/ld+json">{
				"@type": "VideoObject",
				"name": "One Pot Sausage Pasta",
				"thumbnailUrl": ["https://cdn.example.com/video.jpg"],
				"description": "One Pot Sausage Pasta\nIngredients:\n6 sausages\n400g pasta\nMethod:\n1. Brown the sausages.\n2. Add the pasta and stock."
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:       "One Pot Sausage Pasta",
				Ingredients: []string{"6 sausages", "400g pasta"},
				Steps:       []string{"Brown the sausages.", "Add the pasta and stock."},
				ImageURL:    "https://cdn.example.com/video.jpg",
			},
		},
		{
			name: "microdata fallback",
			html: `<html><body>
				<div itemscope itemtype="http://schema.org/Recipe">
					<h1 itemprop="name">Microdata Soup</h1>
					<img itemprop="image" src="https://example.com/soup.jpg" />
					<span itemprop="recipeIngredient">1 onion</span>
					<span itemprop="recipeIngredient">2 potatoes</span>
					<div itemprop="recipeInstructions">Boil everything together.</div>
					<meta itemprop="prepTime" content="PT15M" />
					<meta itemprop="cookTime" content="PT45M" />
					<meta itemprop="recipeYield" content="4" />
				</div>
			</body></html>`,
			want: recipeapp.Recipe{
				Title:       "Microdata Soup",
				Ingredients: []string{"1 onion", "2 potatoes"},
				Steps:       []string{"Boil everything together."},
				PrepTime:    "15 mins",
				CookTime:    "45 mins",
				Servings:    intPtr(4),
				ImageURL:    "https://example.com/soup.jpg",
			},
		},
		{
			name: "HTML entities in ingredients are decoded",
			html: `<html><head><script type="application/ld+json">{
				"@type": "Recipe",
				"name": "Test",
				"recipeIngredient": ["1 cup flour &amp; sugar", "2 &quot;large&quot; eggs"]
			}</script></head><body></body></html>`,
			want: recipeapp.Recipe{
				Title:       "Test",
				Ingredients: []string{`1 cup flour & sugar`, `2 "large" eggs`},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) { checkRecipeExtractorExtract(t, test) })
	}
}

func checkRecipeExtractorExtract(t *testing.T, test recipeExtractorExtractCase) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/html")
		assert.Write(t, writer, test.html)
	}))
	defer server.Close()

	extractor := services.NewRecipeExtractorForTest(server.Client())
	got, err := recipeapp.New(extractor, extractor).Import(context.Background(), server.URL)
	assert.NoError(t, err, "unexpected error")

	assertStringEqual(t, "Title", got.Title, test.want.Title)
	assertStringSliceEqual(t, "Ingredients", got.Ingredients, test.want.Ingredients)
	assertStringSliceEqual(t, "Steps", got.Steps, test.want.Steps)
	assertStringEqual(t, "PrepTime", got.PrepTime, test.want.PrepTime)
	assertStringEqual(t, "CookTime", got.CookTime, test.want.CookTime)
	assertStringEqual(t, "ImageURL", got.ImageURL, test.want.ImageURL)
	assertIntPtrEqual(t, "Servings", got.Servings, test.want.Servings)
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"PT30M", "30 mins"},
		{"PT1H", "1 hr"},
		{"PT1H30M", "1 hr 30 mins"},
		{"PT2H", "2 hrs"},
		{"PT2H15M", "2 hrs 15 mins"},
		{"PT1M", "1 min"},
		{"P0DT0H45M", "45 mins"},
		{"pt30m", "30 mins"},
		{"", ""},
		{"invalid", ""},
		{"PT0M", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := services.FormatDuration(tt.input)
			if got != tt.want {
				t.Errorf("FormatDuration(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func assertStringEqual(t *testing.T, field, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", field, got, want)
	}
}

func assertStringSliceEqual(t *testing.T, field string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s length = %d, want %d\ngot:  %v\nwant: %v", field, len(got), len(want), got, want)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %q, want %q", field, i, got[i], want[i])
		}
	}
}

func assertIntPtrEqual(t *testing.T, field string, got, want *int) {
	t.Helper()
	if got == nil && want == nil {
		return
	}
	if got == nil || want == nil {
		t.Errorf("%s = %v, want %v", field, got, want)
		return
	}
	if *got != *want {
		t.Errorf("%s = %d, want %d", field, *got, *want)
	}
}
