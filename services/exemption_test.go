package services

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
	"9itchi-account-api/services/mocks"
	"9itchi-account-api/utils"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerificationExemptionCreate(t *testing.T) {
	tests := []struct {
		name, domain, want string
		wantCode           int
	}{
		{"plain", "iit.ens.tn", "iit.ens.tn", 0},
		{"trimmed, lower-cased, leading @ dropped", "  @IIT.Ens.TN ", "iit.ens.tn", 0},
		{"hyphen and digits", "my-school2.tn", "my-school2.tn", 0},
		{"no dot", "localhost", "", http.StatusBadRequest},
		{"empty", "  ", "", http.StatusBadRequest},
		{"wildcard", "*.ens.tn", "", http.StatusBadRequest},
		{"full email", "ann@iit.ens.tn", "", http.StatusBadRequest},
		{"bad characters", "iit_ens.tn", "", http.StatusBadRequest},
		{"empty label", "iit..tn", "", http.StatusBadRequest},
		{"leading hyphen", "-iit.tn", "", http.StatusBadRequest},
		{"trailing dot", "iit.tn.", "", http.StatusBadRequest},
		{"too long", strings.Repeat("a.", 127) + "tn", "", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewExemptionRepo()
			svc := NewVerificationExemptionService(repo)
			res, apiErr := svc.Create(context.Background(), adminID, api.CreateVerificationExemptionRequest{Domain: tt.domain})
			if tt.wantCode != 0 {
				require.NotNil(t, apiErr)
				assert.Equal(t, tt.wantCode, apiErr.Code)
				assert.Equal(t, errInvalidDomain, apiErr.Error.Error())
				assert.Empty(t, repo.Domains)
				return
			}
			require.Nil(t, apiErr)
			assert.Equal(t, tt.want, res.Domain)
			assert.False(t, res.CreatedAt.IsZero())
			require.NotNil(t, repo.Domains[tt.want].CreatedBy)
			assert.Equal(t, adminID, *repo.Domains[tt.want].CreatedBy)
		})
	}
}

func TestVerificationExemptionConflictAndNotFound(t *testing.T) {
	repo := mocks.NewExemptionRepo("iit.ens.tn")
	svc := NewVerificationExemptionService(repo)
	ctx := context.Background()

	_, apiErr := svc.Create(ctx, adminID, api.CreateVerificationExemptionRequest{Domain: "@IIT.ens.tn"})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.Code)
	assert.Equal(t, errDomainExempt, apiErr.Error.Error())

	require.Nil(t, svc.Delete(ctx, "IIT.ens.tn"))
	assert.Empty(t, repo.Domains)
	apiErr = svc.Delete(ctx, "iit.ens.tn")
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.Code)
}

func TestVerificationExemptionList(t *testing.T) {
	repo := mocks.NewExemptionRepo("iit.ens.tn", "enis.tn")
	svc := NewVerificationExemptionService(repo)
	res, apiErr := svc.List(context.Background())
	require.Nil(t, apiErr)
	require.Len(t, res.Items, 2)
	assert.Equal(t, "enis.tn", res.Items[0].Domain)
	assert.Equal(t, "iit.ens.tn", res.Items[1].Domain)

	empty, apiErr := NewVerificationExemptionService(mocks.NewExemptionRepo()).List(context.Background())
	require.Nil(t, apiErr)
	assert.NotNil(t, empty.Items, "an empty list is [] not null")

	repo.Err = errors.New("boom")
	_, apiErr = svc.List(context.Background())
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusInternalServerError, apiErr.Code)
	_, apiErr = svc.Create(context.Background(), adminID, api.CreateVerificationExemptionRequest{Domain: "a.tn"})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusInternalServerError, apiErr.Code)
}

func TestSignupWithExemptDomainSignsInWithoutCode(t *testing.T) {
	e := newAuthEnv(testCfg)
	e.exemptions.Domains["iit.ens.tn"] = &db.VerificationExemption{Domain: "iit.ens.tn"}

	res, apiErr := e.svc.Signup(context.Background(), api.SignupRequest{Name: "Ann", Email: "Ann@IIT.ens.tn", Password: goodPassword})
	require.Nil(t, apiErr)
	assert.False(t, res.VerificationRequired)
	assert.Equal(t, "ann@iit.ens.tn", res.Email)
	require.NotNil(t, res.AuthResponse)
	assert.NotEmpty(t, res.AccessToken)
	assert.Contains(t, e.repo.Tokens, hashToken(res.RefreshToken))
	assert.Equal(t, 0, e.mailer.Verifications, "no code is sent")
	assert.Equal(t, []string{"user.registered"}, e.events.names)
	u, err := e.users.GetByEmail(context.Background(), "ann@iit.ens.tn")
	require.NoError(t, err)
	assert.False(t, u.EmailVerified, "the account stays unverified: free grants still need a real proof")
	claims, err := utils.ParseToken(testCfg, res.AccessToken)
	require.NoError(t, err)
	assert.True(t, claims.EmailVerified, "the token counts the exempt domain as verified: student discount")

	// Subdomains are not exempt.
	res, apiErr = e.svc.Signup(context.Background(), api.SignupRequest{Name: "Bob", Email: "bob@etud.iit.ens.tn", Password: goodPassword})
	require.Nil(t, apiErr)
	assert.True(t, res.VerificationRequired)
	assert.Nil(t, res.AuthResponse)
	assert.Equal(t, 1, e.mailer.Verifications)
}

func TestSignupFallsBackToCodeWhenExemptionLookupFails(t *testing.T) {
	e := newAuthEnv(testCfg)
	e.exemptions.Err = errors.New("boom")
	res, apiErr := e.svc.Signup(context.Background(), api.SignupRequest{Name: "Ann", Email: "ann@iit.ens.tn", Password: goodPassword})
	require.Nil(t, apiErr)
	assert.True(t, res.VerificationRequired)
	assert.Equal(t, 1, e.mailer.Verifications)
}

func TestLoginAndRefreshOfExemptUnverifiedUser(t *testing.T) {
	e := newAuthEnv(testCfg)
	e.exemptions.Domains["iit.ens.tn"] = &db.VerificationExemption{Domain: "iit.ens.tn"}
	u := e.addUser(t, "ann@iit.ens.tn", db.StatusActive)
	u.EmailVerified = false
	ctx := context.Background()

	login, apiErr := e.svc.Login(ctx, api.LoginRequest{Email: "ann@iit.ens.tn", Password: goodPassword})
	require.Nil(t, apiErr, "an exempt domain signs in unverified")
	assert.Equal(t, 0, e.mailer.Verifications, "no code is resent")
	tokens, apiErr := e.svc.RefreshToken(ctx, api.RefreshTokenRequest{RefreshToken: login.RefreshToken})
	require.Nil(t, apiErr)
	claims, err := utils.ParseToken(testCfg, tokens.AccessToken)
	require.NoError(t, err)
	assert.True(t, claims.EmailVerified)

	// The admin removes the domain: the user is blocked again at the next refresh and login.
	delete(e.exemptions.Domains, "iit.ens.tn")
	_, apiErr = e.svc.RefreshToken(ctx, api.RefreshTokenRequest{RefreshToken: tokens.RefreshToken})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusForbidden, apiErr.Code)
	assert.Equal(t, errNotVerified, apiErr.Error.Error())
	_, apiErr = e.svc.Login(ctx, api.LoginRequest{Email: "ann@iit.ens.tn", Password: goodPassword})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusForbidden, apiErr.Code)
	assert.Equal(t, 1, e.mailer.Verifications, "the normal flow resends a code at login")

	e.exemptions.Err = errors.New("boom")
	_, apiErr = e.svc.Login(ctx, api.LoginRequest{Email: "ann@iit.ens.tn", Password: goodPassword})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusInternalServerError, apiErr.Code)
}
