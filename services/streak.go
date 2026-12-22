package services

import (
	"context"
	"sort"
	"strings"
	"time"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
)

const (
	// LitMinInteractions and LitMinPages are what a Tunis day needs to be lit: 5 clicks on at least 2 pages.
	LitMinInteractions = 5
	LitMinPages        = 2
	// StreakWeekDays is the window of the week dots, today included; StreakWeekGoal the lit days asked in it.
	StreakWeekDays = 7
	StreakWeekGoal = 4
	// streakFreezeSpacing: a forgiven gap needs no other forgiven gap in the 6 days before it.
	streakFreezeSpacing = 7
	// streakHistoryDays caps how far back the day rows are read.
	streakHistoryDays = 800
)

// StreakResult is the outcome of ComputeStreak.
type StreakResult struct {
	Current int
	Best    int
	// FreezeUsed: a gap was forgiven inside the current streak during the last StreakWeekDays days.
	FreezeUsed bool
}

// IsLitDay reports whether a day with these counters counts for the streak.
func IsLitDay(interactions, pages int) bool {
	return interactions >= LitMinInteractions && pages >= LitMinPages
}

// dayOrdinal numbers a calendar date (its year, month and day only) in days since 1970-01-01, so that day
// arithmetic ignores time zones and month or year boundaries.
func dayOrdinal(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func ordinalDay(n int) string {
	return time.Unix(int64(n)*86400, 0).UTC().Format("2006-01-02")
}

// ComputeStreak applies the flame rule to the lit days (day ordinals, any order, duplicates and days after
// `today` ignored). Consecutive lit days chain. One unlit day between two lit days is forgiven when no other gap
// was forgiven in the 6 days before it (forgiven days never add to the count, and the memory of the last
// forgiven gap survives a broken streak). The current streak is the run ending today, or yesterday while today
// is not lit yet; when yesterday is unlit too it is still alive only if that single day can be forgiven
// (the run ends two days ago), else 0. Best is the longest run ever.
func ComputeStreak(lit []int, today int) StreakResult {
	days := make([]int, 0, len(lit))
	for _, d := range lit {
		if d <= today {
			days = append(days, d)
		}
	}
	sort.Ints(days)

	var res StreakResult
	lastForgiven := -streakFreezeSpacing * 2 // far enough in the past of any real day
	count, end := 0, 0
	var forgiven []int
	for i, d := range days {
		switch gap := d - end - 1; {
		case i > 0 && d == end:
			continue
		case i > 0 && gap == 0:
			count++
		case i > 0 && gap == 1 && d-1-lastForgiven >= streakFreezeSpacing:
			count++
			lastForgiven = d - 1
			forgiven = append(forgiven, d-1)
		default:
			count, forgiven = 1, nil
		}
		end = d
		res.Best = max(res.Best, count)
	}
	if len(days) == 0 {
		return res
	}

	alive := end >= today-1
	if !alive && end == today-2 && today-1-lastForgiven >= streakFreezeSpacing {
		alive = true
		forgiven = append(forgiven, today-1)
	}
	if !alive {
		return res
	}
	res.Current = count
	for _, f := range forgiven {
		if f >= today-(StreakWeekDays-1) {
			res.FreezeUsed = true
		}
	}
	return res
}

// streak builds the response of GET /users/me/streak from the day rows (oldest first) and today's Tunis date.
func streak(rows []db.ActivityDay, today int) *api.StreakResponse {
	lit := make([]int, 0, len(rows))
	litSet := make(map[int]bool, len(rows))
	res := &api.StreakResponse{
		LitMinInteractions: LitMinInteractions, LitMinPages: LitMinPages, WeekGoal: StreakWeekGoal,
		Week: make([]api.StreakDayResponse, 0, StreakWeekDays),
	}
	for _, r := range rows {
		d := dayOrdinal(r.Day)
		if d > today {
			continue
		}
		if IsLitDay(r.Interactions, r.Pages) {
			lit = append(lit, d)
			litSet[d] = true
		}
		if d == today {
			res.TodayInteractions, res.TodayPages = r.Interactions, r.Pages
		}
	}
	s := ComputeStreak(lit, today)
	res.Current, res.Best, res.FreezeUsed = s.Current, s.Best, s.FreezeUsed
	res.TodayLit = litSet[today]
	for d := today - (StreakWeekDays - 1); d <= today; d++ {
		res.Week = append(res.Week, api.StreakDayResponse{Day: ordinalDay(d), Lit: litSet[d]})
		if litSet[d] {
			res.WeekCount++
		}
	}
	return res
}

func (s *activityService) Streak(ctx context.Context, userID, role string) (*api.StreakResponse, *models.ApiError) {
	if !isUUID(userID) {
		return nil, badRequest("invalid user id")
	}
	today := dayOrdinal(s.now().In(tunisZone))
	if role == db.RoleAdmin {
		return streak(nil, today), nil
	}
	rows, err := s.repo.Days(ctx, strings.ToLower(userID), streakHistoryDays)
	if err != nil {
		return nil, internalError("activity streak", err)
	}
	return streak(rows, today), nil
}
