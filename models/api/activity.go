package api

import (
	"encoding/json"
	"time"
)

// RecordActivityRequest is the body of POST /users/me/activity: one batch of clicks on one page.
type RecordActivityRequest struct {
	// Page is the folded path (ids replaced), at most 120 characters of [A-Za-z0-9/_:.-].
	Page string `json:"page"`
	// Interactions is how many clicks the batch holds, 1 to 200.
	Interactions int `json:"interactions"`
	// Events is the optional exact sequence behind the batch, at most 100. Each item is decoded and validated by the
	// service (an ActivityEventRequest), so a malformed one is dropped instead of failing the whole batch.
	Events []json.RawMessage `json:"events,omitempty"`
}

// ActivityEventRequest is one page view or click of a batch.
type ActivityEventRequest struct {
	// At is when it happened, unix milliseconds; a fractional value is truncated.
	At float64 `json:"at"`
	// Page follows the same rule as RecordActivityRequest.Page.
	Page string `json:"page"`
	// Kind is one of page, click, tab, menu, toggle, summary, button, link, other.
	Kind string `json:"kind"`
	// Label is privacy-filtered by the client: at most 40 characters, no control characters.
	Label string `json:"label,omitempty"`
}

// ActivityEventsRequest holds the query parameters of GET /admin/users/:id/activity/events.
type ActivityEventsRequest struct {
	Day   string `form:"day"`
	Limit int    `form:"limit"`
}

// ActivityEventResponse is one event of a student.
type ActivityEventResponse struct {
	At    time.Time `json:"at"`
	Page  string    `json:"page"`
	Kind  string    `json:"kind"`
	Label string    `json:"label"`
}

// UserActivityEventsResponse is GET /admin/users/:id/activity/events, oldest event first.
type UserActivityEventsResponse struct {
	UserID string `json:"user_id"`
	// Day is the Tunis calendar day, YYYY-MM-DD.
	Day   string                  `json:"day"`
	Items []ActivityEventResponse `json:"items"`
	// Total counts every event of the day, not only the returned ones.
	Total int `json:"total"`
}

// ActivityDayResponse is one active day of a student; days without activity are not listed.
type ActivityDayResponse struct {
	// Day is the Tunis calendar day, YYYY-MM-DD.
	Day          string    `json:"day"`
	Interactions int       `json:"interactions"`
	Pages        int       `json:"pages"`
	LastPage     string    `json:"last_page"`
	LastAt       time.Time `json:"last_at"`
}

// UserActivityResponse is GET /admin/users/:id/activity, oldest day first.
type UserActivityResponse struct {
	UserID string                `json:"user_id"`
	Days   int                   `json:"days"`
	Items  []ActivityDayResponse `json:"items"`
}

// ActivityOverviewRequest holds the query parameters of GET /admin/activity/overview.
type ActivityOverviewRequest struct {
	Days  int `form:"days"`
	Page  int `form:"page"`
	Limit int `form:"limit"`
}

// ActivityOverviewItem is one student of the overview.
type ActivityOverviewItem struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	EmailVerified bool       `json:"email_verified"`
	TrackingID    string     `json:"tracking_id"`
	CreatedAt     time.Time  `json:"created_at"`
	LastLoginAt   *time.Time `json:"last_login_at"`
	LastActiveAt  *time.Time `json:"last_active_at"`
	// ActiveDays and Interactions count the last `days` days.
	ActiveDays   int `json:"active_days"`
	Interactions int `json:"interactions"`
	// LastPage is where the student was on their latest active day ("" when never active).
	LastPage string `json:"last_page"`
}

// ActivityOverviewResponse is a page of students, the most recently active first.
type ActivityOverviewResponse struct {
	Items []ActivityOverviewItem `json:"items"`
	Total int                    `json:"total"`
	Page  int                    `json:"page"`
	Limit int                    `json:"limit"`
	Days  int                    `json:"days"`
}

// StreakDayResponse is one dot of the week of GET /users/me/streak.
type StreakDayResponse struct {
	// Day is the Tunis calendar day, YYYY-MM-DD.
	Day string `json:"day"`
	Lit bool   `json:"lit"`
}

// StreakResponse is GET /users/me/streak: the student's flame, counted on lit Tunis days only (never on sign-ins).
type StreakResponse struct {
	Current            int  `json:"current"`
	Best               int  `json:"best"`
	TodayLit           bool `json:"today_lit"`
	TodayInteractions  int  `json:"today_interactions"`
	TodayPages         int  `json:"today_pages"`
	LitMinInteractions int  `json:"lit_min_interactions"`
	LitMinPages        int  `json:"lit_min_pages"`
	// Week is the last 7 Tunis days, oldest first, today last.
	Week      []StreakDayResponse `json:"week"`
	WeekCount int                 `json:"week_count"`
	WeekGoal  int                 `json:"week_goal"`
	// FreezeUsed: a gap was forgiven inside the current streak during the last 7 days.
	FreezeUsed bool `json:"freeze_used"`
}
