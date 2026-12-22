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

	require.NoError(t, activity.Record(ctx, u.ID, "/dashboard", 3, nil))
	require.NoError(t, activity.Record(ctx, u.ID, "/dashboard", 2, nil))
	require.NoError(t, activity.Record(ctx, u.ID, "/cv", 1, nil))
	require.NoError(t, activity.Record(ctx, u.ID, "/dashboard", 4, nil))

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

	assert.ErrorIs(t, activity.Record(ctx, "99999999-9999-4999-8999-999999999999", "/x", 1, nil), ErrNotFound)
}

func TestActivityDaysWindowAndErasure(t *testing.T) {
	store := newTestStore(t)
	users, activity := NewUserRepository(store), NewActivityRepository(store)
	ctx := context.Background()
	u := newActivityStudent(t, users, "act2@example.com", db.RoleCandidate)

	require.NoError(t, activity.Record(ctx, u.ID, "/today", 1, nil))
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

func TestActivityDaysStreakHistoryWindow(t *testing.T) {
	store := newTestStore(t)
	users, activity := NewUserRepository(store), NewActivityRepository(store)
	ctx := context.Background()
	u := newActivityStudent(t, users, "act3@example.com", db.RoleCandidate)

	require.NoError(t, activity.Record(ctx, u.ID, "/a", 3, nil))
	require.NoError(t, activity.Record(ctx, u.ID, "/b", 3, nil))
	for _, ago := range []int{1, 2, 799, 800} {
		_, err := store.Conn(ctx).Exec(ctx, `INSERT INTO user_activity_days (user_id, day, interactions, pages, last_page) VALUES ($1, `+tunisToday+` - $2::int, 6, 2, '/old')`, u.ID, ago)
		require.NoError(t, err)
	}
	var today time.Time
	require.NoError(t, store.Conn(ctx).QueryRow(ctx, `SELECT `+tunisToday).Scan(&today))

	days, err := activity.Days(ctx, u.ID, 800)
	require.NoError(t, err)
	require.Len(t, days, 4, "the 800th day back is outside the history read for the streak")
	assert.Equal(t, today.AddDate(0, 0, -799).Format("2006-01-02"), days[0].Day.Format("2006-01-02"), "oldest first")
	last := days[len(days)-1]
	assert.Equal(t, today.Format("2006-01-02"), last.Day.Format("2006-01-02"))
	assert.Equal(t, 6, last.Interactions)
	assert.Equal(t, 2, last.Pages, "today is lit: 6 actions on 2 pages")
}

func TestActivityOverview(t *testing.T) {
	store := newTestStore(t)
	users, activity := NewUserRepository(store), NewActivityRepository(store)
	ctx := context.Background()
	idle := newActivityStudent(t, users, "idle@example.com", db.RoleCandidate)
	older := newActivityStudent(t, users, "older@example.com", db.RoleCandidate)
	recent := newActivityStudent(t, users, "recent@example.com", db.RoleCandidate)
	admin := newActivityStudent(t, users, "boss@example.com", db.RoleAdmin)

	require.NoError(t, activity.Record(ctx, older.ID, "/a", 2, nil))
	_, err := store.Conn(ctx).Exec(ctx, `UPDATE users SET last_active_at = now() - interval '2 days' WHERE id = $1`, older.ID)
	require.NoError(t, err)
	_, err = store.Conn(ctx).Exec(ctx, `INSERT INTO user_activity_days (user_id, day, interactions, pages, last_page) VALUES ($1, `+tunisToday+` - 60, 40, 1, '/ancient')`, older.ID)
	require.NoError(t, err)
	require.NoError(t, activity.Record(ctx, recent.ID, "/b", 5, nil))
	require.NoError(t, activity.Record(ctx, recent.ID, "/c", 1, nil))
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

func utc(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, time.UTC)
}

func countEvents(t *testing.T, store *Store, userID string) int {
	t.Helper()
	ctx := context.Background()
	var n int
	require.NoError(t, store.Conn(ctx).QueryRow(ctx, `SELECT count(*) FROM user_activity_events WHERE user_id = $1`, userID).Scan(&n))
	return n
}

func TestRecordActivityEventsOrderedPerTunisDay(t *testing.T) {
	store := newTestStore(t)
	users, activity := NewUserRepository(store), NewActivityRepository(store)
	ctx := context.Background()
	u := newActivityStudent(t, users, "ev1@example.com", db.RoleCandidate)
	other := newActivityStudent(t, users, "ev2@example.com", db.RoleCandidate)

	// Tunis is UTC+1 in December: 22:30Z is 23:30 on the 20th, 23:30Z is 00:30 on the 21st.
	night, morning := utc(2026, 12, 20, 22, 30), utc(2026, 12, 20, 23, 30)
	require.NoError(t, activity.Record(ctx, u.ID, "/cv", 2, []db.ActivityEvent{
		{At: morning, Page: "/b", Kind: "click", Label: "Save"},
		{At: night, Page: "/a", Kind: "page"},
		{At: morning, Page: "/b", Kind: "tab", Label: "second at the same instant"},
		{At: utc(2026, 12, 20, 22, 59).Add(59 * time.Second), Page: "/a", Kind: "link", Label: "end of the 20th"},
		{At: utc(2026, 12, 19, 22, 59).Add(59 * time.Second), Page: "/z", Kind: "other"},
		{At: utc(2026, 12, 19, 23, 0), Page: "/y", Kind: "other"},
	}))
	require.NoError(t, activity.Record(ctx, other.ID, "/cv", 1, []db.ActivityEvent{{At: night, Page: "/x", Kind: "click"}}))

	got, err := activity.Events(ctx, u.ID, "2026-12-20", 500)
	require.NoError(t, err)
	assert.Equal(t, "2026-12-20", got.Day)
	assert.Equal(t, 3, got.Total, "19th 23:59:59 Tunis (22:59:59Z) is the 19th; 19th 23:00Z is already the 20th; 23:30Z is the 21st")
	require.Len(t, got.Items, 3)
	assert.Equal(t, []string{"/y", "/a", "/a"}, []string{got.Items[0].Page, got.Items[1].Page, got.Items[2].Page})
	assert.True(t, got.Items[0].At.Equal(utc(2026, 12, 19, 23, 0)))
	assert.Equal(t, "end of the 20th", got.Items[2].Label)
	assert.Equal(t, "", got.Items[1].Label)

	next, err := activity.Events(ctx, u.ID, "2026-12-21", 500)
	require.NoError(t, err)
	assert.Equal(t, 2, next.Total)
	require.Len(t, next.Items, 2)
	assert.True(t, next.Items[0].At.Equal(morning))
	assert.Equal(t, "Save", next.Items[0].Label, "same instant: insertion order")
	assert.Equal(t, "second at the same instant", next.Items[1].Label)

	prev, err := activity.Events(ctx, u.ID, "2026-12-19", 500)
	require.NoError(t, err)
	require.Len(t, prev.Items, 1)
	assert.Equal(t, "/z", prev.Items[0].Page)

	limited, err := activity.Events(ctx, u.ID, "2026-12-20", 2)
	require.NoError(t, err)
	assert.Equal(t, 3, limited.Total, "total ignores the limit")
	assert.Len(t, limited.Items, 2)

	empty, err := activity.Events(ctx, u.ID, "2026-01-01", 10)
	require.NoError(t, err)
	assert.Equal(t, 0, empty.Total)
	assert.NotNil(t, empty.Items)

	// Default day is today in Tunis.
	require.NoError(t, activity.Record(ctx, u.ID, "/now", 1, []db.ActivityEvent{{At: time.Now(), Page: "/now", Kind: "click"}}))
	today, err := activity.Events(ctx, u.ID, "", 500)
	require.NoError(t, err)
	var want string
	require.NoError(t, store.Conn(ctx).QueryRow(ctx, `SELECT `+tunisToday+`::text`).Scan(&want))
	assert.Equal(t, want, today.Day)
	assert.Equal(t, "/now", today.Items[len(today.Items)-1].Page)

	// Counters are untouched by events; another student's events stay separate.
	days, err := activity.Days(ctx, u.ID, 30)
	require.NoError(t, err)
	require.Len(t, days, 1)
	assert.Equal(t, 3, days[0].Interactions)
	otherDay, err := activity.Events(ctx, other.ID, "2026-12-20", 500)
	require.NoError(t, err)
	assert.Equal(t, 1, otherDay.Total)

	// A batch without events (old clients) stores none, and an unknown user stores nothing.
	before := countEvents(t, store, u.ID)
	require.NoError(t, activity.Record(ctx, u.ID, "/cv", 1, nil))
	assert.Equal(t, before, countEvents(t, store, u.ID))
	assert.ErrorIs(t, activity.Record(ctx, "99999999-9999-4999-8999-999999999999", "/x", 1, []db.ActivityEvent{{At: night, Page: "/x", Kind: "click"}}), ErrNotFound)
}

func TestRecordActivityEventsDailyCap(t *testing.T) {
	store := newTestStore(t)
	users, activity := NewUserRepository(store), NewActivityRepository(store)
	ctx := context.Background()
	u := newActivityStudent(t, users, "ev3@example.com", db.RoleCandidate)

	// 2998 events on the 20th (Tunis) and 3000 on the 21st are already stored.
	_, err := store.Conn(ctx).Exec(ctx, `
		INSERT INTO user_activity_events (user_id, at, page, kind)
		SELECT $1::uuid, '2026-12-20 12:00:00+00'::timestamptz + n * interval '1 second', '/p', 'click' FROM generate_series(1, 2998) n
		UNION ALL
		SELECT $1::uuid, '2026-12-21 12:00:00+00'::timestamptz + n * interval '1 second', '/p', 'click' FROM generate_series(1, 3000) n`, u.ID)
	require.NoError(t, err)

	require.NoError(t, activity.Record(ctx, u.ID, "/cv", 5, []db.ActivityEvent{
		{At: utc(2026, 12, 20, 13, 0), Page: "/first", Kind: "click"},
		{At: utc(2026, 12, 20, 13, 1), Page: "/second", Kind: "click"},
		{At: utc(2026, 12, 20, 13, 2), Page: "/third", Kind: "click"},
		{At: utc(2026, 12, 21, 13, 0), Page: "/full", Kind: "click"},
		{At: utc(2026, 12, 22, 13, 0), Page: "/free", Kind: "click"},
	}))

	d20, err := activity.Events(ctx, u.ID, "2026-12-20", 1)
	require.NoError(t, err)
	assert.Equal(t, 3000, d20.Total, "the first two of the batch fit, the third is dropped")
	var pages []string
	rows, err := store.Conn(ctx).Query(ctx, `SELECT page FROM user_activity_events WHERE user_id = $1 AND page <> '/p' ORDER BY at`, u.ID)
	require.NoError(t, err)
	for rows.Next() {
		var p string
		require.NoError(t, rows.Scan(&p))
		pages = append(pages, p)
	}
	rows.Close()
	assert.Equal(t, []string{"/first", "/second", "/free"}, pages)
	d21, err := activity.Events(ctx, u.ID, "2026-12-21", 1)
	require.NoError(t, err)
	assert.Equal(t, 3000, d21.Total, "a full day takes nothing more")

	// A batch made only of events of a full day drops them all without error and still counts the click.
	require.NoError(t, activity.Record(ctx, u.ID, "/cv", 1, []db.ActivityEvent{
		{At: utc(2026, 12, 21, 14, 0), Page: "/x", Kind: "click"}, {At: utc(2026, 12, 21, 14, 1), Page: "/y", Kind: "click"},
	}))
	d21, err = activity.Events(ctx, u.ID, "2026-12-21", 1)
	require.NoError(t, err)
	assert.Equal(t, 3000, d21.Total)

	days, err := activity.Days(ctx, u.ID, 30)
	require.NoError(t, err)
	require.Len(t, days, 1)
	assert.Equal(t, 6, days[0].Interactions, "the counters keep counting past the cap")
}

func TestActivityEventsErasure(t *testing.T) {
	store := newTestStore(t)
	users, activity := NewUserRepository(store), NewActivityRepository(store)
	ctx := context.Background()
	gone := newActivityStudent(t, users, "ev4@example.com", db.RoleCandidate)
	kept := newActivityStudent(t, users, "ev5@example.com", db.RoleCandidate)
	for _, u := range []*db.User{gone, kept} {
		require.NoError(t, activity.Record(ctx, u.ID, "/cv", 2, []db.ActivityEvent{
			{At: time.Now(), Page: "/cv", Kind: "click", Label: "Save"}, {At: time.Now(), Page: "/cv", Kind: "page"},
		}))
		assert.Equal(t, 2, countEvents(t, store, u.ID))
	}

	require.NoError(t, users.Delete(ctx, gone.ID))
	assert.Equal(t, 0, countEvents(t, store, gone.ID), "the events leave with the account")
	assert.Equal(t, 2, countEvents(t, store, kept.ID), "other students keep theirs")
}
