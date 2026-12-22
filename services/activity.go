package services

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
	"9itchi-account-api/repositories"
)

const (
	maxActivityPage         = 120
	maxActivityInteractions = 200
	maxActivityEvents       = 100
	maxActivityLabel        = 40
	activityEventMaxAge     = 24 * time.Hour
	activityEventMaxAhead   = 10 * time.Minute
	defaultActivityDays     = 30
	maxActivityDays         = 365
	defaultEventsLimit      = 500
	maxEventsLimit          = 1000
	defaultOverviewLimit    = 50
	maxOverviewLimit        = 200
	minEventsDay            = "2000-01-01"
)

// tunisZone is Tunis local time (UTC+1, no daylight saving since 2009), the day events are read on.
var tunisZone = time.FixedZone("Africa/Tunis", 3600)

// activityPageRe is what a folded path looks like: letters, digits and / _ : . - only.
var activityPageRe = regexp.MustCompile(`^[A-Za-z0-9/_:.-]+$`)

// activityKinds are the accepted kinds of an event.
var activityKinds = map[string]bool{
	"page": true, "click": true, "tab": true, "menu": true, "toggle": true, "summary": true, "button": true, "link": true, "other": true,
}

// ActivityService records what students do and lets admins read it. last_active_at is a real interaction; the
// sign-in date (users.last_login_at) also moves at a silent token renewal.
type ActivityService interface {
	// POST /users/me/activity: one batch of clicks on a page, with the optional events behind it (at most 100;
	// invalid events are dropped, never fail the batch). Admins are validated, then ignored.
	Record(ctx context.Context, userID, role string, req api.RecordActivityRequest) *models.ApiError
	// GET /admin/users/:id/activity?days=30: the active days of a student, oldest first
	UserActivity(ctx context.Context, id string, days int) (*api.UserActivityResponse, *models.ApiError)
	// GET /admin/users/:id/activity/events?day=YYYY-MM-DD&limit=500: the events of a student on a Tunis day, oldest first
	UserEvents(ctx context.Context, id string, req api.ActivityEventsRequest) (*api.UserActivityEventsResponse, *models.ApiError)
	// GET /users/me/streak: the flame of the caller, counted on lit Tunis days only (admins: zeros)
	Streak(ctx context.Context, userID, role string) (*api.StreakResponse, *models.ApiError)
	// GET /admin/activity/overview?days=30&page=&limit=: every student, the most recently active first
	Overview(ctx context.Context, req api.ActivityOverviewRequest) (*api.ActivityOverviewResponse, *models.ApiError)
}

type activityService struct {
	repo  repositories.ActivityRepository
	users repositories.UserRepository
	// trackingKey keys the pseudonymous tracking id of each student.
	trackingKey []byte
	now         func() time.Time
}

func NewActivityService(repo repositories.ActivityRepository, users repositories.UserRepository, trackingKey []byte) ActivityService {
	return &activityService{repo: repo, users: users, trackingKey: trackingKey, now: time.Now}
}

func validActivityPage(page string) bool {
	return page != "" && len(page) <= maxActivityPage && activityPageRe.MatchString(page)
}

// unsafeLabelRune reports characters a label must not hold: controls, line/paragraph separators and the bidi
// overrides and isolates (U+200E/U+200F stay, Arabic needs them).
func unsafeLabelRune(r rune) bool {
	return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' ||
		(r >= '\u202A' && r <= '\u202E') || (r >= '\u2066' && r <= '\u2069')
}

// personalLabel reports a label that looks like an email or a phone number: an '@' or a run of 6+ digits.
func personalLabel(label string) bool {
	if strings.Contains(label, "@") {
		return true
	}
	run := 0
	for _, r := range label {
		if unicode.IsDigit(r) {
			if run++; run >= 6 {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}

// activityEvent decodes and validates one raw event; ok is false when it must be dropped (malformed JSON, wrong
// types, out of the time window, bad page, kind or label). The label comes from the client, which only sends fixed
// or UI strings; it is trimmed and re-checked here so that no email, phone or hidden text is ever stored.
func (s *activityService) activityEvent(raw json.RawMessage) (db.ActivityEvent, bool) {
	var e api.ActivityEventRequest
	if json.Unmarshal(raw, &e) != nil || !(e.At > 0 && e.At < 1e15) {
		return db.ActivityEvent{}, false
	}
	at := time.UnixMilli(int64(e.At)).UTC()
	now := s.now()
	label := strings.TrimSpace(e.Label)
	if at.Before(now.Add(-activityEventMaxAge)) || at.After(now.Add(activityEventMaxAhead)) ||
		!validActivityPage(e.Page) || !activityKinds[e.Kind] ||
		!utf8.ValidString(label) || utf8.RuneCountInString(label) > maxActivityLabel ||
		strings.ContainsFunc(label, unsafeLabelRune) || personalLabel(label) {
		return db.ActivityEvent{}, false
	}
	return db.ActivityEvent{At: at, Page: e.Page, Kind: e.Kind, Label: label}, true
}

func (s *activityService) Record(ctx context.Context, userID, role string, req api.RecordActivityRequest) *models.ApiError {
	if !isUUID(userID) {
		return badRequest("invalid user id")
	}
	if !validActivityPage(req.Page) {
		return badRequest("page must be 1 to 120 characters of letters, digits and / _ : . -")
	}
	if req.Interactions < 1 || req.Interactions > maxActivityInteractions {
		return badRequest("interactions must be between 1 and 200")
	}
	if len(req.Events) > maxActivityEvents {
		return badRequest("events must hold at most 100 items")
	}
	if role == db.RoleAdmin {
		return nil
	}
	events := make([]db.ActivityEvent, 0, len(req.Events))
	for _, raw := range req.Events {
		if ev, ok := s.activityEvent(raw); ok {
			events = append(events, ev)
		}
	}
	err := s.repo.Record(ctx, strings.ToLower(userID), req.Page, req.Interactions, events)
	if errors.Is(err, repositories.ErrNotFound) {
		return notFound()
	}
	if err != nil {
		return internalError("activity record", err)
	}
	return nil
}

// activityDays reads the `days` query parameter: 0 (absent) means 30, else 1 to 365.
func activityDays(days int) (int, *models.ApiError) {
	switch {
	case days == 0:
		return defaultActivityDays, nil
	case days < 0 || days > maxActivityDays:
		return 0, badRequest("days must be between 1 and 365")
	}
	return days, nil
}

func (s *activityService) UserActivity(ctx context.Context, id string, days int) (*api.UserActivityResponse, *models.ApiError) {
	if !isUUID(id) {
		return nil, badRequest("invalid user id")
	}
	days, apiErr := activityDays(days)
	if apiErr != nil {
		return nil, apiErr
	}
	id = strings.ToLower(id)
	if _, err := s.users.GetByID(ctx, id); errors.Is(err, repositories.ErrNotFound) {
		return nil, notFound()
	} else if err != nil {
		return nil, internalError("activity user", err)
	}
	rows, err := s.repo.Days(ctx, id, days)
	if err != nil {
		return nil, internalError("activity days", err)
	}
	items := make([]api.ActivityDayResponse, 0, len(rows))
	for _, d := range rows {
		items = append(items, api.ActivityDayResponse{
			Day: d.Day.Format("2006-01-02"), Interactions: d.Interactions, Pages: d.Pages, LastPage: d.LastPage, LastAt: d.LastAt,
		})
	}
	return &api.UserActivityResponse{UserID: id, Days: days, Items: items}, nil
}

func (s *activityService) UserEvents(ctx context.Context, id string, req api.ActivityEventsRequest) (*api.UserActivityEventsResponse, *models.ApiError) {
	if !isUUID(id) {
		return nil, badRequest("invalid user id")
	}
	if req.Day != "" {
		d, err := time.Parse("2006-01-02", req.Day)
		tomorrow := s.now().In(tunisZone).AddDate(0, 0, 1).Format("2006-01-02")
		if err != nil || d.Format("2006-01-02") != req.Day || req.Day < minEventsDay || req.Day > tomorrow {
			return nil, badRequest("day must be YYYY-MM-DD, from 2000-01-01 to tomorrow")
		}
	}
	limit := req.Limit
	switch {
	case limit == 0:
		limit = defaultEventsLimit
	case limit < 0 || limit > maxEventsLimit:
		return nil, badRequest("limit must be between 1 and 1000")
	}
	id = strings.ToLower(id)
	if _, err := s.users.GetByID(ctx, id); errors.Is(err, repositories.ErrNotFound) {
		return nil, notFound()
	} else if err != nil {
		return nil, internalError("activity user", err)
	}
	res, err := s.repo.Events(ctx, id, req.Day, limit)
	if err != nil {
		return nil, internalError("activity events", err)
	}
	items := make([]api.ActivityEventResponse, 0, len(res.Items))
	for _, e := range res.Items {
		items = append(items, api.ActivityEventResponse{At: e.At.UTC(), Page: e.Page, Kind: e.Kind, Label: e.Label})
	}
	return &api.UserActivityEventsResponse{UserID: id, Day: res.Day, Items: items, Total: res.Total}, nil
}

func (s *activityService) Overview(ctx context.Context, req api.ActivityOverviewRequest) (*api.ActivityOverviewResponse, *models.ApiError) {
	days, apiErr := activityDays(req.Days)
	if apiErr != nil {
		return nil, apiErr
	}
	page, limit := req.Page, req.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = defaultOverviewLimit
	}
	if limit > maxOverviewLimit {
		limit = maxOverviewLimit
	}
	rows, total, err := s.repo.Overview(ctx, days, limit, (page-1)*limit)
	if err != nil {
		return nil, internalError("activity overview", err)
	}
	items := make([]api.ActivityOverviewItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, api.ActivityOverviewItem{
			ID: r.ID, Name: r.Name, Email: r.Email, EmailVerified: r.EmailVerified, TrackingID: TrackingID(s.trackingKey, r.ID),
			CreatedAt: r.CreatedAt, LastLoginAt: r.LastLoginAt, LastActiveAt: r.LastActiveAt,
			ActiveDays: r.ActiveDays, Interactions: r.Interactions, LastPage: r.LastPage,
		})
	}
	return &api.ActivityOverviewResponse{Items: items, Total: total, Page: page, Limit: limit, Days: days}, nil
}
