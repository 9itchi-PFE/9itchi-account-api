package api

// SignupRequest is the validated body of Signup.
type SignupRequest struct {
	Name     string `json:"name" binding:"required,max=100"`
	Email    string `json:"email" binding:"required,email,max=254"`
	Password string `json:"password" binding:"required,min=8,max=72"`
	// School is optional: a short code such as ENIS chosen on the sign-up screen.
	School string `json:"school" binding:"max=120"`
	// Language is optional: the language of the interface at sign-up (fr when absent).
	Language string `json:"language" binding:"omitempty,oneof=fr en ar"`
	// FirstTouch is optional: how the student first reached the site. Anything invalid in it is dropped, never refused.
	FirstTouch *FirstTouch `json:"first_touch"`
}

// FirstTouch is where a student first came from: the referrer's hostname, the campaign tags and the landing page path
// (ids folded). No name, no email, no id. Saved once when the account is created.
type FirstTouch struct {
	Referrer    string `json:"referrer,omitempty"`
	UTMSource   string `json:"utm_source,omitempty"`
	UTMMedium   string `json:"utm_medium,omitempty"`
	UTMCampaign string `json:"utm_campaign,omitempty"`
	Landing     string `json:"landing,omitempty"`
}

// VerifyEmailRequest is the validated body of VerifyEmail.
type VerifyEmailRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
	Code  string `json:"code" binding:"required,len=6,numeric"`
}

// ResendVerificationRequest is the validated body of ResendVerification.
type ResendVerificationRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
}

// VerificationRequiredResponse is returned by signup: the account exists, a code was emailed, no session yet. For an
// email domain exempt from the code, VerificationRequired is false and the embedded AuthResponse carries the session.
type VerificationRequiredResponse struct {
	Email                string `json:"email"`
	VerificationRequired bool   `json:"verification_required"`
	*AuthResponse
}

// LoginRequest is the validated body of Login.
type LoginRequest struct {
	Email    string `json:"email" binding:"required,max=254"`
	Password string `json:"password" binding:"required,max=128"`
}

// RefreshTokenRequest is the validated body of RefreshToken.
type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// LogoutRequest is the optional body of Logout; without refresh_token every session of the user is revoked.
type LogoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// ForgotPasswordRequest is the validated body of ForgotPassword.
type ForgotPasswordRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
}

// ResetPasswordRequest is the validated body of ResetPassword.
type ResetPasswordRequest struct {
	Email       string `json:"email" binding:"required,email,max=254"`
	Code        string `json:"code" binding:"required,len=6,numeric"`
	NewPassword string `json:"new_password" binding:"required,min=8,max=72"`
}

// AuthResponse is returned by login and verify-email.
type AuthResponse struct {
	User         UserResponse `json:"user"`
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
}

// TokenResponse is returned by refresh.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// OAuthStart is what the handler needs to begin a provider sign-in: the consent URL and the state to store in the cookie.
type OAuthStart struct {
	URL   string
	State string
}

// OAuthCallbackRequest carries the callback query values and the state cookie.
type OAuthCallbackRequest struct {
	Code        string
	State       string
	CookieState string
	// FirstTouch is what the student's browser sent when the sign-in began (kept in a cookie); nil when nothing.
	FirstTouch *FirstTouch
}

// OAuthRedirect is the browser redirect target after the callback (success or failure).
type OAuthRedirect struct {
	URL string
}

// Google* keep the original Google names working.
type (
	GoogleStart           = OAuthStart
	GoogleCallbackRequest = OAuthCallbackRequest
	GoogleRedirect        = OAuthRedirect
)

// MessageResponse is a plain acknowledgement body.
type MessageResponse struct {
	Message string `json:"message"`
}
