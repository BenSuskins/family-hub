package contracttests

import (
	"context"
	"fmt"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	app "github.com/bensuskins/family-hub/internal/application/identity"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type identityProviderFake struct{ subject string }

func (i *identityProviderFake) UserInfo(context.Context, string) (app.UserInfo, error) {
	return app.UserInfo{Subject: i.subject, Email: i.subject + "@example.com", Name: i.subject}, nil
}

type identityUsersFake struct{ users map[string]app.User }

func (i *identityUsersFake) LookupIdentityUser(_ context.Context, subject string) (app.User, bool, error) {
	user, ok := i.users[subject]
	return user, ok, nil
}
func (i *identityUsersFake) Count(context.Context) (int, error) { return len(i.users), nil }
func (i *identityUsersFake) CreateIdentityUser(_ context.Context, user app.User) (app.User, error) {
	user.ID = user.OIDCSubject
	i.users[user.OIDCSubject] = user
	return user, nil
}

type identityTokensFake struct {
	tokens []app.TokenRecord
	next   int
}

func (i *identityTokensFake) FindByUserIDAndName(_ context.Context, user, name string) ([]app.TokenRecord, error) {
	var result []app.TokenRecord
	for _, token := range i.tokens {
		if token.CreatedByUserID == user && token.Name == name {
			result = append(result, token)
		}
	}
	return result, nil
}

func (i *identityTokensFake) Delete(_ context.Context, id string) error {
	for index, token := range i.tokens {
		if token.ID == id {
			i.tokens = append(i.tokens[:index], i.tokens[index+1:]...)
			break
		}
	}
	return nil
}

func (i *identityTokensFake) Create(_ context.Context, token app.TokenRecord) (app.TokenRecord, error) {
	i.next++
	token.ID = fmt.Sprint(i.next)
	i.tokens = append(i.tokens, token)
	return token, nil
}

func TestIdentityExchangeContract(t *testing.T) {
	factories := map[string]func(*testing.T) (app.Users, app.Tokens){
		"fake": func(*testing.T) (app.Users, app.Tokens) {
			return &identityUsersFake{users: map[string]app.User{}}, &identityTokensFake{}
		},
		"sqlite": func(t *testing.T) (app.Users, app.Tokens) {
			db := testutil.NewTestDatabase(t)
			return sqlite.NewUserRepository(db), sqlite.NewAPITokenRepository(db)
		},
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) { checkIdentityExchangeContract(t, factory) })
	}
}

func checkIdentityExchangeContract(t *testing.T, factory func(*testing.T) (app.Users, app.Tokens)) {
	users, tokens := factory(t)
	provider := &identityProviderFake{subject: "first"}
	next := 0
	service := app.New(provider, users, tokens, func() (string, error) { next++; return fmt.Sprintf("secret-%d", next), nil }, credentials.Hash)
	first, err := service.Exchange(context.Background(), "oidc", "")
	if err != nil || first.User.Role != app.RoleAdmin {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	web, err := service.Exchange(context.Background(), "oidc", "web")
	if err != nil || web.User.ID != first.User.ID {
		t.Fatalf("web=%+v err=%v", web, err)
	}
	_, err = service.Exchange(context.Background(), "oidc", "web")
	assert.NoError(t, err)
	ios, err := tokens.FindByUserIDAndName(context.Background(), first.User.ID, "iOS App")
	if err != nil || len(ios) != 1 || ios[0].TokenHash != credentials.Hash(first.Token) {
		t.Fatalf("ios=%+v err=%v", ios, err)
	}
	webTokens, err := tokens.FindByUserIDAndName(context.Background(), first.User.ID, "Web App")
	if err != nil || len(webTokens) != 1 || webTokens[0].TokenHash == credentials.Hash(web.Token) {
		t.Fatalf("web=%+v err=%v", webTokens, err)
	}
	provider.subject = "second"
	second, err := service.Exchange(context.Background(), "oidc", "")
	if err != nil || second.User.Role != app.RoleMember {
		t.Fatalf("second=%+v err=%v", second, err)
	}
}
