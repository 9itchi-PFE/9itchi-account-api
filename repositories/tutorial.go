package repositories

import (
	"context"

	"9itchi-account-api/models/db"

	"github.com/jackc/pgx/v5"
)

const tutorialColumns = `id, title, description, status, welcome, position, upload_id, asset_id, playback_id, duration, errored, created_at, updated_at`

// TutorialRepository keeps the video tutorials and what each student watched of them.
type TutorialRepository interface {
	// List returns every tutorial, drafts included, in the team's order.
	List(ctx context.Context) ([]db.Tutorial, error)
	// Get returns one tutorial; ErrNotFound when the id is unknown.
	Get(ctx context.Context, id string) (*db.Tutorial, error)
	// Create appends a tutorial. A welcome one replaces the current welcome video.
	Create(ctx context.Context, t *db.Tutorial) (*db.Tutorial, error)
	// Update replaces the words and state of a tutorial (not its video); same welcome rule. ErrNotFound when unknown.
	Update(ctx context.Context, t *db.Tutorial) (*db.Tutorial, error)
	// SetVideo records what Mux says of the video of a tutorial.
	SetVideo(ctx context.Context, id, assetID, playbackID string, duration int, errored bool) error
	// Progress returns what a user watched.
	Progress(ctx context.Context, userID string) ([]db.TutorialProgress, error)
	// SaveProgress records where a user is. The furthest percent and « completed » are never taken back.
	SaveProgress(ctx context.Context, userID string, p db.TutorialProgress) error
	// Stats counts plays and completions per tutorial.
	Stats(ctx context.Context) ([]db.TutorialStats, error)
	// WelcomeSeen tells whether a user closed the popup of this video.
	WelcomeSeen(ctx context.Context, userID, tutorialID string) (bool, error)
	// MarkWelcomeSeen records it; doing it twice is fine.
	MarkWelcomeSeen(ctx context.Context, userID, tutorialID string) error
}

type tutorialRepository struct {
	store *Store
}

func NewTutorialRepository(store *Store) TutorialRepository {
	return &tutorialRepository{store: store}
}

func (r *tutorialRepository) List(ctx context.Context) ([]db.Tutorial, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	rows, err := r.store.Conn(ctx).Query(ctx, `SELECT `+tutorialColumns+` FROM tutorials ORDER BY position, created_at`)
	if err != nil {
		return nil, MapError(err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[db.Tutorial])
	return items, MapError(err)
}

func (r *tutorialRepository) Get(ctx context.Context, id string) (*db.Tutorial, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	return r.one(ctx, `SELECT `+tutorialColumns+` FROM tutorials WHERE id = $1`, id)
}

func (r *tutorialRepository) one(ctx context.Context, sql string, args ...any) (*db.Tutorial, error) {
	rows, err := r.store.Conn(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, MapError(err)
	}
	out, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[db.Tutorial])
	return out, MapError(err)
}

func (r *tutorialRepository) Create(ctx context.Context, t *db.Tutorial) (out *db.Tutorial, err error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	err = r.store.WithTx(ctx, func(ctx context.Context) error {
		if t.Welcome {
			if _, err := r.store.Conn(ctx).Exec(ctx, `UPDATE tutorials SET welcome = false WHERE welcome`); err != nil {
				return MapError(err)
			}
		}
		out, err = r.one(ctx, `
			INSERT INTO tutorials (title, description, status, welcome, upload_id, position)
			VALUES ($1, $2, $3, $4, $5, (SELECT COALESCE(MAX(position), 0) + 1 FROM tutorials))
			RETURNING `+tutorialColumns, t.Title, t.Description, t.Status, t.Welcome, t.UploadID)
		return err
	})
	return out, err
}

func (r *tutorialRepository) Update(ctx context.Context, t *db.Tutorial) (out *db.Tutorial, err error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	err = r.store.WithTx(ctx, func(ctx context.Context) error {
		if t.Welcome {
			if _, err := r.store.Conn(ctx).Exec(ctx, `UPDATE tutorials SET welcome = false WHERE welcome AND id <> $1`, t.ID); err != nil {
				return MapError(err)
			}
		}
		out, err = r.one(ctx, `
			UPDATE tutorials SET title = $2, description = $3, status = $4, welcome = $5, updated_at = now()
			WHERE id = $1
			RETURNING `+tutorialColumns, t.ID, t.Title, t.Description, t.Status, t.Welcome)
		return err
	})
	return out, err
}

func (r *tutorialRepository) SetVideo(ctx context.Context, id, assetID, playbackID string, duration int, errored bool) error {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	_, err := r.store.Conn(ctx).Exec(ctx, `
		UPDATE tutorials SET asset_id = $2, playback_id = $3, duration = $4, errored = $5, updated_at = now()
		WHERE id = $1`, id, assetID, playbackID, duration, errored)
	return MapError(err)
}

func (r *tutorialRepository) Progress(ctx context.Context, userID string) ([]db.TutorialProgress, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	rows, err := r.store.Conn(ctx).Query(ctx, `SELECT tutorial_id, position, percent, completed FROM tutorial_progress WHERE user_id = $1`, userID)
	if err != nil {
		return nil, MapError(err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[db.TutorialProgress])
	return items, MapError(err)
}

func (r *tutorialRepository) SaveProgress(ctx context.Context, userID string, p db.TutorialProgress) error {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	_, err := r.store.Conn(ctx).Exec(ctx, `
		INSERT INTO tutorial_progress (user_id, tutorial_id, position, percent, completed)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, tutorial_id) DO UPDATE SET
			position = EXCLUDED.position,
			percent = GREATEST(tutorial_progress.percent, EXCLUDED.percent),
			completed = tutorial_progress.completed OR EXCLUDED.completed,
			updated_at = now()`, userID, p.TutorialID, p.Position, p.Percent, p.Completed)
	return MapError(err)
}

func (r *tutorialRepository) Stats(ctx context.Context) ([]db.TutorialStats, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	rows, err := r.store.Conn(ctx).Query(ctx, `
		SELECT tutorial_id, count(*) AS plays, count(*) FILTER (WHERE completed) AS completions
		FROM tutorial_progress GROUP BY tutorial_id`)
	if err != nil {
		return nil, MapError(err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[db.TutorialStats])
	return items, MapError(err)
}

func (r *tutorialRepository) WelcomeSeen(ctx context.Context, userID, tutorialID string) (bool, error) {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	var seen bool
	err := r.store.Conn(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tutorial_welcomes WHERE user_id = $1 AND tutorial_id = $2)`, userID, tutorialID).Scan(&seen)
	return seen, MapError(err)
}

func (r *tutorialRepository) MarkWelcomeSeen(ctx context.Context, userID, tutorialID string) error {
	ctx, cancel := QueryTimeout(ctx)
	defer cancel()
	_, err := r.store.Conn(ctx).Exec(ctx, `INSERT INTO tutorial_welcomes (user_id, tutorial_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, tutorialID)
	return MapError(err)
}
