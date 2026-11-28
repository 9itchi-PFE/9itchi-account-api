// Package microsoft is the real core.OAuthProvider for "Sign in with Microsoft" (Entra ID, OpenID Connect):
// work and school accounts of any tenant plus personal Microsoft accounts.
package microsoft

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"9itchi-account-api/core"

	"golang.org/x/oauth2"
)

const (
	authURL  = "https://login.microsoftonline.com/common/oauth2/v2.0/authorize"
	tokenURL = "https://login.microsoftonline.com/common/oauth2/v2.0/token"
	// consumerTenant is the tenant of personal Microsoft accounts (outlook.com, hotmail.com), whose email Microsoft owns.
	consumerTenant = "9188040d-6c67-4c5b-b112-36a304b66dad"
	issuerPrefix   = "https://login.microsoftonline.com/"
)

type Client struct {
	cfg  *oauth2.Config
	http *http.Client
	now  func() time.Time
}

func New(clientID, clientSecret, redirectURL string) *Client {
	return newClient(clientID, clientSecret, redirectURL, authURL, tokenURL)
}

func newClient(clientID, clientSecret, redirectURL, auth, token string) *Client {
	return &Client{
		cfg: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{"openid", "email", "profile"},
			Endpoint:     oauth2.Endpoint{AuthURL: auth, TokenURL: token, AuthStyle: oauth2.AuthStyleInParams},
		},
		http: &http.Client{Timeout: 10 * time.Second},
		now:  time.Now,
	}
}

func (c *Client) AuthURL(state string) string {
	return c.cfg.AuthCodeURL(state)
}

// idClaims are the ID token claims we read. XmsEdov is kept raw: Entra sends it as a boolean, some tenants as "1".
type idClaims struct {
	Aud               string          `json:"aud"`
	Iss               string          `json:"iss"`
	Tid               string          `json:"tid"`
	Exp               int64           `json:"exp"`
	Email             string          `json:"email"`
	PreferredUsername string          `json:"preferred_username"`
	Name              string          `json:"name"`
	XmsEdov           json.RawMessage `json:"xms_edov"`
}

// Exchange trades the code for the ID token and reads the identity from it. The token comes straight from the
// token endpoint over TLS, so its signature is not checked; aud, iss and exp are.
// The email is trusted only when Microsoft says the domain owner verified it (xms_edov) or the account is a
// personal one: otherwise any tenant admin could claim someone else's address (nOAuth).
func (c *Client) Exchange(ctx context.Context, code string) (core.OAuthProfile, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c.http)
	token, err := c.cfg.Exchange(ctx, code)
	if err != nil {
		return core.OAuthProfile{}, errors.New("microsoft code exchange failed")
	}
	raw, _ := token.Extra("id_token").(string)
	claims, err := decodeClaims(raw)
	if err != nil {
		return core.OAuthProfile{}, err
	}
	if claims.Aud != c.cfg.ClientID {
		return core.OAuthProfile{}, errors.New("microsoft id token audience mismatch")
	}
	if claims.Tid == "" || claims.Iss != issuerPrefix+claims.Tid+"/v2.0" {
		return core.OAuthProfile{}, errors.New("microsoft id token issuer mismatch")
	}
	if c.now().Unix() >= claims.Exp {
		return core.OAuthProfile{}, errors.New("microsoft id token expired")
	}
	if claims.Tid != consumerTenant && !truthy(claims.XmsEdov) {
		return core.OAuthProfile{}, errors.New("microsoft email not verified")
	}
	email := claims.Email
	if email == "" {
		email = claims.PreferredUsername
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return core.OAuthProfile{}, errors.New("microsoft id token has no email")
	}
	return core.OAuthProfile{Email: email, EmailVerified: true, Name: claims.Name}, nil
}

func decodeClaims(raw string) (idClaims, error) {
	var claims idClaims
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return claims, errors.New("microsoft id token missing")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return claims, errors.New("microsoft id token decode failed")
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return claims, errors.New("microsoft id token decode failed")
	}
	return claims, nil
}

func truthy(v json.RawMessage) bool {
	switch strings.ToLower(strings.Trim(string(v), `"`)) {
	case "true", "1":
		return true
	}
	return false
}
