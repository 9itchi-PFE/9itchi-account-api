package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// fakeAuth overrides only the methods a test needs; others panic on the nil embedded interface.
type fakeAuth struct {
	services.AuthService
	signup func(api.SignupRequest) (*api.VerificationRequiredResponse, *models.ApiError)
	verify func(api.VerifyEmailRequest) (*api.AuthResponse, *models.ApiError)
	resend func(api.ResendVerificationRequest) (*api.MessageResponse, *models.ApiError)
	logout func(string, api.LogoutRequest) (*api.MessageResponse, *models.ApiError)
	gstart func() (*api.GoogleStart, *models.ApiError)
	gcb    func(api.GoogleCallbackRequest) (*api.GoogleRedirect, *models.ApiError)
	lstart func() (*api.OAuthStart, *models.ApiError)
	lcb    func(api.OAuthCallbackRequest) (*api.OAuthRedirect, *models.ApiError)
	mstart func() (*api.OAuthStart, *models.ApiError)
	mcb    func(api.OAuthCallbackRequest) (*api.OAuthRedirect, *models.ApiError)
}

func (f fakeAuth) LinkedInSignIn(context.Context) (*api.OAuthStart, *models.ApiError) {
	return f.lstart()
}

func (f fakeAuth) LinkedInCallback(_ context.Context, r api.OAuthCallbackRequest) (*api.OAuthRedirect, *models.ApiError) {
	return f.lcb(r)
}

func (f fakeAuth) MicrosoftSignIn(context.Context) (*api.OAuthStart, *models.ApiError) {
	return f.mstart()
}

func (f fakeAuth) MicrosoftCallback(_ context.Context, r api.OAuthCallbackRequest) (*api.OAuthRedirect, *models.ApiError) {
	return f.mcb(r)
}

func (f fakeAuth) Signup(_ context.Context, r api.SignupRequest) (*api.VerificationRequiredResponse, *models.ApiError) {
	return f.signup(r)
}

func (f fakeAuth) VerifyEmail(_ context.Context, r api.VerifyEmailRequest) (*api.AuthResponse, *models.ApiError) {
	return f.verify(r)
}

func (f fakeAuth) ResendVerification(_ context.Context, r api.ResendVerificationRequest) (*api.MessageResponse, *models.ApiError) {
	return f.resend(r)
}

func (f fakeAuth) Logout(_ context.Context, id string, r api.LogoutRequest) (*api.MessageResponse, *models.ApiError) {
	return f.logout(id, r)
}

func (f fakeAuth) GoogleSignIn(context.Context) (*api.GoogleStart, *models.ApiError) {
	return f.gstart()
}

func (f fakeAuth) GoogleCallback(_ context.Context, r api.GoogleCallbackRequest) (*api.GoogleRedirect, *models.ApiError) {
	return f.gcb(r)
}

func do(h gin.HandlerFunc, method, path, body string, params ...gin.Param) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = params
	c.Set("user_id", "uid-1")
	h(c)
	return w
}

func TestSignupHandler(t *testing.T) {
	var got api.SignupRequest
	svc := fakeAuth{signup: func(r api.SignupRequest) (*api.VerificationRequiredResponse, *models.ApiError) {
		got = r
		if r.Email == "dup@example.com" {
			return nil, &models.ApiError{Code: http.StatusConflict, Error: errors.New("email already registered")}
		}
		return &api.VerificationRequiredResponse{Email: r.Email, VerificationRequired: true}, nil
	}}

	w := do(Signup(svc), http.MethodPost, "/auth/signup", `{"name":"Ann","email":"ann@example.com","password":"Passw0rdX"}`)
	assert.Equal(t, http.StatusCreated, w.Code)
	assert.JSONEq(t, `{"email":"ann@example.com","verification_required":true}`, w.Body.String())
	assert.Equal(t, "ann@example.com", got.Email)

	w = do(Signup(svc), http.MethodPost, "/auth/signup", `{"name":"Ann","email":"dup@example.com","password":"Passw0rdX"}`)
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"email already registered"`)

	for _, body := range []string{`{}`, `not json`, `{"name":"Ann","email":"bad","password":"Passw0rdX"}`, `{"name":"Ann","email":"a@b.co","password":"short"}`} {
		w = do(Signup(svc), http.MethodPost, "/auth/signup", body)
		assert.Equal(t, http.StatusBadRequest, w.Code, body)
		assert.Contains(t, w.Body.String(), `"error"`)
	}
}

func TestLogoutHandlerBodyOptional(t *testing.T) {
	var gotUser string
	var gotReq api.LogoutRequest
	svc := fakeAuth{logout: func(id string, r api.LogoutRequest) (*api.MessageResponse, *models.ApiError) {
		gotUser, gotReq = id, r
		return &api.MessageResponse{Message: "logged out"}, nil
	}}

	w := do(Logout(svc), http.MethodPost, "/auth/logout", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "uid-1", gotUser)
	assert.Empty(t, gotReq.RefreshToken)

	w = do(Logout(svc), http.MethodPost, "/auth/logout", `{"refresh_token":"tok"}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "tok", gotReq.RefreshToken)

	w = do(Logout(svc), http.MethodPost, "/auth/logout", `{bad`)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGoogleHandlers(t *testing.T) {
	var gotReq api.GoogleCallbackRequest
	svc := fakeAuth{
		gstart: func() (*api.GoogleStart, *models.ApiError) {
			return &api.GoogleStart{URL: "https://accounts.example/consent", State: "st"}, nil
		},
		gcb: func(r api.GoogleCallbackRequest) (*api.GoogleRedirect, *models.ApiError) {
			gotReq = r
			return &api.GoogleRedirect{URL: "http://front/auth/callback#access_token=a"}, nil
		},
	}

	w := do(GoogleSignIn(svc), http.MethodGet, "/auth/google", "")
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, "https://accounts.example/consent", w.Header().Get("Location"))
	cookie := w.Result().Cookies()[0]
	assert.Equal(t, "st", cookie.Value)
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	assert.Positive(t, cookie.MaxAge)

	gin.SetMode(gin.TestMode)
	w = httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=cd&state=st", nil)
	c.Request.AddCookie(&http.Cookie{Name: googleStateCookie, Value: "st"})
	GoogleCallback(svc)(c)
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, "http://front/auth/callback#access_token=a", w.Header().Get("Location"))
	assert.Equal(t, api.GoogleCallbackRequest{Code: "cd", State: "st", CookieState: "st"}, gotReq)
	assert.Negative(t, w.Result().Cookies()[0].MaxAge, "state cookie is cleared")

	unavailable := fakeAuth{gstart: func() (*api.GoogleStart, *models.ApiError) {
		return nil, &models.ApiError{Code: http.StatusServiceUnavailable, Error: errors.New("google sign-in unavailable")}
	}}
	w = do(GoogleSignIn(unavailable), http.MethodGet, "/auth/google", "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"google sign-in unavailable"`)
}

func TestLinkedInHandlers(t *testing.T) {
	var gotReq api.OAuthCallbackRequest
	svc := fakeAuth{
		lstart: func() (*api.OAuthStart, *models.ApiError) {
			return &api.OAuthStart{URL: "https://www.linkedin.example/consent", State: "ls"}, nil
		},
		lcb: func(r api.OAuthCallbackRequest) (*api.OAuthRedirect, *models.ApiError) {
			gotReq = r
			return &api.OAuthRedirect{URL: "http://front/auth/callback#access_token=a"}, nil
		},
	}

	w := do(LinkedInSignIn(svc), http.MethodGet, "/auth/linkedin", "")
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, "https://www.linkedin.example/consent", w.Header().Get("Location"))
	cookie := w.Result().Cookies()[0]
	assert.Equal(t, linkedinStateCookie, cookie.Name)
	assert.Equal(t, "ls", cookie.Value)
	assert.Equal(t, "/", cookie.Path)
	assert.True(t, cookie.HttpOnly)

	gin.SetMode(gin.TestMode)
	w = httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/auth/linkedin/callback?code=cd&state=ls", nil)
	c.Request.AddCookie(&http.Cookie{Name: linkedinStateCookie, Value: "ls"})
	c.Request.AddCookie(&http.Cookie{Name: googleStateCookie, Value: "other"})
	LinkedInCallback(svc)(c)
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, api.OAuthCallbackRequest{Code: "cd", State: "ls", CookieState: "ls"}, gotReq, "reads its own cookie only")
	assert.Negative(t, w.Result().Cookies()[0].MaxAge, "state cookie is cleared")

	unavailable := fakeAuth{lstart: func() (*api.OAuthStart, *models.ApiError) {
		return nil, &models.ApiError{Code: http.StatusServiceUnavailable, Error: errors.New("linkedin sign-in unavailable")}
	}}
	w = do(LinkedInSignIn(unavailable), http.MethodGet, "/auth/linkedin", "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"linkedin sign-in unavailable"`)
}

func TestMicrosoftHandlers(t *testing.T) {
	var gotReq api.OAuthCallbackRequest
	svc := fakeAuth{
		mstart: func() (*api.OAuthStart, *models.ApiError) {
			return &api.OAuthStart{URL: "https://login.microsoft.example/consent", State: "ms"}, nil
		},
		mcb: func(r api.OAuthCallbackRequest) (*api.OAuthRedirect, *models.ApiError) {
			gotReq = r
			return &api.OAuthRedirect{URL: "http://front/auth/callback#access_token=a"}, nil
		},
	}

	w := do(MicrosoftSignIn(svc), http.MethodGet, "/auth/microsoft", "")
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, "https://login.microsoft.example/consent", w.Header().Get("Location"))
	cookie := w.Result().Cookies()[0]
	assert.Equal(t, microsoftStateCookie, cookie.Name)
	assert.Equal(t, "ms", cookie.Value)
	assert.Equal(t, "/", cookie.Path)
	assert.True(t, cookie.HttpOnly)

	gin.SetMode(gin.TestMode)
	w = httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/auth/microsoft/callback?code=cd&state=ms", nil)
	c.Request.AddCookie(&http.Cookie{Name: microsoftStateCookie, Value: "ms"})
	c.Request.AddCookie(&http.Cookie{Name: linkedinStateCookie, Value: "other"})
	MicrosoftCallback(svc)(c)
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, api.OAuthCallbackRequest{Code: "cd", State: "ms", CookieState: "ms"}, gotReq, "reads its own cookie only")
	assert.Negative(t, w.Result().Cookies()[0].MaxAge, "state cookie is cleared")

	unavailable := fakeAuth{mstart: func() (*api.OAuthStart, *models.ApiError) {
		return nil, &models.ApiError{Code: http.StatusServiceUnavailable, Error: errors.New("microsoft sign-in unavailable")}
	}}
	w = do(MicrosoftSignIn(unavailable), http.MethodGet, "/auth/microsoft", "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"microsoft sign-in unavailable"`)
}

func TestVerifyEmailAndResendHandlers(t *testing.T) {
	svc := fakeAuth{
		verify: func(r api.VerifyEmailRequest) (*api.AuthResponse, *models.ApiError) {
			if r.Code != "123456" {
				return nil, &models.ApiError{Code: http.StatusBadRequest, Error: errors.New("invalid or expired code")}
			}
			return &api.AuthResponse{AccessToken: "a", RefreshToken: "r"}, nil
		},
		resend: func(api.ResendVerificationRequest) (*api.MessageResponse, *models.ApiError) {
			return &api.MessageResponse{Message: "sent"}, nil
		},
	}
	w := do(VerifyEmail(svc), http.MethodPost, "/auth/verify-email", `{"email":"ann@example.com","code":"123456"}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"access_token":"a"`)

	w = do(VerifyEmail(svc), http.MethodPost, "/auth/verify-email", `{"email":"ann@example.com","code":"654321"}`)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	for _, body := range []string{`{}`, `{"email":"ann@example.com","code":"12345"}`, `{"email":"ann@example.com","code":"abcdef"}`, `{"email":"bad","code":"123456"}`} {
		assert.Equal(t, http.StatusBadRequest, do(VerifyEmail(svc), http.MethodPost, "/auth/verify-email", body).Code, body)
	}

	w = do(ResendVerification(svc), http.MethodPost, "/auth/resend-verification", `{"email":"ann@example.com"}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, http.StatusBadRequest, do(ResendVerification(svc), http.MethodPost, "/auth/resend-verification", `{"email":"bad"}`).Code)
}
