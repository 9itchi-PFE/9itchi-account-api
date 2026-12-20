package handlers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/services"

	"github.com/gin-gonic/gin"
)

// Signup: POST /auth/signup (public) create candidate account.
func Signup(svc services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.SignupRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.Signup(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusCreated, result)
	}
}

// Login: POST /auth/login (public) email + password login, returns encrypted JWT.
func Login(svc services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.LoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.Login(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// RefreshToken: POST /auth/refresh (public) rotate access token.
func RefreshToken(svc services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.RefreshTokenRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.RefreshToken(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// Logout: POST /auth/logout (user) invalidate refresh token.
func Logout(svc services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.LogoutRequest
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.Logout(c.Request.Context(), c.GetString("user_id"), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// ForgotPassword: POST /auth/forgot-password (public) send reset code.
func ForgotPassword(svc services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ForgotPasswordRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.ForgotPassword(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// VerifyEmail: POST /auth/verify-email (public) check the emailed code and sign the user in.
func VerifyEmail(svc services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.VerifyEmailRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.VerifyEmail(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// ResendVerification: POST /auth/resend-verification (public) email a new code; always a generic answer.
func ResendVerification(svc services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ResendVerificationRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.ResendVerification(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// ResetPassword: POST /auth/reset-password (public) apply reset code.
func ResetPassword(svc services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ResetPasswordRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.ResetPassword(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

const (
	googleStateCookie    = "google_oauth_state"
	linkedinStateCookie  = "linkedin_oauth_state"
	microsoftStateCookie = "microsoft_oauth_state"
	// firstTouchCookie keeps the first touch (sent by the client on the sign-in link) through the provider round trip.
	firstTouchCookie = "first_touch"
	oauthStateMaxAge = 10 * 60
	// The service sits behind a gateway prefix (/api/account), so a provider-specific path would never match the browser URL.
	oauthCookiePath = "/"
)

// GoogleSignIn: GET /auth/google (public) start Google OAuth2 sign-in.
func GoogleSignIn(svc services.AuthService) gin.HandlerFunc {
	return oauthSignIn(svc.GoogleSignIn, googleStateCookie, oauthCookiePath)
}

// GoogleCallback: GET /auth/google/callback (public) finish Google OAuth2 sign-in.
func GoogleCallback(svc services.AuthService) gin.HandlerFunc {
	return oauthCallback(svc.GoogleCallback, googleStateCookie, oauthCookiePath)
}

// LinkedInSignIn: GET /auth/linkedin (public) start LinkedIn OpenID Connect sign-in.
func LinkedInSignIn(svc services.AuthService) gin.HandlerFunc {
	return oauthSignIn(svc.LinkedInSignIn, linkedinStateCookie, oauthCookiePath)
}

// LinkedInCallback: GET /auth/linkedin/callback (public) finish LinkedIn sign-in.
func LinkedInCallback(svc services.AuthService) gin.HandlerFunc {
	return oauthCallback(svc.LinkedInCallback, linkedinStateCookie, oauthCookiePath)
}

// MicrosoftSignIn: GET /auth/microsoft (public) start Microsoft (Entra ID) OpenID Connect sign-in.
func MicrosoftSignIn(svc services.AuthService) gin.HandlerFunc {
	return oauthSignIn(svc.MicrosoftSignIn, microsoftStateCookie, oauthCookiePath)
}

// MicrosoftCallback: GET /auth/microsoft/callback (public) finish Microsoft sign-in.
func MicrosoftCallback(svc services.AuthService) gin.HandlerFunc {
	return oauthCallback(svc.MicrosoftCallback, microsoftStateCookie, oauthCookiePath)
}

// oauthSignIn stores the state in an HttpOnly cookie scoped to the provider path and redirects to the consent page.
// A first touch in the query (ref, utm_source, utm_medium, utm_campaign, landing) goes in a second cookie, cleaned.
func oauthSignIn(start func(context.Context) (*api.OAuthStart, *models.ApiError), cookie, path string) gin.HandlerFunc {
	return func(c *gin.Context) {
		res, apiErr := start(c.Request.Context())
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(cookie, res.State, oauthStateMaxAge, path, "", isHTTPS(c), true)
		if touch := services.CleanFirstTouch(&api.FirstTouch{
			Referrer: c.Query("ref"), UTMSource: c.Query("utm_source"), UTMMedium: c.Query("utm_medium"),
			UTMCampaign: c.Query("utm_campaign"), Landing: c.Query("landing"),
		}); touch != nil {
			c.SetCookie(firstTouchCookie, url.Values{
				"ref": {touch.Referrer}, "utm_source": {touch.UTMSource}, "utm_medium": {touch.UTMMedium},
				"utm_campaign": {touch.UTMCampaign}, "landing": {touch.Landing},
			}.Encode(), oauthStateMaxAge, path, "", isHTTPS(c), true)
		}
		c.Redirect(http.StatusFound, res.URL)
	}
}

// oauthCallback hands the query values and the state cookie to the service, clears the cookies and follows its redirect.
func oauthCallback(finish func(context.Context, api.OAuthCallbackRequest) (*api.OAuthRedirect, *models.ApiError), cookie, path string) gin.HandlerFunc {
	return func(c *gin.Context) {
		cookieState, _ := c.Cookie(cookie)
		var touch *api.FirstTouch
		if raw, err := c.Cookie(firstTouchCookie); err == nil {
			if v, err := url.ParseQuery(raw); err == nil {
				touch = &api.FirstTouch{Referrer: v.Get("ref"), UTMSource: v.Get("utm_source"), UTMMedium: v.Get("utm_medium"),
					UTMCampaign: v.Get("utm_campaign"), Landing: v.Get("landing")}
			}
		}
		res, apiErr := finish(c.Request.Context(), api.OAuthCallbackRequest{
			Code:        c.Query("code"),
			State:       c.Query("state"),
			CookieState: cookieState,
			FirstTouch:  touch,
		})
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(cookie, "", -1, path, "", isHTTPS(c), true)
		if touch != nil {
			c.SetCookie(firstTouchCookie, "", -1, path, "", isHTTPS(c), true)
		}
		c.Redirect(http.StatusFound, res.URL)
	}
}

func isHTTPS(c *gin.Context) bool {
	return c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
}
