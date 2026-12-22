package services

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"9itchi-account-api/models/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func civil(t *testing.T, s string) int {
	t.Helper()
	d, err := time.Parse("2006-01-02", s)
	require.NoError(t, err)
	return dayOrdinal(d)
}

// ago lists the days `today + offset` (offsets are 0 or negative) as ordinals.
func ago(t *testing.T, today string, offsets ...int) []int {
	t.Helper()
	n := civil(t, today)
	out := make([]int, 0, len(offsets))
	for _, o := range offsets {
		out = append(out, n+o)
	}
	return out
}

func run(from, to int) []int {
	var out []int
	for o := from; o >= to; o-- {
		out = append(out, o)
	}
	return out
}

func TestComputeStreak(t *testing.T) {
	const today = "2026-12-22"
	cases := []struct {
		name    string
		lit     []int
		current int
		best    int
		freeze  bool
	}{
		{"no days", nil, 0, 0, false},
		{"only today", []int{0}, 1, 1, false},
		{"yesterday only (today not lit yet)", []int{-1}, 1, 1, false},
		{"today unlit, three days before", []int{-1, -2, -3}, 3, 3, false},
		{"today lit extends it", []int{0, -1, -2, -3}, 4, 4, false},
		{"two unlit days in a row: gone", []int{-3, -4}, 0, 2, false},
		{"long ago only", []int{-40, -41, -42}, 0, 3, false},
		{"forgiven gap does not add", []int{0, -2, -3}, 3, 3, true},
		{"forgiven gap yesterday while today is not lit", []int{-2, -3, -4}, 3, 3, true},
		{"forgiven gap older than a week is not reported", []int{0, -1, -2, -3, -4, -5, -6, -7, -9, -10}, 10, 10, false},
		{"two gaps within 7 days break", []int{0, -2, -4, -5}, 1, 3, false},
		{"second gap 6 days after the first breaks", []int{0, -2, -3, -4, -5, -6, -8}, 1, 6, false},
		{"second gap 7 days after the first is forgiven again", []int{0, -2, -3, -4, -5, -6, -7, -9}, 8, 8, true},
		{"pending forgiveness blocked by a recent one", []int{-2, -4, -5}, 0, 3, false},
		{"duplicates and future days are ignored", []int{0, 0, -1, 3}, 2, 2, false},
		{"unordered input", []int{-2, 0, -1}, 3, 3, false},
		{"best is an older longer streak", append(run(-10, -19), 0, -1), 2, 10, false},
		{"long streak", run(0, -399), 400, 400, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ComputeStreak(ago(t, today, c.lit...), civil(t, today))
			assert.Equal(t, StreakResult{Current: c.current, Best: c.best, FreezeUsed: c.freeze}, got)
		})
	}
}

func TestComputeStreakCalendarBoundaries(t *testing.T) {
	d := func(days ...string) []int {
		out := make([]int, 0, len(days))
		for _, s := range days {
			out = append(out, civil(t, s))
		}
		return out
	}
	cases := []struct {
		name    string
		today   string
		lit     []int
		current int
		freeze  bool
	}{
		{"year boundary", "2027-01-02", d("2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02"), 4, false},
		{"leap day", "2028-03-01", d("2028-02-28", "2028-02-29", "2028-03-01"), 3, false},
		{"no leap day", "2027-03-01", d("2027-02-27", "2027-02-28", "2027-03-01"), 3, false},
		{"gap forgiven across a month end", "2026-03-01", d("2026-02-27", "2026-03-01"), 2, true},
		{"two days gap across a month end breaks", "2026-03-01", d("2026-02-26", "2026-03-01"), 1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ComputeStreak(c.lit, civil(t, c.today))
			assert.Equal(t, c.current, got.Current)
			assert.Equal(t, c.freeze, got.FreezeUsed)
		})
	}
}

func TestIsLitDay(t *testing.T) {
	assert.True(t, IsLitDay(5, 2))
	assert.True(t, IsLitDay(200, 9))
	assert.False(t, IsLitDay(4, 2), "not enough actions")
	assert.False(t, IsLitDay(50, 1), "one page only")
	assert.False(t, IsLitDay(0, 0))
}

func activityDay(day string, interactions, pages int) db.ActivityDay {
	d, _ := time.Parse("2006-01-02", day)
	return db.ActivityDay{Day: d, Interactions: interactions, Pages: pages}
}

func TestStreakService(t *testing.T) {
	svc, repo := newActivityService()
	svc.(*activityService).now = func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }
	ctx := context.Background()

	got, apiErr := svc.Streak(ctx, userID, db.RoleCandidate)
	require.Nil(t, apiErr)
	assert.Equal(t, 800, repo.gotDays, "reads at most the last 800 days")
	assert.Equal(t, 0, got.Current)
	assert.False(t, got.TodayLit)
	require.Len(t, got.Week, 7)
	assert.Equal(t, "2026-12-16", got.Week[0].Day, "oldest first")
	assert.Equal(t, "2026-12-22", got.Week[6].Day, "today last")
	assert.Equal(t, 4, got.WeekGoal)
	assert.Equal(t, 5, got.LitMinInteractions)
	assert.Equal(t, 2, got.LitMinPages)

	repo.days = []db.ActivityDay{
		activityDay("2026-12-15", 30, 5), // outside the week
		activityDay("2026-12-18", 12, 3),
		activityDay("2026-12-19", 40, 1), // one page: not lit
		activityDay("2026-12-20", 5, 2),
		activityDay("2026-12-21", 4, 2), // 4 actions: not lit
		activityDay("2026-12-22", 3, 1), // today, not lit yet
	}
	got, apiErr = svc.Streak(ctx, userID, db.RoleCandidate)
	require.Nil(t, apiErr)
	assert.False(t, got.TodayLit)
	assert.Equal(t, 3, got.TodayInteractions)
	assert.Equal(t, 1, got.TodayPages)
	assert.Equal(t, 2, got.WeekCount, "18th and 20th")
	assert.Equal(t, 0, got.Current, "18th and 20th chain through a forgiven 19th, but 21st and today are unlit and the freeze is taken")
	assert.Equal(t, 2, got.Best)
	assert.False(t, got.FreezeUsed)
	lit := make([]bool, 0, 7)
	for _, d := range got.Week {
		lit = append(lit, d.Lit)
	}
	assert.Equal(t, []bool{false, false, true, false, true, false, false}, lit)

	repo.days = append(repo.days[:5], activityDay("2026-12-22", 9, 2))
	got, _ = svc.Streak(ctx, userID, db.RoleCandidate)
	assert.True(t, got.TodayLit)
	assert.Equal(t, 3, got.WeekCount)
	assert.Equal(t, 1, got.Current, "the 21st cannot be forgiven too: the 19th was, two days before")
	assert.Equal(t, 2, got.Best)
	assert.False(t, got.FreezeUsed)

	// Tunis is UTC+1: 23:30 UTC on the 22nd is already the 23rd there.
	svc.(*activityService).now = func() time.Time { return time.Date(2026, 12, 22, 23, 30, 0, 0, time.UTC) }
	got, _ = svc.Streak(ctx, userID, db.RoleCandidate)
	assert.Equal(t, "2026-12-23", got.Week[6].Day)
	assert.False(t, got.TodayLit)
}

func TestStreakServiceAdminAndErrors(t *testing.T) {
	svc, repo := newActivityService()
	svc.(*activityService).now = func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }
	ctx := context.Background()
	repo.days = []db.ActivityDay{activityDay("2026-12-22", 50, 5)}

	got, apiErr := svc.Streak(ctx, adminID, db.RoleAdmin)
	require.Nil(t, apiErr)
	assert.Equal(t, 0, got.Current)
	assert.Equal(t, 0, got.WeekCount)
	assert.False(t, got.TodayLit)
	assert.Len(t, got.Week, 7, "same shape as a student's")
	assert.Equal(t, 0, repo.gotDays, "the admin's rows are never read")

	_, apiErr = svc.Streak(ctx, "not-a-uuid", db.RoleCandidate)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Code)

	repo.err = errors.New("db down")
	_, apiErr = svc.Streak(ctx, userID, db.RoleCandidate)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusInternalServerError, apiErr.Code)
}
