package services

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
	"9itchi-account-api/repositories"
)

const (
	maxDomainLength    = 253
	errInvalidDomain   = "invalid domain"
	errDomainExempt    = "domain already exempt"
	errDomainNotExempt = "domain not exempt"
)

// domainLabelRe is one hostname label: a-z, 0-9 and -, 1 to 63 characters, no - at either end.
var domainLabelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// VerificationExemptionService is the admin list of email domains whose signups skip the verification code (school
// mail servers that junk our codes). Such accounts sign in without a code but their email stays unverified.
type VerificationExemptionService interface {
	// GET /admin/verification-exemptions: every exempt domain, sorted by domain
	List(ctx context.Context) (*api.ListVerificationExemptionsResponse, *models.ApiError)
	// POST /admin/verification-exemptions: exempt a domain (400 when not a hostname, 409 when already exempt)
	Create(ctx context.Context, adminID string, req api.CreateVerificationExemptionRequest) (*api.VerificationExemptionResponse, *models.ApiError)
	// DELETE /admin/verification-exemptions/:domain: remove a domain (404 when not exempt)
	Delete(ctx context.Context, domain string) *models.ApiError
}

type exemptionService struct {
	exemptions repositories.VerificationExemptionRepository
}

func NewVerificationExemptionService(exemptions repositories.VerificationExemptionRepository) VerificationExemptionService {
	return &exemptionService{exemptions: exemptions}
}

func (s *exemptionService) List(ctx context.Context) (*api.ListVerificationExemptionsResponse, *models.ApiError) {
	items, err := s.exemptions.List(ctx)
	if err != nil {
		return nil, internalError("list exemptions", err)
	}
	res := &api.ListVerificationExemptionsResponse{Items: make([]api.VerificationExemptionResponse, 0, len(items))}
	for i := range items {
		res.Items = append(res.Items, exemptionView(&items[i]))
	}
	return res, nil
}

func (s *exemptionService) Create(ctx context.Context, adminID string, req api.CreateVerificationExemptionRequest) (*api.VerificationExemptionResponse, *models.ApiError) {
	domain := normalizeDomain(req.Domain)
	if !validDomain(domain) {
		return nil, badRequest(errInvalidDomain)
	}
	var createdBy *string
	if isUUID(adminID) {
		createdBy = &adminID
	}
	created, err := s.exemptions.Create(ctx, &db.VerificationExemption{Domain: domain, CreatedBy: createdBy})
	if errors.Is(err, repositories.ErrConflict) {
		return nil, apiError(http.StatusConflict, errDomainExempt)
	}
	if err != nil {
		return nil, internalError("create exemption", err)
	}
	v := exemptionView(created)
	return &v, nil
}

func (s *exemptionService) Delete(ctx context.Context, domain string) *models.ApiError {
	err := s.exemptions.Delete(ctx, normalizeDomain(domain))
	if errors.Is(err, repositories.ErrNotFound) {
		return apiError(http.StatusNotFound, errDomainNotExempt)
	}
	if err != nil {
		return internalError("delete exemption", err)
	}
	return nil
}

// normalizeDomain trims, lower-cases and drops a leading "@" ("@IIT.ens.tn " -> "iit.ens.tn").
func normalizeDomain(domain string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), "@")
}

// validDomain accepts a hostname with at least one dot: labels of a-z, 0-9 and -, 253 characters at most.
func validDomain(domain string) bool {
	if len(domain) > maxDomainLength || !strings.Contains(domain, ".") {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if !domainLabelRe.MatchString(label) {
			return false
		}
	}
	return true
}

// emailDomain is the lower-cased part of an email after its last "@" ("" when there is none).
func emailDomain(email string) string {
	i := strings.LastIndex(email, "@")
	if i < 0 {
		return ""
	}
	return strings.ToLower(email[i+1:])
}

func exemptionView(e *db.VerificationExemption) api.VerificationExemptionResponse {
	return api.VerificationExemptionResponse{Domain: e.Domain, CreatedAt: e.CreatedAt}
}
