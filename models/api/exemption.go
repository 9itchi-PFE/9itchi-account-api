package api

import "time"

// VerificationExemptionResponse is one email domain whose signups skip the verification code.
type VerificationExemptionResponse struct {
	Domain    string    `json:"domain"`
	CreatedAt time.Time `json:"created_at"`
}

// ListVerificationExemptionsResponse is every exempt domain, sorted by domain.
type ListVerificationExemptionsResponse struct {
	Items []VerificationExemptionResponse `json:"items"`
}

// CreateVerificationExemptionRequest is the body of CreateVerificationExemption. Domain is trimmed, lower-cased and
// loses a leading "@"; it must then be a hostname (no wildcard).
type CreateVerificationExemptionRequest struct {
	Domain string `json:"domain"`
}
