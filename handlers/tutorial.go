package handlers

import (
	"net/http"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/services"

	"github.com/gin-gonic/gin"
)

// ListTutorials: GET /tutorials the videos and the caller's progress.
func ListTutorials(svc services.TutorialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		result, apiErr := svc.List(c.Request.Context(), c.GetString("user_id"))
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// SaveTutorialProgress: POST /tutorials/:id/progress
func SaveTutorialProgress(svc services.TutorialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.TutorialProgressRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		if apiErr := svc.SaveProgress(c.Request.Context(), c.GetString("user_id"), c.Param("id"), req); apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// MarkTutorialWelcomeSeen: POST /tutorials/:id/seen
func MarkTutorialWelcomeSeen(svc services.TutorialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if apiErr := svc.MarkWelcomeSeen(c.Request.Context(), c.GetString("user_id"), c.Param("id")); apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// ListAdminTutorials: GET /admin/tutorials (admin)
func ListAdminTutorials(svc services.TutorialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		result, apiErr := svc.AdminList(c.Request.Context())
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// CreateTutorial: POST /admin/tutorials (admin) open an upload.
func CreateTutorial(svc services.TutorialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.TutorialRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.Create(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusCreated, result)
	}
}

// UpdateTutorial: PUT /admin/tutorials/:id (admin)
func UpdateTutorial(svc services.TutorialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.TutorialRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.Update(c.Request.Context(), c.Param("id"), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}
