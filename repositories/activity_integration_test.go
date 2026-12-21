//go:build integration

package repositories

import (
	"context"
	"testing"
	"time"

	"9itchi-account-api/models/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newActivityStudent(t *testing.T, users UserRepository, email, role string) *db.User {
	t.Helper()
	u, err := users.Create(context.Background(), &db.User{Name: email, Email: email, PasswordHash: "x", Role: role, Status: db.StatusActive})
	require.NoError(t, err)
	return u
}

func TestRecordActivityCountsPerTunisDay(t *testing.T) {
	store := newTestStore(t)
	users, activity := NewUserRepository(store), NewActivityRepository(store)
	ctx := context.Background()
	u := newActivityStudent(t, users, "act1@example.com", db.RoleCandidate)
	assert.Nil(t, u.LastActiveAt, "never active")

	require.NoError(t, activity.Record(ctx, u.ID, "/dashboard", 3))
	require.NoError(t, activity.Record(ctx, u.ID, "/dashboard", 2))
	require.NoError(t, activity.Record(ctx, u.ID, "/cv", 1))
	require.NoError(t, activity.Record(ctx, u.ID, "/dashboard", 4))

	days, err := activity.Days(ctx, u.ID, 30)
	require.NoError(t, err)
	require.Len(t, days, 1)
	assert.Equal(t, 10, days[0].Interactions)
	assert.Equal(t, 3, days[0].Pages, "the page changed twice after the first one; the same page twice is one")
	assert.Equal(t, "/dashboard", days[0].LastPage)
	assert.WithinDuration(t, time.Now(), days[0].LastAt, time.Minute)

	var today time.Time
	require.NoError(t, store.Conn(ctx).QueryRow(ctx, `SELECT `+tunisToday).Scan(&today))
	assert.Equal(t, today.Format("2006-01-02"), days[0].Day.Format("2006-01-02"))

	got, err := users.GetByID(ctx, u.ID)
	require.NoError(t, err)
	require.NotNil(t, got.LastActiveAt)
	assert.WithinDuration(t, time.Now(), *got.LastActiveAt, time.Minute)
	assert.Nil(t, got.LastLoginAt, "a click is not a sign-in")

	assert.ErrorIs(t, activity.Record(ctx, "99999999-9999-4999-8999-999999999999", "/x", 1), ErrNotFound)
}

func TestActivityDaysWindowAndErasure(t *testing.T) {
	store := newTestStore(t)
	users, activity := NewUserRepository(store), NewActivityRepository(store)
	ctx := context.Background()
	u := newActivityStudent(t, users, "act2@example.com", db.RoleCandidate)

	require.NoError(t, activity.Record(ctx, u.ID, "/today", 1))
	for _, ago := range []int{1, 29, 30, 90} {
		_, err := store.Conn(ctx).Exec(ctx, `INSERT INTO user_activity_days (user_id, day, interactions, pages, last_page) VALUES ($1, `+tunisToday+` - $2::int, 5, 1, '/old')`, u.ID, ago)
		require.NoError(t, err)
	}
	days, err := activity.Days(ctx, u.ID, 30)
	require.NoError(t, err)
	require.Len(t, days, 3, "today, 1 and 29 days ago are inside 30 days; 30 and 90 are not")
	assert.Equal(t, "/old", days[0].LastPage, "oldest first")
	assert.Equal(t, "/today", days[2].LastPage)

	require.NoError(t, users.Delete(ctx, u.ID))
	var n int
	require.NoError(t, store.Conn(ctx).QueryRow(ctx, `SELECT count(*) FROM user_activity_days WHERE user_id = $1`, u.ID).Scan(&n))
	assert.Equal(t, 0, n, "the days leave with the account")
}

func TestActivityOverview(t *testing.T) {
	store := newTestStore(t)
	users, activity := NewUserRepository(store), NewActivityRepository(store)
	ctx := context.Background()
	idle := newActivityStudent(t, users, "idle@example.com", db.RoleCandidate)
	older := newActivityStudent(t, users, "older@example.com", db.RoleCandidate)
	recent := newActivityStudent(t, users, "recent@example.com", db.RoleCandidate)
	admin := newActivityStudent(t, users, "boss@example.com", db.RoleAdmin)

	require.NoError(t, activity.Record(ctx, older.ID, "/a", 2))
	_, err := store.Conn(ctx).Exec(ctx, `UPDATE users SET last_active_at = now() - interval '2 days' WHERE id = $1`, older.ID)
	require.NoError(t, err)
	_, err = store.Conn(ctx).Exec(ctx, `INSERT INTO user_activity_days (user_id, day, interactions, pages, last_page) VALUES ($1, `+tunisToday+` - 60, 40, 1, '/ancient')`, older.ID)
	require.NoError(t, err)
	require.NoError(t, activity.Record(ctx, recent.ID, "/b", 5))
	require.NoError(t, activity.Record(ctx, recent.ID, "/c", 1))
	_, err = store.Conn(ctx).Exec(ctx, `INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, 'h1', now() + interval '1 day')`, idle.ID)
	require.NoError(t, err)

	items, total, err := activity.Overview(ctx, 30, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, total, "candidates only")
	require.Len(t, items, 3)
	assert.Equal(t, []string{recent.ID, older.ID, idle.ID}, []string{items[0].ID, items[1].ID, items[2].ID}, "latest activity first, never active last")
	assert.NotEqual(t, admin.ID, items[0].ID)

	assert.Equal(t, 1, items[0].ActiveDays)
	assert.Equal(t, 6, items[0].Interactions)
	assert.Equal(t, "/c", items[0].LastPage)
	assert.Equal(t, 1, items[1].ActiveDays, "the day 60 days ago is outside the 30-day window")
	assert.Equal(t, 2, items[1].Interactions)
	assert.Equal(t, "/a", items[1].LastPage, "last page is the latest day, whatever the window")
	assert.Equal(t, 0, items[2].ActiveDays)
	assert.Empty(t, items[2].LastPage)
	assert.Nil(t, items[2].LastActiveAt)
	assert.NotNil(t, items[2].LastLoginAt, "signed in without a single interaction")

	page, total, err := activity.Overview(ctx, 30, 1, 1)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	require.Len(t, page, 1)
	assert.Equal(t, older.ID, page[0].ID)
}
