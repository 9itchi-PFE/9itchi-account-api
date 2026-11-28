package db

import "time"

// VerificationExemption is an email domain whose signups skip the verification code.
type VerificationExemption struct {
	Domain    string    `db:"domain"`
	CreatedBy *string   `db:"created_by"`
	CreatedAt time.Time `db:"created_at"`
}
