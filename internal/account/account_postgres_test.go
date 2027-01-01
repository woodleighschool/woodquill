//go:build postgres

package account

import (
	"errors"
	"testing"

	"github.com/alexedwards/scs/v2"
	"github.com/woodleighschool/goodies/auth/v3/authn"
	"github.com/woodleighschool/goodies/auth/v3/oidc"

	"github.com/woodleighschool/woodquill/internal/fault"
	"github.com/woodleighschool/woodquill/internal/testutil/testdb"
)

func TestAdmissionUsesVerifiedIssuerAndSubject(t *testing.T) {
	pool, ctx := testdb.Open(t)
	s := Service{Pool: pool, Sessions: scs.New(), Issuer: "https://id.example/tenant"}
	const email = "alex@example.org"
	id, err := Create(ctx, pool, s.Issuer, "person-1", "Alex", "", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, identity := range []oidc.Identity{
		{Issuer: s.Issuer, Subject: "unlisted", Email: email},
		{Issuer: "https://elsewhere.example", Subject: "person-1", Email: email},
		{Issuer: s.Issuer, Email: email},
	} {
		fresh, err := s.Sessions.Load(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if err = s.admit(fresh, identity); !errors.Is(err, fault.ErrNotFound) {
			t.Fatal("admitted an unlisted identity")
		}
		if _, err = s.lookup(fresh); !errors.Is(err, fault.ErrNotFound) {
			t.Fatal("unlisted account obtained a session")
		}
	}
	fresh, err := s.Sessions.Load(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.admit(fresh, oidc.Identity{Issuer: s.Issuer, Subject: "person-1", Email: "changed@example.net", Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	token, _, err := s.Sessions.Commit(fresh)
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.Sessions.Load(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	user, err := s.lookup(next)
	if err != nil || user.ID != id || user.Admin || user.Name != "Alex" {
		t.Fatalf("admission did not use the provisioned account: %v", err)
	}
	s.Issuer = "https://id.example/another"
	if _, err = s.lookup(next); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("session accepted after issuer change")
	}
}

func TestPasswordAdmission(t *testing.T) {
	pool, ctx := testdb.Open(t)
	s := Service{Pool: pool, Sessions: scs.New(), Issuer: "https://id.example/tenant"}
	hash, err := authn.HashPassword("local password")
	if err != nil {
		t.Fatal(err)
	}
	id, err := Create(ctx, pool, LocalIssuer, "alex@example.org", "Alex", hash, true)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := s.Sessions.Load(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	var in SessionCreateInput
	in.Body.Email = "Alex@example.org"
	in.Body.Password = "wrong"
	if _, err := s.login(fresh, &in); err == nil {
		t.Fatal("accepted invalid password")
	}
	if _, err := s.lookup(fresh); !errors.Is(err, fault.ErrNotFound) {
		t.Fatal("invalid password established a session")
	}
	in.Body.Password = "local password"
	if _, err := s.login(fresh, &in); err != nil {
		t.Fatal(err)
	}
	state, err := s.session(fresh, &struct{}{})
	if err != nil || state.Body.User == nil || state.Body.User.ID != id || !state.Body.User.Admin {
		t.Fatalf("unexpected local session: %v", err)
	}
}
