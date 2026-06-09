package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/token"
)

type fakeStore struct{ byHash map[string]token.APIToken }

func (s fakeStore) FindByHash(_ context.Context, hash string) (token.APIToken, error) {
	t, ok := s.byHash[hash]
	if !ok {
		return token.APIToken{}, domain.ErrNotFound
	}
	return t, nil
}

const rootToken = "root-token-0123456789-0123456789-xyz"

func newTestService() *Service {
	raw := "edg_someRawTokenValue"
	store := fakeStore{byHash: map[string]token.APIToken{
		token.HashToken(raw): {ID: "t1", SpaceID: "sp1", Grade: token.GradeManagement},
	}}
	return NewService(store, rootToken)
}

func TestAuthenticateRoot(t *testing.T) {
	a, err := newTestService().Authenticate(context.Background(), rootToken)
	if err != nil || !a.IsRoot {
		t.Fatalf("expected root auth, got %+v err=%v", a, err)
	}
}

func TestAuthenticateToken(t *testing.T) {
	a, err := newTestService().Authenticate(context.Background(), "edg_someRawTokenValue")
	if err != nil || a.IsRoot || a.SpaceID != "sp1" || a.Grade != token.GradeManagement {
		t.Fatalf("expected sp1 management auth, got %+v err=%v", a, err)
	}
}

func TestAuthenticateUnknown(t *testing.T) {
	for _, bearer := range []string{"", "edg_wrong", "root-token-0123456789-0123456789-xy"} {
		if _, err := newTestService().Authenticate(context.Background(), bearer); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatalf("bearer %q: expected unauthorized, got %v", bearer, err)
		}
	}
}

func TestCanManage(t *testing.T) {
	cases := []struct {
		a    Auth
		sp   string
		want bool
	}{
		{Auth{IsRoot: true}, "any", true},
		{Auth{SpaceID: "sp1", Grade: token.GradeManagement}, "sp1", true},
		{Auth{SpaceID: "sp1", Grade: token.GradeManagement}, "sp2", false},
		{Auth{SpaceID: "sp1", Grade: token.GradeDelivery}, "sp1", false},
	}
	for _, c := range cases {
		if got := c.a.CanManage(c.sp); got != c.want {
			t.Fatalf("CanManage(%+v, %q) = %v, want %v", c.a, c.sp, got, c.want)
		}
	}
}
