// Package mocks holds hand-written in-memory fakes of the repository interfaces for service tests.
package mocks

import (
	"context"
	"fmt"
	"sort"
	"time"

	"9itchi-account-api/core"
	"9itchi-account-api/models/db"
	"9itchi-account-api/repositories"
)

// Transactor runs fn directly (no real transaction).
type Transactor struct{}

func (Transactor) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

// UserRepo is an in-memory UserRepository. Err, when set, is returned by every method.
type UserRepo struct {
	Err        error
	Users      map[string]*db.User
	LastFilter repositories.UserFilter
	seq        int
}

func NewUserRepo() *UserRepo { return &UserRepo{Users: map[string]*db.User{}} }

// Add inserts a user with a generated uuid-shaped id when none is set.
func (m *UserRepo) Add(u *db.User) *db.User {
	if u.ID == "" {
		m.seq++
		u.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", m.seq)
	}
	m.Users[u.ID] = u
	return u
}

func (m *UserRepo) find(pred func(*db.User) bool) (*db.User, error) {
	for _, u := range m.Users {
		if pred(u) {
			c := *u
			return &c, nil
		}
	}
	return nil, repositories.ErrNotFound
}

func (m *UserRepo) Create(_ context.Context, u *db.User) (*db.User, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	if _, err := m.find(func(x *db.User) bool { return x.Email == u.Email }); err == nil {
		return nil, repositories.ErrConflict
	}
	c := *u
	if c.Language == "" {
		c.Language = db.DefaultLanguage
	}
	m.Add(&c)
	r := c
	return &r, nil
}

func (m *UserRepo) GetByID(_ context.Context, id string) (*db.User, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	return m.find(func(x *db.User) bool { return x.ID == id })
}

func (m *UserRepo) GetByEmail(_ context.Context, email string) (*db.User, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	return m.find(func(x *db.User) bool { return x.Email == email })
}

func (m *UserRepo) UpdateProfile(_ context.Context, id, name string, patch repositories.ProfilePatch) (*db.User, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	u, ok := m.Users[id]
	if !ok {
		return nil, repositories.ErrNotFound
	}
	u.Name = name
	set := func(to **string, v *string) {
		switch {
		case v == nil:
		case *v == "":
			*to = nil
		default:
			s := *v
			*to = &s
		}
	}
	set(&u.School, patch.School)
	set(&u.Phone, patch.Phone)
	set(&u.City, patch.City)
	set(&u.Speciality, patch.Speciality)
	set(&u.Year, patch.Year)
	set(&u.LinkedIn, patch.LinkedIn)
	set(&u.GitHub, patch.GitHub)
	c := *u
	return &c, nil
}

func (m *UserRepo) UpdateLanguage(_ context.Context, id, language string) (*db.User, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	u, ok := m.Users[id]
	if !ok {
		return nil, repositories.ErrNotFound
	}
	u.Language = language
	r := *u
	return &r, nil
}

func (m *UserRepo) UpdateName(_ context.Context, id, name string) (*db.User, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	u, ok := m.Users[id]
	if !ok {
		return nil, repositories.ErrNotFound
	}
	u.Name = name
	c := *u
	return &c, nil
}

func (m *UserRepo) UpdateStatus(_ context.Context, id, status string) (*db.User, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	u, ok := m.Users[id]
	if !ok {
		return nil, repositories.ErrNotFound
	}
	u.Status = status
	c := *u
	return &c, nil
}

func (m *UserRepo) MarkEmailVerified(_ context.Context, id string) (*db.User, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	u, ok := m.Users[id]
	if !ok {
		return nil, repositories.ErrNotFound
	}
	u.EmailVerified = true
	c := *u
	return &c, nil
}

func (m *UserRepo) UpdatePassword(_ context.Context, id, hash string) error {
	if m.Err != nil {
		return m.Err
	}
	u, ok := m.Users[id]
	if !ok {
		return repositories.ErrNotFound
	}
	u.PasswordHash = hash
	return nil
}

func (m *UserRepo) Delete(_ context.Context, id string) error {
	if m.Err != nil {
		return m.Err
	}
	if _, ok := m.Users[id]; !ok {
		return repositories.ErrNotFound
	}
	delete(m.Users, id)
	return nil
}

func (m *UserRepo) List(_ context.Context, f repositories.UserFilter) ([]db.User, int, error) {
	m.LastFilter = f
	if m.Err != nil {
		return nil, 0, m.Err
	}
	var out []db.User
	for _, u := range m.Users {
		out = append(out, *u)
	}
	return out, len(out), nil
}

func (m *UserRepo) AdminExists(_ context.Context) (bool, error) {
	if m.Err != nil {
		return false, m.Err
	}
	_, err := m.find(func(x *db.User) bool { return x.Role == db.RoleAdmin })
	return err == nil, nil
}

// AuthRepo is an in-memory AuthRepository. Err, when set, is returned by every method.
type AuthRepo struct {
	Err     error
	Tokens  map[string]*db.RefreshToken      // by hash
	Resets  map[string]*db.PasswordReset     // by id
	Verifs  map[string]*db.EmailVerification // by id
	nextRst int
}

func NewAuthRepo() *AuthRepo {
	return &AuthRepo{Tokens: map[string]*db.RefreshToken{}, Resets: map[string]*db.PasswordReset{}, Verifs: map[string]*db.EmailVerification{}}
}

func (m *AuthRepo) CreateRefreshToken(_ context.Context, userID, hash string, exp time.Time) error {
	if m.Err != nil {
		return m.Err
	}
	m.Tokens[hash] = &db.RefreshToken{UserID: userID, TokenHash: hash, ExpiresAt: exp}
	return nil
}

func (m *AuthRepo) ConsumeRefreshToken(_ context.Context, hash string) (*db.RefreshToken, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	t, ok := m.Tokens[hash]
	if !ok || !t.ExpiresAt.After(time.Now()) {
		return nil, repositories.ErrNotFound
	}
	now := time.Now()
	switch {
	case t.RevokedAt == nil:
		t.RevokedAt, t.RotatedAt = &now, &now
	case t.RotatedAt == nil || now.Sub(*t.RotatedAt) > repositories.RefreshGrace:
		return nil, repositories.ErrNotFound
	}
	c := *t
	return &c, nil
}

func (m *AuthRepo) RevokeRefreshToken(_ context.Context, userID, hash string) error {
	if m.Err != nil {
		return m.Err
	}
	if t, ok := m.Tokens[hash]; ok && t.UserID == userID {
		m.revoke(t, time.Now())
	}
	return nil
}

func (m *AuthRepo) RevokeAllRefreshTokens(_ context.Context, userID string) error {
	if m.Err != nil {
		return m.Err
	}
	now := time.Now()
	for _, t := range m.Tokens {
		if t.UserID == userID {
			m.revoke(t, now)
		}
	}
	return nil
}

func (m *AuthRepo) revoke(t *db.RefreshToken, now time.Time) {
	if t.RevokedAt == nil {
		t.RevokedAt = &now
	}
	t.RotatedAt = nil
}

func (m *AuthRepo) CreatePasswordReset(_ context.Context, userID, codeHash string, exp time.Time) error {
	return m.createCode(m.Resets, userID, codeHash, exp)
}

func (m *AuthRepo) GetLatestPasswordReset(_ context.Context, userID string) (*db.PasswordReset, error) {
	return m.latestCode(m.Resets, userID)
}

func (m *AuthRepo) RecordResetAttempt(_ context.Context, id string) (int, error) {
	return m.recordAttempt(m.Resets, id)
}

func (m *AuthRepo) MarkPasswordResetUsed(_ context.Context, id string) error {
	return m.markUsed(m.Resets, id)
}

func (m *AuthRepo) CreateEmailVerification(_ context.Context, userID, codeHash string, exp time.Time) error {
	return m.createCode(m.Verifs, userID, codeHash, exp)
}

func (m *AuthRepo) GetLatestEmailVerification(_ context.Context, userID string) (*db.EmailVerification, error) {
	return m.latestCode(m.Verifs, userID)
}

func (m *AuthRepo) RecordVerificationAttempt(_ context.Context, id string) (int, error) {
	return m.recordAttempt(m.Verifs, id)
}

func (m *AuthRepo) MarkEmailVerificationUsed(_ context.Context, id string) error {
	return m.markUsed(m.Verifs, id)
}

// createCode replaces the user's previous code, like the real table.
func (m *AuthRepo) createCode(codes map[string]*db.OneTimeCode, userID, codeHash string, exp time.Time) error {
	if m.Err != nil {
		return m.Err
	}
	for id, r := range codes {
		if r.UserID == userID {
			delete(codes, id)
		}
	}
	m.nextRst++
	id := string(rune('a' + m.nextRst))
	codes[id] = &db.OneTimeCode{ID: id, UserID: userID, CodeHash: codeHash, ExpiresAt: exp, CreatedAt: time.Now()}
	return nil
}

func (m *AuthRepo) latestCode(codes map[string]*db.OneTimeCode, userID string) (*db.OneTimeCode, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	for _, r := range codes {
		if r.UserID == userID && r.UsedAt == nil {
			c := *r
			return &c, nil
		}
	}
	return nil, repositories.ErrNotFound
}

func (m *AuthRepo) recordAttempt(codes map[string]*db.OneTimeCode, id string) (int, error) {
	if m.Err != nil {
		return 0, m.Err
	}
	r, ok := codes[id]
	if !ok {
		return 0, repositories.ErrNotFound
	}
	r.Attempts++
	return r.Attempts, nil
}

func (m *AuthRepo) markUsed(codes map[string]*db.OneTimeCode, id string) error {
	if m.Err != nil {
		return m.Err
	}
	r, ok := codes[id]
	if !ok || r.UsedAt != nil {
		return repositories.ErrNotFound
	}
	now := time.Now()
	r.UsedAt = &now
	return nil
}

// Mailer records the last reset code and the last verification code instead of sending them.
type Mailer struct {
	Err   error
	Email string
	Lang  string
	Code  string
	// Verifications counts the verification emails; VerifyCode is the last one.
	Verifications int
	VerifyEmail   string
	VerifyCode    string
}

func (m *Mailer) SendPasswordResetCode(_ context.Context, email, lang, code string) error {
	m.Email, m.Lang, m.Code = email, lang, code
	return m.Err
}

func (m *Mailer) SendVerificationCode(_ context.Context, email, lang, code string) error {
	m.Verifications++
	m.VerifyEmail, m.Lang, m.VerifyCode = email, lang, code
	return m.Err
}

// GoogleOAuth is a func-field fake of core.GoogleOAuth; it never touches the network.
type GoogleOAuth struct {
	AuthURLFn  func(state string) string
	ExchangeFn func(ctx context.Context, code string) (core.GoogleProfile, error)
}

func (g GoogleOAuth) AuthURL(state string) string { return g.AuthURLFn(state) }

func (g GoogleOAuth) Exchange(ctx context.Context, code string) (core.GoogleProfile, error) {
	return g.ExchangeFn(ctx, code)
}

// ExemptionRepo is an in-memory VerificationExemptionRepository. Err, when set, is returned by every method.
type ExemptionRepo struct {
	Err     error
	Domains map[string]*db.VerificationExemption
}

func NewExemptionRepo(domains ...string) *ExemptionRepo {
	m := &ExemptionRepo{Domains: map[string]*db.VerificationExemption{}}
	for _, d := range domains {
		m.Domains[d] = &db.VerificationExemption{Domain: d, CreatedAt: time.Now()}
	}
	return m
}

func (m *ExemptionRepo) List(context.Context) ([]db.VerificationExemption, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	out := make([]db.VerificationExemption, 0, len(m.Domains))
	for _, e := range m.Domains {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Domain < out[j].Domain })
	return out, nil
}

func (m *ExemptionRepo) Create(_ context.Context, e *db.VerificationExemption) (*db.VerificationExemption, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	if _, ok := m.Domains[e.Domain]; ok {
		return nil, repositories.ErrConflict
	}
	c := *e
	c.CreatedAt = time.Now()
	m.Domains[e.Domain] = &c
	return &c, nil
}

func (m *ExemptionRepo) Delete(_ context.Context, domain string) error {
	if m.Err != nil {
		return m.Err
	}
	if _, ok := m.Domains[domain]; !ok {
		return repositories.ErrNotFound
	}
	delete(m.Domains, domain)
	return nil
}

func (m *ExemptionRepo) Exists(_ context.Context, domain string) (bool, error) {
	if m.Err != nil {
		return false, m.Err
	}
	_, ok := m.Domains[domain]
	return ok, nil
}
