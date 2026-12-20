package services

import (
	"context"
	"testing"

	"9itchi-account-api/core"
	"9itchi-account-api/models/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCleanFirstTouch(t *testing.T) {
	tests := []struct {
		name string
		in   *api.FirstTouch
		want *api.FirstTouch
	}{
		{name: "nothing", in: nil, want: nil},
		{name: "all invalid", in: &api.FirstTouch{Referrer: "https://x.com/a", UTMSource: "a b", Landing: "offres"}, want: nil},
		{name: "a good touch", in: &api.FirstTouch{Referrer: "WWW.Google.com", UTMSource: "Newsletter", UTMMedium: "email", UTMCampaign: "pfe_2026-a", Landing: "/offres/0b0e8d6a-1d6e-4c53-9a43-6c7a1d3c2f10"},
			want: &api.FirstTouch{Referrer: "www.google.com", UTMSource: "newsletter", UTMMedium: "email", UTMCampaign: "pfe_2026-a", Landing: "/offres/:id"}},
		{name: "query and fragment never kept", in: &api.FirstTouch{Landing: "/auth/signup?email=a@b.co#x"}, want: &api.FirstTouch{Landing: "/auth/signup"}},
		{name: "an email in the path is dropped", in: &api.FirstTouch{Referrer: "google.com", Landing: "/u/a@b.co"}, want: &api.FirstTouch{Referrer: "google.com"}},
		{name: "a tag over 32 characters is dropped", in: &api.FirstTouch{UTMSource: "abcdefghijklmnopqrstuvwxyz0123456", UTMMedium: "cpc"}, want: &api.FirstTouch{UTMMedium: "cpc"}},
		{name: "a host with a port or a path is dropped", in: &api.FirstTouch{Referrer: "google.com:443", Landing: "/"}, want: &api.FirstTouch{Landing: "/"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, CleanFirstTouch(tt.in))
		})
	}
}

func TestSignupSavesTheFirstTouchOnceAndPublishesIt(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnv(testCfg)
	_, apiErr := e.svc.Signup(ctx, api.SignupRequest{Name: "Ines", Email: "ines@example.com", Password: "Str0ng-pass!",
		FirstTouch: &api.FirstTouch{Referrer: "chatgpt.com", UTMSource: "chatgpt-com", UTMMedium: "bad medium", Landing: "/offres/:id"}})
	require.Nil(t, apiErr)
	u, err := e.users.GetByEmail(ctx, "ines@example.com")
	require.NoError(t, err)
	require.NotNil(t, u.FirstReferrer)
	assert.Equal(t, "chatgpt.com", *u.FirstReferrer)
	assert.Nil(t, u.FirstUTMMedium, "an invalid value is dropped, the signup still works")

	res, apiErr := e.svc.VerifyEmail(ctx, api.VerifyEmailRequest{Email: "ines@example.com", Code: e.mailer.VerifyCode})
	require.Nil(t, apiErr)
	assert.Equal(t, map[string]any{
		"user_id":     res.User.ID,
		"first_touch": map[string]string{"referrer": "chatgpt.com", "utm_source": "chatgpt-com", "landing": "/offres/:id"},
	}, e.events.payloads[0])

	// A second signup for the same email is refused and cannot rewrite the first touch.
	_, apiErr = e.svc.Signup(ctx, api.SignupRequest{Name: "Ines", Email: "ines@example.com", Password: "Str0ng-pass!",
		FirstTouch: &api.FirstTouch{Referrer: "facebook.com"}})
	require.NotNil(t, apiErr)
	u, _ = e.users.GetByEmail(ctx, "ines@example.com")
	assert.Equal(t, "chatgpt.com", *u.FirstReferrer)
}

func TestSignupWithoutTouchKeepsTheEventAsItWas(t *testing.T) {
	e := newAuthEnv(testCfg)
	_, apiErr := e.svc.Signup(context.Background(), api.SignupRequest{Name: "Ines", Email: "ines@example.com", Password: "Str0ng-pass!"})
	require.Nil(t, apiErr)
	res, apiErr := e.svc.VerifyEmail(context.Background(), api.VerifyEmailRequest{Email: "ines@example.com", Code: e.mailer.VerifyCode})
	require.Nil(t, apiErr)
	assert.Equal(t, map[string]any{"user_id": res.User.ID}, e.events.payloads[0])
}

func TestOAuthSignInSavesTheTouchOfTheNewAccountOnly(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnv(testCfg)
	e.profile = core.GoogleProfile{Email: "ann@example.com", EmailVerified: true, Name: "Ann G"}
	touch := &api.FirstTouch{Referrer: "google.com", Landing: "/"}
	_, apiErr := e.svc.GoogleCallback(ctx, api.GoogleCallbackRequest{Code: "c", State: "s", CookieState: "s", FirstTouch: touch})
	require.Nil(t, apiErr)
	u, _ := e.users.GetByEmail(ctx, "ann@example.com")
	assert.Equal(t, "google.com", *u.FirstReferrer)
	assert.Equal(t, map[string]string{"referrer": "google.com", "landing": "/"}, e.events.payloads[0].(map[string]any)["first_touch"])

	// Signing in again with another touch changes nothing.
	_, apiErr = e.svc.GoogleCallback(ctx, api.GoogleCallbackRequest{Code: "c", State: "s", CookieState: "s", FirstTouch: &api.FirstTouch{Referrer: "bing.com"}})
	require.Nil(t, apiErr)
	u, _ = e.users.GetByEmail(ctx, "ann@example.com")
	assert.Equal(t, "google.com", *u.FirstReferrer)
	assert.Len(t, e.events.names, 1)
}

func TestFirstTouchIsExposedToAdminsOnly(t *testing.T) {
	ctx := context.Background()
	e := newUserEnv()
	ref := "google.com"
	e.users.Users[userID].FirstReferrer = &ref

	me, apiErr := e.svc.GetMe(ctx, userID)
	require.Nil(t, apiErr)
	assert.Nil(t, me.FirstTouch)

	one, apiErr := e.svc.GetUser(ctx, adminID, userID)
	require.Nil(t, apiErr)
	assert.Equal(t, &api.FirstTouch{Referrer: "google.com"}, one.FirstTouch)

	list, apiErr := e.svc.ListUsers(ctx, adminID, api.ListUsersRequest{})
	require.Nil(t, apiErr)
	for _, item := range list.Items {
		if item.ID == userID {
			assert.Equal(t, &api.FirstTouch{Referrer: "google.com"}, item.FirstTouch)
		} else {
			assert.Nil(t, item.FirstTouch)
		}
	}
}
