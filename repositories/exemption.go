package repositories

import (
	"context"

	"9itchi-account-api/models/db"

	"github.com/jackc/pgx/v5"
)

const exemptionColumns = `domain, created_by, created_at`

// VerificationExemptionRepository keeps the email domains whose signups skip the verification code.
type VerificationExemptionRepository interface {
	// List returns every exempt domain, sorted by domain.
	List(ctx context.Context) ([]db.VerificationExemption, error)
	// Create adds a domain; ErrConflict when it is already exempt.
	Create(ctx context.Context, e *db.VerificationExemption) (*db.VerificationExemption, error)
	// Delete removes a domain; ErrNotFound when it is not exempt.
	Delete(ctx context.Context, domain string) error
	// Exists tells whether a domain (exact, lower-case) is exempt.
	Exists(ctx context.Context, domain string) (bool, error)
}

type exemptionRepository struct {
	store *Store
}

func NewVerificationExemptionRepository(store *Store) VerificationExemptionRepository {
	return &exemptionRepository{store: store}
}

func (r *exemptionRepository) List(ctx context.Context) ([]db.VerificationExemption, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	rows, err := r.store.Conn(ctx).Query(ctx, `SELECT `+exemptionColumns+` FROM verification_exemptions ORDER BY domain`)
	if err != nil {
		return nil, MapError(err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[db.VerificationExemption])
	return items, MapError(err)
}

func (r *exemptionRepository) Create(ctx context.Context, e *db.VerificationExemption) (*db.VerificationExemption, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	rows, err := r.store.Conn(ctx).Query(ctx, `
		INSERT INTO verification_exemptions (domain, created_by) VALUES ($1, $2)
		RETURNING `+exemptionColumns, e.Domain, e.CreatedBy)
	if err != nil {
		return nil, MapError(err)
	}
	out, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[db.VerificationExemption])
	return out, MapError(err)
}

func (r *exemptionRepository) Delete(ctx context.Context, domain string) error {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	tag, err := r.store.Conn(ctx).Exec(ctx, `DELETE FROM verification_exemptions WHERE domain = $1`, domain)
	if err != nil {
		return MapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *exemptionRepository) Exists(ctx context.Context, domain string) (bool, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	var ok bool
	err := r.store.Conn(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM verification_exemptions WHERE domain = $1)`, domain).Scan(&ok)
	return ok, MapError(err)
}
