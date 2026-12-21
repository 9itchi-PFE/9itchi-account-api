package db

import "time"

// ActivityDay is what a student did on one Tunis day (table user_activity_days).
type ActivityDay struct {
	Day          time.Time `db:"day"`
	Interactions int       `db:"interactions"`
	Pages        int       `db:"pages"`
	LastPage     string    `db:"last_page"`
	LastAt       time.Time `db:"last_at"`
}

// ActivityOverview is one student of the admin activity overview.
type ActivityOverview struct {
	ID            string     `db:"id"`
	Name          string     `db:"name"`
	Email         string     `db:"email"`
	EmailVerified bool       `db:"email_verified"`
	CreatedAt     time.Time  `db:"created_at"`
	LastLoginAt   *time.Time `db:"last_login_at"`
	LastActiveAt  *time.Time `db:"last_active_at"`
	// ActiveDays and Interactions cover the requested window only.
	ActiveDays   int `db:"active_days"`
	Interactions int `db:"interactions"`
	// LastPage is where the student was on their latest active day (empty: never active).
	LastPage string `db:"last_page"`
}
