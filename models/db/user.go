package db

import "time"

const (
	RoleCandidate = "candidate"
	RoleAdmin     = "admin"

	StatusActive    = "active"
	StatusSuspended = "suspended"

	// DefaultLanguage is used when the client names none.
	DefaultLanguage = "fr"
)

// User maps table users.
type User struct {
	ID           string  `db:"id" json:"id"`
	Name         string  `db:"name" json:"name"`
	Email        string  `db:"email" json:"email"`
	PasswordHash string  `db:"password_hash" json:"-"`
	Role         string  `db:"role" json:"role"`
	Status       string  `db:"status" json:"status"`
	School       *string `db:"school" json:"school"`
	// The rest of the profile, all optional: Year is a short code (l3, m1, m2, ing1, ing2, ing3, other).
	Phone      *string `db:"phone" json:"phone"`
	City       *string `db:"city" json:"city"`
	Speciality *string `db:"speciality" json:"speciality"`
	Year       *string `db:"year" json:"year"`
	LinkedIn   *string `db:"linkedin" json:"linkedin"`
	GitHub     *string `db:"github" json:"github"`
	// HasPhoto says whether the user has a profile photo (the photo is read on its own).
	HasPhoto bool `db:"has_photo" json:"has_photo"`
	// EmailVerified says whether a Google or LinkedIn sign-in vouched for the email (password signups are not checked).
	EmailVerified bool `db:"email_verified" json:"email_verified"`
	// Language is the language 9itchi writes to the user in: fr, en or ar.
	Language  string    `db:"language" json:"language"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	// LastLoginAt is when the user last signed in or was kept signed in; nil if never.
	LastLoginAt *time.Time `db:"last_login_at" json:"last_login_at"`
	// LastActiveAt is the last time the student really used the product (a reported click); nil if never.
	LastActiveAt *time.Time `db:"last_active_at" json:"last_active_at"`
	// The first touch, saved once at registration and never changed: all nil for older accounts.
	FirstReferrer    *string `db:"first_referrer" json:"-"`
	FirstUTMSource   *string `db:"first_utm_source" json:"-"`
	FirstUTMMedium   *string `db:"first_utm_medium" json:"-"`
	FirstUTMCampaign *string `db:"first_utm_campaign" json:"-"`
	FirstLanding     *string `db:"first_landing" json:"-"`
}
