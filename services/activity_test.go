package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"9itchi-account-api/models"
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
	events       []db.ActivityEvent
}

// fakeActivity keeps what the service asks of the repository.
type fakeActivity struct {
	recorded []recordedActivity
	days     []db.ActivityDay
	overview []db.ActivityOverview
	events   db.ActivityEvents
	gotDay   string
	gotMax   int
	total    int
	gotDays  int
	gotLimit int
	gotSkip  int
	err      error
}

func (f *fakeActivity) Record(_ context.Context, userID, page string, n int, events []db.ActivityEvent) error {
	if f.err != nil {
		return f.err
	}
	f.recorded = append(f.recorded, recordedActivity{userID, page, n, events})
	return nil
}

func (f *fakeActivity) Events(_ context.Context, _, day string, limit int) (*db.ActivityEvents, error) {
	f.gotDay, f.gotMax = day, limit
	return &f.events, f.err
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
	assert.Equal(t, []recordedActivity{{userID, "/dashboard/applications/:id", 3, []db.ActivityEvent{}}}, repo.recorded, "old clients: no events")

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

func TestRecordActivityEvents(t *testing.T) {
	svc, repo := newActivityService()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	svc.(*activityService).now = func() time.Time { return now }
	ctx := context.Background()
	ms := func(d time.Duration) int64 { return now.Add(d).UnixMilli() }
	ev := func(at int64, page, kind, label string) json.RawMessage {
		b, err := json.Marshal(api.ActivityEventRequest{At: float64(at), Page: page, Kind: kind, Label: label})
		require.NoError(t, err)
		return b
	}
	record := func(role string, events ...json.RawMessage) *models.ApiError {
		return svc.Record(ctx, userID, role, api.RecordActivityRequest{Page: "/cv", Interactions: 2, Events: events})
	}

	valid := []json.RawMessage{
		ev(ms(-time.Minute), "/cv", "page", ""),
		ev(ms(-time.Hour), "/dashboard/jobs", "click", "  Postuler  "),
		ev(ms(-24*time.Hour), "/a", "other", strings.Repeat("é", 40)),
		ev(ms(10*time.Minute), "a.B-c_d:e/f", "link", "Menu العربية"),
	}
	dropped := []json.RawMessage{
		ev(ms(-24*time.Hour-time.Second), "/cv", "click", "too old"),
		ev(ms(10*time.Minute+time.Second), "/cv", "click", "too far ahead"),
		ev(0, "/cv", "click", "epoch"),
		ev(ms(0), "", "click", ""),
		ev(ms(0), "/what?q=1", "click", ""),
		ev(ms(0), "/"+strings.Repeat("a", 120), "click", ""),
		ev(ms(0), "/cv", "", ""),
		ev(ms(0), "/cv", "Click", ""),
		ev(ms(0), "/cv", "hover", ""),
		ev(ms(0), "/cv", "click", strings.Repeat("é", 41)),
		ev(ms(0), "/cv", "click", "two\nlines"),
		ev(ms(0), "/cv", "click", "tab\there"),
		ev(ms(0), "/cv", "click", "nul\x00"),
		ev(ms(0), "/cv", "click", "line\u2028sep"),
		ev(ms(0), "/cv", "click", "para\u2029sep"),
		ev(ms(0), "/cv", "click", "rlo\u202Eevil"),
		ev(ms(0), "/cv", "click", "isolate\u2066x"),
		ev(ms(0), "/cv", "click", "ann@example.com"),
		ev(ms(0), "/cv", "click", "@ann"),
		ev(ms(0), "/cv", "click", "call 20123456"),
		ev(ms(0), "/cv", "click", "٠١٢٣٤٥٦٧"),
		json.RawMessage(`{"at":"` + strconv.FormatInt(ms(0), 10) + `","page":"/cv","kind":"click"}`),
		json.RawMessage(`{"at":` + strconv.FormatInt(ms(0), 10) + `,"page":"/cv","kind":5}`),
		json.RawMessage(`{"at":` + strconv.FormatInt(ms(0), 10) + `,"page":"/cv","kind":"click","label":7}`),
		json.RawMessage(`{"at":null,"page":"/cv","kind":"click"}`),
		json.RawMessage(`{"at":1e400,"page":"/cv","kind":"click"}`),
		json.RawMessage(`null`),
		json.RawMessage(`"event"`),
		json.RawMessage(`[]`),
		json.RawMessage(`{`),
	}
	// Floats are truncated, not rejected; U+200E/U+200F and a short number stay.
	floaty := []json.RawMessage{
		json.RawMessage(`{"at":` + strconv.FormatInt(ms(-time.Minute), 10) + `.75,"page":"/cv","kind":"click"}`),
		json.RawMessage(`{"at":` + strconv.FormatInt(ms(-2*time.Minute), 10) + `e0,"page":"/cv","kind":"click"}`),
		ev(ms(-3*time.Minute), "/cv", "click", "\u200fرقم\u200e 12345"),
	}
	require.Nil(t, record(db.RoleCandidate, append(append([]json.RawMessage{}, dropped[13:]...), floaty...)...))
	require.Len(t, repo.recorded, 1)
	assert.Equal(t, 2, repo.recorded[0].interactions, "counters still updated")
	assert.Equal(t, []db.ActivityEvent{
		{At: now.Add(-time.Minute), Page: "/cv", Kind: "click"},
		{At: now.Add(-2 * time.Minute), Page: "/cv", Kind: "click"},
		{At: now.Add(-3 * time.Minute), Page: "/cv", Kind: "click", Label: "\u200fرقم\u200e 12345"},
	}, repo.recorded[0].events)
	repo.recorded = nil

	mixed := append(append([]json.RawMessage{}, dropped[:7]...), valid...)
	mixed = append(mixed, dropped[7:]...)
	require.Nil(t, record(db.RoleCandidate, mixed...), "invalid events never fail the ping")
	require.Len(t, repo.recorded, 1)
	assert.Equal(t, 2, repo.recorded[0].interactions, "counters are unchanged")
	assert.Equal(t, []db.ActivityEvent{
		{At: now.Add(-time.Minute), Page: "/cv", Kind: "page"},
		{At: now.Add(-time.Hour), Page: "/dashboard/jobs", Kind: "click", Label: "Postuler"},
		{At: now.Add(-24 * time.Hour), Page: "/a", Kind: "other", Label: strings.Repeat("é", 40)},
		{At: now.Add(10 * time.Minute), Page: "a.B-c_d:e/f", Kind: "link", Label: "Menu العربية"},
	}, repo.recorded[0].events)

	for _, kind := range []string{"page", "click", "tab", "menu", "toggle", "summary", "button", "link", "other"} {
		repo.recorded = nil
		require.Nil(t, record(db.RoleCandidate, ev(ms(0), "/cv", kind, "")))
		assert.Len(t, repo.recorded[0].events, 1, kind)
	}

	// 100 events are accepted, 101 are a 400 and store nothing.
	repo.recorded = nil
	batch := make([]json.RawMessage, 101)
	for i := range batch {
		batch[i] = ev(ms(-time.Duration(i)*time.Second), "/cv", "click", "")
	}
	require.Nil(t, record(db.RoleCandidate, batch[:100]...))
	assert.Len(t, repo.recorded[0].events, 100)
	repo.recorded = nil
	apiErr := record(db.RoleCandidate, batch...)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Code)
	assert.Empty(t, repo.recorded)

	// Admins are validated, then ignored; bad counters still fail the ping whatever the events.
	require.Nil(t, record(db.RoleAdmin, valid...))
	assert.Empty(t, repo.recorded)
	assert.NotNil(t, record(db.RoleAdmin, batch...))
	assert.NotNil(t, svc.Record(ctx, userID, db.RoleCandidate, api.RecordActivityRequest{Page: "/cv", Interactions: 0, Events: valid}))
	assert.Empty(t, repo.recorded)
}

func TestUserActivityEvents(t *testing.T) {
	svc, repo := newActivityService()
	svc.(*activityService).now = func() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) }
	ctx := context.Background()
	at := time.Date(2026, 12, 20, 22, 30, 0, 0, time.FixedZone("x", 3600))
	repo.events = db.ActivityEvents{Day: "2026-12-20", Total: 7, Items: []db.ActivityEvent{{At: at, Page: "/cv", Kind: "click", Label: "Save"}}}

	res, apiErr := svc.UserEvents(ctx, userID, api.ActivityEventsRequest{})
	require.Nil(t, apiErr)
	assert.Equal(t, [2]any{"", 500}, [2]any{repo.gotDay, repo.gotMax}, "today in Tunis and 500 by default")
	assert.Equal(t, &api.UserActivityEventsResponse{
		UserID: userID, Day: "2026-12-20", Total: 7,
		Items: []api.ActivityEventResponse{{At: at.UTC(), Page: "/cv", Kind: "click", Label: "Save"}},
	}, res)
	assert.Equal(t, time.UTC, res.Items[0].At.Location())

	_, apiErr = svc.UserEvents(ctx, userID, api.ActivityEventsRequest{Day: "2026-12-19", Limit: 1000})
	require.Nil(t, apiErr)
	assert.Equal(t, [2]any{"2026-12-19", 1000}, [2]any{repo.gotDay, repo.gotMax})

	repo.events = db.ActivityEvents{Day: "2026-12-20"}
	res, apiErr = svc.UserEvents(ctx, userID, api.ActivityEventsRequest{})
	require.Nil(t, apiErr)
	assert.NotNil(t, res.Items, "an empty list is [], not null")

	for _, req := range []api.ActivityEventsRequest{{Limit: -1}, {Limit: 1001}, {Day: "2026-02-30"}, {Day: "20-12-2026"}, {Day: "2026-12-2"}, {Day: "today"},
		{Day: "0000-01-01"}, {Day: "1999-12-31"}, {Day: "2026-12-23"}, {Day: "9999-12-31"}} {
		_, apiErr = svc.UserEvents(ctx, userID, req)
		require.NotNil(t, apiErr, req)
		assert.Equal(t, http.StatusBadRequest, apiErr.Code, req)
	}
	// 12:00Z on the 21st is the 21st in Tunis: tomorrow (the 22nd) and the lower bound are accepted.
	for _, day := range []string{"2000-01-01", "2026-12-22"} {
		_, apiErr = svc.UserEvents(ctx, userID, api.ActivityEventsRequest{Day: day})
		assert.Nil(t, apiErr, day)
	}
	_, apiErr = svc.UserEvents(ctx, "nope", api.ActivityEventsRequest{})
	assert.Equal(t, http.StatusBadRequest, apiErr.Code)
	_, apiErr = svc.UserEvents(ctx, "33333333-3333-4333-8333-333333333333", api.ActivityEventsRequest{})
	assert.Equal(t, http.StatusNotFound, apiErr.Code)
	repo.err = errors.New("boom")
	_, apiErr = svc.UserEvents(ctx, userID, api.ActivityEventsRequest{})
	assert.Equal(t, http.StatusInternalServerError, apiErr.Code)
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
