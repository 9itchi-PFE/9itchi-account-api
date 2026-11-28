package microsoft

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"9itchi-account-api/core"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const schoolTenant = "11111111-2222-4333-8444-555555555555"

// idToken builds an unsigned ID token; the client reads it from the token endpoint, so no signature is checked.
func idToken(t *testing.T, claims map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	require.NoError(t, err)
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + enc(payload) + ".sig"
}

func schoolClaims() map[string]any {
	return map[string]any{
		"aud": "cid", "iss": "https://login.microsoftonline.com/" + schoolTenant + "/v2.0", "tid": schoolTenant,
		"exp": time.Now().Add(time.Hour).Unix(), "email": "Ann.B@IIT.ens.tn", "name": "Ann B", "xms_edov": true,
	}
}

func fakeMicrosoft(t *testing.T, idTok string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		assert.Equal(t, "the-code", r.PostForm.Get("code"))
		assert.Equal(t, "cid", r.PostForm.Get("client_id"))
		assert.Equal(t, "secret", r.PostForm.Get("client_secret"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600, "id_token": idTok})
	}))
	t.Cleanup(srv.Close)
	return newClient("cid", "secret", "http://cb", srv.URL+"/authorize", srv.URL+"/token")
}

func TestAuthURL(t *testing.T) {
	c := New("cid", "secret", "http://localhost:8081/auth/microsoft/callback")
	u, err := url.Parse(c.AuthURL("st"))
	require.NoError(t, err)
	assert.Equal(t, "login.microsoftonline.com", u.Host)
	assert.Equal(t, "/common/oauth2/v2.0/authorize", u.Path)
	q := u.Query()
	assert.Equal(t, "st", q.Get("state"))
	assert.Equal(t, "code", q.Get("response_type"))
	assert.Equal(t, "openid email profile", q.Get("scope"))
	assert.Equal(t, "http://localhost:8081/auth/microsoft/callback", q.Get("redirect_uri"))
}

func TestExchange(t *testing.T) {
	ctx := context.Background()

	t.Run("school account with a verified domain", func(t *testing.T) {
		p, err := fakeMicrosoft(t, idToken(t, schoolClaims())).Exchange(ctx, "the-code")
		require.NoError(t, err)
		assert.Equal(t, core.OAuthProfile{Email: "ann.b@iit.ens.tn", EmailVerified: true, Name: "Ann B"}, p)
	})

	t.Run("unverified email is refused (nOAuth)", func(t *testing.T) {
		claims := schoolClaims()
		delete(claims, "xms_edov")
		_, err := fakeMicrosoft(t, idToken(t, claims)).Exchange(ctx, "the-code")
		assert.EqualError(t, err, "microsoft email not verified")

		claims["xms_edov"] = false
		_, err = fakeMicrosoft(t, idToken(t, claims)).Exchange(ctx, "the-code")
		assert.EqualError(t, err, "microsoft email not verified")
	})

	t.Run("personal account falls back to preferred_username", func(t *testing.T) {
		claims := map[string]any{
			"aud": "cid", "iss": "https://login.microsoftonline.com/" + consumerTenant + "/v2.0", "tid": consumerTenant,
			"exp": time.Now().Add(time.Hour).Unix(), "preferred_username": "Ann@Outlook.com", "name": "Ann",
		}
		p, err := fakeMicrosoft(t, idToken(t, claims)).Exchange(ctx, "the-code")
		require.NoError(t, err)
		assert.Equal(t, core.OAuthProfile{Email: "ann@outlook.com", EmailVerified: true, Name: "Ann"}, p)
	})

	t.Run("token checks", func(t *testing.T) {
		tests := map[string]struct {
			edit func(map[string]any)
			want string
		}{
			"bad audience":     {func(c map[string]any) { c["aud"] = "other-app" }, "microsoft id token audience mismatch"},
			"foreign issuer":   {func(c map[string]any) { c["iss"] = "https://evil.example/" + schoolTenant + "/v2.0" }, "microsoft id token issuer mismatch"},
			"issuer of tenant": {func(c map[string]any) { c["tid"] = consumerTenant }, "microsoft id token issuer mismatch"},
			"expired":          {func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() }, "microsoft id token expired"},
			"no email":         {func(c map[string]any) { delete(c, "email") }, "microsoft id token has no email"},
		}
		for name, tt := range tests {
			t.Run(name, func(t *testing.T) {
				claims := schoolClaims()
				tt.edit(claims)
				_, err := fakeMicrosoft(t, idToken(t, claims)).Exchange(ctx, "the-code")
				assert.EqualError(t, err, tt.want)
			})
		}
	})

	t.Run("missing id token", func(t *testing.T) {
		_, err := fakeMicrosoft(t, "").Exchange(ctx, "the-code")
		assert.EqualError(t, err, "microsoft id token missing")
	})

	t.Run("token endpoint failure never leaks the code", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		}))
		defer srv.Close()
		c := newClient("cid", "secret", "http://cb", srv.URL+"/authorize", srv.URL+"/token")
		_, err := c.Exchange(ctx, "the-code")
		assert.EqualError(t, err, "microsoft code exchange failed")
	})
}
