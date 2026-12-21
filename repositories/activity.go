package repositories

import (
	"context"

	"9itchi-account-api/models/db"

	"github.com/jackc/pgx/v5"
)

// tunisToday is the current calendar day in Tunis, the day activity is counted on.
const tunisToday = `(now() AT TIME ZONE 'Africa/Tunis')::date`

// ActivityRepository keeps what each student does in the product: one row per student and Tunis day. The rows go
// with the account (ON DELETE CASCADE), which is the whole retention rule.
type ActivityRepository interface {
	// Record adds one batch of clicks on a page to today's row and moves users.last_active_at to now.
	// ErrNotFound when the user does not exist.
	Record(ctx context.Context, userID, page string, interactions int) error
	// Days returns the active days of the last `days` Tunis days (today included), oldest first.
	Days(ctx context.Context, userID string, days int) ([]db.ActivityDay, error)
	// Overview lists the candidates, the most recently active first (never active last), with the counters of the
	// last `days` Tunis days, and how many candidates there are.
	Overview(ctx context.Context, days, limit, offset int) ([]db.ActivityOverview, int, error)
}

type activityRepository struct {
	store *Store
}

func NewActivityRepository(store *Store) ActivityRepository {
	return &activityRepository{store: store}
}

func (r *activityRepository) Record(ctx context.Context, userID, page string, interactions int) error {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	// One statement, one round trip. The day row is only written for a user who exists (the UPDATE returns no row
	// otherwise). A new page is counted when it differs from the last page seen on that day.
	tag, err := r.store.Conn(ctx).Exec(ctx, `
		WITH touched AS (
			UPDATE users SET last_active_at = now() WHERE id = $1 RETURNING id
		)
		INSERT INTO user_activity_days (user_id, day, interactions, pages, last_page, last_at)
		SELECT id, `+tunisToday+`, $3, 1, $2, now() FROM touched
		ON CONFLICT (user_id, day) DO UPDATE SET
			interactions = user_activity_days.interactions + EXCLUDED.interactions,
			pages = user_activity_days.pages + CASE WHEN user_activity_days.last_page = EXCLUDED.last_page THEN 0 ELSE 1 END,
			last_page = EXCLUDED.last_page,
			last_at = EXCLUDED.last_at`, userID, page, interactions)
	if err != nil {
		return MapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *activityRepository) Days(ctx context.Context, userID string, days int) ([]db.ActivityDay, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	rows, err := r.store.Conn(ctx).Query(ctx, `
		SELECT day, interactions, pages, last_page, last_at FROM user_activity_days
		WHERE user_id = $1 AND day > `+tunisToday+` - $2::int ORDER BY day`, userID, days)
	if err != nil {
		return nil, MapError(err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[db.ActivityDay])
	return items, MapError(err)
}

func (r *activityRepository) Overview(ctx context.Context, days, limit, offset int) ([]db.ActivityOverview, int, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	var total int
	if err := r.store.Conn(ctx).QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'candidate'`).Scan(&total); err != nil {
		return nil, 0, MapError(err)
	}
	rows, err := r.store.Conn(ctx).Query(ctx, `
		SELECT u.id, u.name, u.email, u.email_verified, u.created_at,
			(SELECT max(t.created_at) FROM refresh_tokens t WHERE t.user_id = u.id) AS last_login_at,
			u.last_active_at,
			COALESCE(w.active_days, 0)::int AS active_days,
			COALESCE(w.interactions, 0)::int AS interactions,
			COALESCE((SELECT d.last_page FROM user_activity_days d WHERE d.user_id = u.id ORDER BY d.day DESC LIMIT 1), '') AS last_page
		FROM users u
		LEFT JOIN (
			SELECT user_id, count(*) AS active_days, sum(interactions) AS interactions
			FROM user_activity_days WHERE day > `+tunisToday+` - $1::int GROUP BY user_id
		) w ON w.user_id = u.id
		WHERE u.role = 'candidate'
		ORDER BY u.last_active_at DESC NULLS LAST, u.created_at DESC, u.id
		LIMIT $2 OFFSET $3`, days, limit, offset)
	if err != nil {
		return nil, 0, MapError(err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[db.ActivityOverview])
	if err != nil {
		return nil, 0, MapError(err)
	}
	return items, total, nil
}
