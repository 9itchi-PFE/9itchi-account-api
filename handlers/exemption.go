package handlers

import (
	"net/http"

	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/services"

	"github.com/gin-gonic/gin"
)

// ListVerificationExemptions: GET /admin/verification-exemptions (admin) the email domains that skip the signup code.
func ListVerificationExemptions(svc services.VerificationExemptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		result, apiErr := svc.List(c.Request.Context())
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// CreateVerificationExemption: POST /admin/verification-exemptions (admin) exempt an email domain from the code.
func CreateVerificationExemption(svc services.VerificationExemptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.CreateVerificationExemptionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.Create(c.Request.Context(), c.GetString("user_id"), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusCreated, result)
	}
}

// DeleteVerificationExemption: DELETE /admin/verification-exemptions/:domain (admin) require the code again.
func DeleteVerificationExemption(svc services.VerificationExemptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if apiErr := svc.Delete(c.Request.Context(), c.Param("domain")); apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.Status(http.StatusNoContent)
	}
}
