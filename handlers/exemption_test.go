package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

type fakeExemptions struct {
	by, domain string
	err        *models.ApiError
}

var exemptAt = time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)

func (f *fakeExemptions) List(context.Context) (*api.ListVerificationExemptionsResponse, *models.ApiError) {
	if f.err != nil {
		return nil, f.err
	}
	return &api.ListVerificationExemptionsResponse{Items: []api.VerificationExemptionResponse{{Domain: "iit.ens.tn", CreatedAt: exemptAt}}}, nil
}

func (f *fakeExemptions) Create(_ context.Context, adminID string, req api.CreateVerificationExemptionRequest) (*api.VerificationExemptionResponse, *models.ApiError) {
	f.by, f.domain = adminID, req.Domain
	if f.err != nil {
		return nil, f.err
	}
	return &api.VerificationExemptionResponse{Domain: req.Domain, CreatedAt: exemptAt}, nil
}

func (f *fakeExemptions) Delete(_ context.Context, domain string) *models.ApiError {
	f.domain = domain
	return f.err
}

func exemptionCall(h gin.HandlerFunc, method, route, path, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Handle(method, route, func(c *gin.Context) { c.Set("user_id", "admin-1") }, h)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestVerificationExemptionHandlers(t *testing.T) {
	const base = "/admin/verification-exemptions"
	svc := &fakeExemptions{}

	w := exemptionCall(ListVerificationExemptions(svc), http.MethodGet, base, base, "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"items":[{"domain":"iit.ens.tn","created_at":"2026-11-28T10:00:00Z"}]}`, w.Body.String())

	w = exemptionCall(CreateVerificationExemption(svc), http.MethodPost, base, base, `{"domain":"iit.ens.tn"}`)
	assert.Equal(t, http.StatusCreated, w.Code)
	assert.JSONEq(t, `{"domain":"iit.ens.tn","created_at":"2026-11-28T10:00:00Z"}`, w.Body.String())
	assert.Equal(t, "admin-1", svc.by)

	w = exemptionCall(CreateVerificationExemption(svc), http.MethodPost, base, base, `not json`)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	w = exemptionCall(DeleteVerificationExemption(svc), http.MethodDelete, base+"/:domain", base+"/iit.ens.tn", "")
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Equal(t, "iit.ens.tn", svc.domain)

	svc.err = &models.ApiError{Code: http.StatusConflict, Error: errors.New("domain already exempt")}
	w = exemptionCall(CreateVerificationExemption(svc), http.MethodPost, base, base, `{"domain":"iit.ens.tn"}`)
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"domain already exempt"`)

	svc.err = &models.ApiError{Code: http.StatusNotFound, Error: errors.New("domain not exempt")}
	w = exemptionCall(DeleteVerificationExemption(svc), http.MethodDelete, base+"/:domain", base+"/nope.tn", "")
	assert.Equal(t, http.StatusNotFound, w.Code)
	w = exemptionCall(ListVerificationExemptions(svc), http.MethodGet, base, base, "")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestSignupHandlerExemptDomainReturnsTokens(t *testing.T) {
	svc := fakeAuth{signup: func(r api.SignupRequest) (*api.VerificationRequiredResponse, *models.ApiError) {
		return &api.VerificationRequiredResponse{Email: r.Email, VerificationRequired: false,
			AuthResponse: &api.AuthResponse{User: api.UserResponse{ID: "u-1", Email: r.Email}, AccessToken: "a", RefreshToken: "r"}}, nil
	}}
	w := do(Signup(svc), http.MethodPost, "/auth/signup", `{"name":"Ann","email":"ann@iit.ens.tn","password":"Passw0rdX"}`)
	assert.Equal(t, http.StatusCreated, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, `"verification_required":false`)
	assert.Contains(t, body, `"email":"ann@iit.ens.tn"`)
	assert.Contains(t, body, `"access_token":"a"`)
	assert.Contains(t, body, `"refresh_token":"r"`)
	assert.Contains(t, body, `"user":{`)
}
