package api

import "time"

// RecordActivityRequest is the body of POST /users/me/activity: one batch of clicks on one page.
type RecordActivityRequest struct {
	// Page is the folded path (ids replaced), at most 120 characters of [A-Za-z0-9/_:.-].
	Page string `json:"page"`
	// Interactions is how many clicks the batch holds, 1 to 200.
	Interactions int `json:"interactions"`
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
