package services

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
	"9itchi-account-api/repositories"
	"9itchi-account-api/services/mocks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testTrackingKey = []byte("tracking-test-key")

type recordedActivity struct {
	userID, page string
	interactions int
}

// fakeActivity keeps what the service asks of the repository.
type fakeActivity struct {
	recorded []recordedActivity
	days     []db.ActivityDay
	overview []db.ActivityOverview
	total    int
	gotDays  int
	gotLimit int
	gotSkip  int
	err      error
}

func (f *fakeActivity) Record(_ context.Context, userID, page string, n int) error {
	if f.err != nil {
		return f.err
	}
	f.recorded = append(f.recorded, recordedActivity{userID, page, n})
	return nil
}

func (f *fakeActivity) Days(_ context.Context, _ string, days int) ([]db.ActivityDay, error) {
	f.gotDays = days
	return f.days, f.err
}

func (f *fakeActivity) Overview(_ context.Context, days, limit, offset int) ([]db.ActivityOverview, int, error) {
	f.gotDays, f.gotLimit, f.gotSkip = days, limit, offset
	return f.overview, f.total, f.err
}

func newActivityService() (ActivityService, *fakeActivity) {
	users := mocks.NewUserRepo()
	users.Add(&db.User{ID: userID, Name: "Ann", Email: "ann@example.com", Role: db.RoleCandidate, Status: db.StatusActive})
	f := &fakeActivity{}
	return NewActivityService(f, users, testTrackingKey), f
}

func TestRecordActivity(t *testing.T) {
	svc, repo := newActivityService()
	ctx := context.Background()

	require.Nil(t, svc.Record(ctx, userID, db.RoleCandidate, api.RecordActivityRequest{Page: "/dashboard/applications/:id", Interactions: 3}))
	assert.Equal(t, []recordedActivity{{userID, "/dashboard/applications/:id", 3}}, repo.recorded)

	// Admins are accepted and ignored.
	require.Nil(t, svc.Record(ctx, adminID, db.RoleAdmin, api.RecordActivityRequest{Page: "/admin", Interactions: 1}))
	assert.Len(t, repo.recorded, 1)

	bad := []api.RecordActivityRequest{
		{Page: "", Interactions: 1},
		{Page: "/ok", Interactions: 0},
		{Page: "/ok", Interactions: 201},
		{Page: "/ok", Interactions: -1},
		{Page: "/what?q=1", Interactions: 1},
		{Page: "/espace étudiant", Interactions: 1},
		{Page: "/a b", Interactions: 1},
		{Page: "/" + strings.Repeat("a", 120), Interactions: 1},
	}
	for _, req := range bad {
		apiErr := svc.Record(ctx, userID, db.RoleCandidate, req)
		require.NotNil(t, apiErr, req.Page)
		assert.Equal(t, http.StatusBadRequest, apiErr.Code, req.Page)
	}
	// An admin sending garbage is still told so.
	require.NotNil(t, svc.Record(ctx, adminID, db.RoleAdmin, api.RecordActivityRequest{Page: "x y", Interactions: 1}))
	assert.Len(t, repo.recorded, 1)

	// Boundaries are accepted.
	require.Nil(t, svc.Record(ctx, userID, db.RoleCandidate, api.RecordActivityRequest{Page: "/" + strings.Repeat("a", 119), Interactions: 200}))
	require.Nil(t, svc.Record(ctx, userID, db.RoleCandidate, api.RecordActivityRequest{Page: "a.B-c_d:e/f", Interactions: 1}))

	repo.err = repositories.ErrNotFound
	assert.Equal(t, http.StatusNotFound, svc.Record(ctx, userID, db.RoleCandidate, api.RecordActivityRequest{Page: "/x", Interactions: 1}).Code)
	repo.err = errors.New("boom")
	assert.Equal(t, http.StatusInternalServerError, svc.Record(ctx, userID, db.RoleCandidate, api.RecordActivityRequest{Page: "/x", Interactions: 1}).Code)
}

func TestUserActivity(t *testing.T) {
	svc, repo := newActivityService()
	ctx := context.Background()
	at := time.Date(2026, 12, 20, 21, 0, 0, 0, time.UTC)
	repo.days = []db.ActivityDay{{Day: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), Interactions: 7, Pages: 2, LastPage: "/cv", LastAt: at}}

	res, apiErr := svc.UserActivity(ctx, userID, 0)
	require.Nil(t, apiErr)
	assert.Equal(t, 30, res.Days, "30 days by default")
	assert.Equal(t, 30, repo.gotDays)
	assert.Equal(t, []api.ActivityDayResponse{{Day: "2026-12-20", Interactions: 7, Pages: 2, LastPage: "/cv", LastAt: at}}, res.Items)

	repo.days = nil
	res, apiErr = svc.UserActivity(ctx, userID, 365)
	require.Nil(t, apiErr)
	assert.NotNil(t, res.Items, "an empty list is [], not null")

	for _, days := range []int{-1, 366} {
		_, apiErr = svc.UserActivity(ctx, userID, days)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.Code)
	}
	_, apiErr = svc.UserActivity(ctx, "nope", 30)
	assert.Equal(t, http.StatusBadRequest, apiErr.Code)
	_, apiErr = svc.UserActivity(ctx, "33333333-3333-4333-8333-333333333333", 30)
	assert.Equal(t, http.StatusNotFound, apiErr.Code)
}

func TestActivityOverview(t *testing.T) {
	svc, repo := newActivityService()
	ctx := context.Background()
	login := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	repo.total = 1
	repo.overview = []db.ActivityOverview{{ID: userID, Name: "Ann", Email: "ann@example.com", EmailVerified: true, LastLoginAt: &login, ActiveDays: 2, Interactions: 9, LastPage: "/cv"}}

	res, apiErr := svc.Overview(ctx, api.ActivityOverviewRequest{})
	require.Nil(t, apiErr)
	assert.Equal(t, [3]int{30, 50, 0}, [3]int{repo.gotDays, repo.gotLimit, repo.gotSkip}, "defaults: 30 days, 50 per page")
	assert.Equal(t, 1, res.Total)
	require.Len(t, res.Items, 1)
	assert.Equal(t, "fadbbf4ab8476c20", res.Items[0].TrackingID)
	assert.Nil(t, res.Items[0].LastActiveAt)
	assert.Equal(t, 9, res.Items[0].Interactions)

	_, apiErr = svc.Overview(ctx, api.ActivityOverviewRequest{Days: 7, Page: 3, Limit: 1000})
	require.Nil(t, apiErr)
	assert.Equal(t, [3]int{7, 200, 400}, [3]int{repo.gotDays, repo.gotLimit, repo.gotSkip}, "limit is capped at 200")

	_, apiErr = svc.Overview(ctx, api.ActivityOverviewRequest{Days: 400})
	assert.Equal(t, http.StatusBadRequest, apiErr.Code)
	repo.err = errors.New("boom")
	_, apiErr = svc.Overview(ctx, api.ActivityOverviewRequest{})
	assert.Equal(t, http.StatusInternalServerError, apiErr.Code)
}

func TestTrackingID(t *testing.T) {
	assert.Equal(t, "fadbbf4ab8476c20", TrackingID(testTrackingKey, userID))
	assert.NotEqual(t, TrackingID(testTrackingKey, userID), TrackingID(testTrackingKey, adminID))
	assert.NotEqual(t, TrackingID(testTrackingKey, userID), TrackingID([]byte("other"), userID))

	// Without TRACKING_ID_KEY the key comes from the JWT secret, and a configured key wins.
	secret := "0123456789abcdef0123456789abcdef"
	assert.Equal(t, "470d2cd9960e9c12", TrackingID(TrackingKey("", secret), userID))
	assert.Equal(t, "fadbbf4ab8476c20", TrackingID(TrackingKey("tracking-test-key", secret), userID))
}
