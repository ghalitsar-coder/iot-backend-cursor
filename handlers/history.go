package handlers

import (
	"net/http"
	"strconv"

	"iot-backend-cursor/database"
	"iot-backend-cursor/models"

	"github.com/gin-gonic/gin"
)

// GetHistory returns action history with optional filters
func GetHistory(c *gin.Context) {
	var history []models.ActionHistory
	query := database.DB.Order("created_at DESC").Limit(100)

	// Filter by device type
	if deviceType := c.Query("device_type"); deviceType != "" {
		query = query.Where("device_type = ?", deviceType)
	}

	// Filter by trigger source
	if triggerSource := c.Query("trigger_source"); triggerSource != "" {
		query = query.Where("trigger_source = ?", triggerSource)
	}

	// Filter by status
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	// Limit
	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 && limit <= 1000 {
			query = query.Limit(limit)
		}
	}

	if err := query.Find(&history).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, history)
}

