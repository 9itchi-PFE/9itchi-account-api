package handlers

import (
	"errors"
	"net/http"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/services"

	"github.com/gin-gonic/gin"
)

// maxActivityBody caps a ping: 100 events of a few hundred bytes each fit well inside.
const maxActivityBody = 64 << 10

// RecordActivity: POST /users/me/activity (user) one batch of clicks on a folded page; 204.
func RecordActivity(svc services.ActivityService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.RecordActivityRequest
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxActivityBody)
		if err := c.ShouldBindJSON(&req); err != nil {
			code := http.StatusBadRequest
			if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
				code = http.StatusRequestEntityTooLarge
			}
			models.FormatError(c, &models.ApiError{Code: code, Error: err})
			return
		}
		if apiErr := svc.Record(c.Request.Context(), c.GetString("user_id"), c.GetString("role"), req); apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// GetStreak: GET /users/me/streak (user) the caller's flame: current and best streak, today and the last 7 days.
func GetStreak(svc services.ActivityService) gin.HandlerFunc {
	return func(c *gin.Context) {
		result, apiErr := svc.Streak(c.Request.Context(), c.GetString("user_id"), c.GetString("role"))
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// GetUserActivity: GET /admin/users/:id/activity?days=30 (admin) the active days of a student.
func GetUserActivity(svc services.ActivityService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ActivityOverviewRequest
		if err := c.ShouldBindQuery(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.UserActivity(c.Request.Context(), c.Param("id"), req.Days)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// GetUserActivityEvents: GET /admin/users/:id/activity/events?day=YYYY-MM-DD&limit=500 (admin) the exact events of a Tunis day.
func GetUserActivityEvents(svc services.ActivityService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ActivityEventsRequest
		if err := c.ShouldBindQuery(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.UserEvents(c.Request.Context(), c.Param("id"), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// GetActivityOverview: GET /admin/activity/overview (admin) every student with their activity, latest first.
func GetActivityOverview(svc services.ActivityService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ActivityOverviewRequest
		if err := c.ShouldBindQuery(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.Overview(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}
