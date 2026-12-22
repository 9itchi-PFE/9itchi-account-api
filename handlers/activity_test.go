package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

type fakeActivity struct {
	userID, role, id string
	days             int
	req              api.RecordActivityRequest
	overview         api.ActivityOverviewRequest
	events           api.ActivityEventsRequest
	err              *models.ApiError
}

func (f *fakeActivity) Record(_ context.Context, userID, role string, req api.RecordActivityRequest) *models.ApiError {
	f.userID, f.role, f.req = userID, role, req
	return f.err
}

func (f *fakeActivity) Streak(_ context.Context, userID, role string) (*api.StreakResponse, *models.ApiError) {
	f.userID, f.role = userID, role
	if f.err != nil {
		return nil, f.err
	}
	return &api.StreakResponse{Current: 3, Week: []api.StreakDayResponse{}}, nil
}

func (f *fakeActivity) UserActivity(_ context.Context, id string, days int) (*api.UserActivityResponse, *models.ApiError) {
	f.id, f.days = id, days
	if f.err != nil {
		return nil, f.err
	}
	return &api.UserActivityResponse{UserID: id, Days: 30, Items: []api.ActivityDayResponse{}}, nil
}

func (f *fakeActivity) UserEvents(_ context.Context, id string, req api.ActivityEventsRequest) (*api.UserActivityEventsResponse, *models.ApiError) {
	f.id, f.events = id, req
	if f.err != nil {
		return nil, f.err
	}
	return &api.UserActivityEventsResponse{UserID: id, Day: "2026-12-20", Items: []api.ActivityEventResponse{}, Total: 0}, nil
}

func (f *fakeActivity) Overview(_ context.Context, req api.ActivityOverviewRequest) (*api.ActivityOverviewResponse, *models.ApiError) {
	f.overview = req
	if f.err != nil {
		return nil, f.err
	}
	return &api.ActivityOverviewResponse{Items: []api.ActivityOverviewItem{}, Total: 0, Page: 1, Limit: 50, Days: 30}, nil
}

func activityCall(h gin.HandlerFunc, method, path, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Handle(method, "/users/me/activity", func(c *gin.Context) { c.Set("user_id", "u-1"); c.Set("role", "candidate") }, h)
	r.Handle(method, "/users/me/streak", func(c *gin.Context) { c.Set("user_id", "u-1"); c.Set("role", "candidate") }, h)
	r.Handle(method, "/admin/users/:id/activity", h)
	r.Handle(method, "/admin/users/:id/activity/events", h)
	r.Handle(method, "/admin/activity/overview", h)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestRecordActivityHandler(t *testing.T) {
	svc := &fakeActivity{}
	w := activityCall(RecordActivity(svc), http.MethodPost, "/users/me/activity", `{"page":"/cv","interactions":4}`)
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Empty(t, w.Body.String())
	assert.Equal(t, "u-1", svc.userID, "the student comes from the token")
	assert.Equal(t, "candidate", svc.role)
	assert.Equal(t, api.RecordActivityRequest{Page: "/cv", Interactions: 4}, svc.req)

	body := `{"page":"/cv","interactions":2,"events":[{"at":1766300000000,"page":"/cv","kind":"click","label":"Save"},{"at":1766300001000,"page":"/cv","kind":"page"}]}`
	assert.Equal(t, http.StatusNoContent, activityCall(RecordActivity(svc), http.MethodPost, "/users/me/activity", body).Code)
	assert.Len(t, svc.req.Events, 2)
	assert.JSONEq(t, `{"at":1766300000000,"page":"/cv","kind":"click","label":"Save"}`, string(svc.req.Events[0]))

	odd := `{"page":"/cv","interactions":2,"events":[null,{"at":1766300000000.5,"page":"/cv","kind":7},"x"]}`
	assert.Equal(t, http.StatusNoContent, activityCall(RecordActivity(svc), http.MethodPost, "/users/me/activity", odd).Code, "malformed events never fail the ping")

	big := `{"page":"/cv","interactions":1,"events":[{"at":1,"page":"/cv","kind":"click","label":"` + strings.Repeat("a", 70<<10) + `"}]}`
	assert.Equal(t, http.StatusRequestEntityTooLarge, activityCall(RecordActivity(svc), http.MethodPost, "/users/me/activity", big).Code)

	assert.Equal(t, http.StatusBadRequest, activityCall(RecordActivity(svc), http.MethodPost, "/users/me/activity", `not json`).Code)

	svc.err = &models.ApiError{Code: http.StatusBadRequest, Error: errors.New("interactions must be between 1 and 200")}
	assert.Equal(t, http.StatusBadRequest, activityCall(RecordActivity(svc), http.MethodPost, "/users/me/activity", `{"page":"/cv","interactions":0}`).Code)
}

func TestStreakHandler(t *testing.T) {
	svc := &fakeActivity{}
	w := activityCall(GetStreak(svc), http.MethodGet, "/users/me/streak", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"current":3`)
	assert.Contains(t, w.Body.String(), `"week":[]`)
	assert.Equal(t, "u-1", svc.userID, "the student comes from the token")
	assert.Equal(t, "candidate", svc.role)

	svc.err = &models.ApiError{Code: http.StatusInternalServerError, Error: errors.New("boom")}
	assert.Equal(t, http.StatusInternalServerError, activityCall(GetStreak(svc), http.MethodGet, "/users/me/streak", "").Code)
}

func TestAdminActivityHandlers(t *testing.T) {
	svc := &fakeActivity{}
	w := activityCall(GetUserActivity(svc), http.MethodGet, "/admin/users/abc/activity?days=14", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"items":[]`)
	assert.Equal(t, "abc", svc.id)
	assert.Equal(t, 14, svc.days)
	assert.Equal(t, http.StatusBadRequest, activityCall(GetUserActivity(svc), http.MethodGet, "/admin/users/abc/activity?days=x", "").Code)

	w = activityCall(GetUserActivityEvents(svc), http.MethodGet, "/admin/users/abc/activity/events?day=2026-12-20&limit=10", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"items":[]`)
	assert.Equal(t, "abc", svc.id)
	assert.Equal(t, api.ActivityEventsRequest{Day: "2026-12-20", Limit: 10}, svc.events)
	assert.Equal(t, http.StatusBadRequest, activityCall(GetUserActivityEvents(svc), http.MethodGet, "/admin/users/abc/activity/events?limit=x", "").Code)

	w = activityCall(GetActivityOverview(svc), http.MethodGet, "/admin/activity/overview?days=7&page=2&limit=25", "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, api.ActivityOverviewRequest{Days: 7, Page: 2, Limit: 25}, svc.overview)

	svc.err = &models.ApiError{Code: http.StatusNotFound, Error: errors.New("user not found")}
	assert.Equal(t, http.StatusNotFound, activityCall(GetUserActivity(svc), http.MethodGet, "/admin/users/abc/activity", "").Code)
}
