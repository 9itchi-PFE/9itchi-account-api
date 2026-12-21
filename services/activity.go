package services

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
	"9itchi-account-api/repositories"
)

const (
	maxActivityPage         = 120
	maxActivityInteractions = 200
	defaultActivityDays     = 30
	maxActivityDays         = 365
	defaultOverviewLimit    = 50
	maxOverviewLimit        = 200
)

// activityPageRe is what a folded path looks like: letters, digits and / _ : . - only.
var activityPageRe = regexp.MustCompile(`^[A-Za-z0-9/_:.-]+$`)

// ActivityService records what students do and lets admins read it. last_active_at is a real interaction; the
// sign-in date (users.last_login_at) also moves at a silent token renewal.
type ActivityService interface {
	// POST /users/me/activity: one batch of clicks on a page. Admins are validated, then ignored.
	Record(ctx context.Context, userID, role string, req api.RecordActivityRequest) *models.ApiError
	// GET /admin/users/:id/activity?days=30: the active days of a student, oldest first
	UserActivity(ctx context.Context, id string, days int) (*api.UserActivityResponse, *models.ApiError)
	// GET /admin/activity/overview?days=30&page=&limit=: every student, the most recently active first
	Overview(ctx context.Context, req api.ActivityOverviewRequest) (*api.ActivityOverviewResponse, *models.ApiError)
}

type activityService struct {
	repo  repositories.ActivityRepository
	users repositories.UserRepository
	// trackingKey keys the pseudonymous tracking id of each student.
	trackingKey []byte
}

func NewActivityService(repo repositories.ActivityRepository, users repositories.UserRepository, trackingKey []byte) ActivityService {
	return &activityService{repo: repo, users: users, trackingKey: trackingKey}
}

func (s *activityService) Record(ctx context.Context, userID, role string, req api.RecordActivityRequest) *models.ApiError {
	if !isUUID(userID) {
		return badRequest("invalid user id")
	}
	if req.Page == "" || len(req.Page) > maxActivityPage || !activityPageRe.MatchString(req.Page) {
		return badRequest("page must be 1 to 120 characters of letters, digits and / _ : . -")
	}
	if req.Interactions < 1 || req.Interactions > maxActivityInteractions {
		return badRequest("interactions must be between 1 and 200")
	}
	if role == db.RoleAdmin {
		return nil
	}
	err := s.repo.Record(ctx, strings.ToLower(userID), req.Page, req.Interactions)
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
