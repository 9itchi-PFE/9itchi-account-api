package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOAuthKeepsTheFirstTouchThroughTheRoundTrip(t *testing.T) {
	var got api.OAuthCallbackRequest
	svc := fakeAuth{
		gstart: func() (*api.GoogleStart, *models.ApiError) {
			return &api.GoogleStart{URL: "https://accounts.example/consent", State: "st"}, nil
		},
		gcb: func(r api.GoogleCallbackRequest) (*api.GoogleRedirect, *models.ApiError) {
			got = r
			return &api.GoogleRedirect{URL: "http://front/auth/callback"}, nil
		},
	}

	q := url.Values{"ref": {"chatgpt.com"}, "utm_source": {"BAD SOURCE"}, "utm_medium": {"cpc"}, "landing": {"/offres/:id?x=a@b.co"}}
	w := do(GoogleSignIn(svc), http.MethodGet, "/auth/google?"+q.Encode(), "")
	require.Equal(t, http.StatusFound, w.Code)
	var touch *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == firstTouchCookie {
			touch = c
		}
	}
	require.NotNil(t, touch, "the touch is kept in a cookie")
	assert.True(t, touch.HttpOnly)
	assert.NotContains(t, touch.Value, "BAD")

	gin.SetMode(gin.TestMode)
	w = httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=cd&state=st", nil)
	c.Request.AddCookie(&http.Cookie{Name: googleStateCookie, Value: "st"})
	c.Request.AddCookie(touch)
	GoogleCallback(svc)(c)
	require.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, &api.FirstTouch{Referrer: "chatgpt.com", UTMMedium: "cpc", Landing: "/offres/:id"}, got.FirstTouch)
	cleared := 0
	for _, ck := range w.Result().Cookies() {
		if ck.MaxAge < 0 {
			cleared++
		}
	}
	assert.Equal(t, 2, cleared, "state and touch cookies are cleared")
}

func TestOAuthWithoutATouchSetsNoTouchCookie(t *testing.T) {
	svc := fakeAuth{gstart: func() (*api.GoogleStart, *models.ApiError) {
		return &api.GoogleStart{URL: "https://accounts.example/consent", State: "st"}, nil
	}}
	w := do(GoogleSignIn(svc), http.MethodGet, "/auth/google?utm_source=%20%20", "")
	require.Len(t, w.Result().Cookies(), 1)
}
