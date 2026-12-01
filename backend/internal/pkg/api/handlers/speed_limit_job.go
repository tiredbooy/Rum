package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tiredbooy/Rum/backend/internal/pkg/api/dto"
)

type jobSpeedBody struct {
	KBps int `json:"kbps"`
}

// SetJobSpeedLimit sets one download's cap in KB/s. 0 clears it.
//
//	PATCH /api/v1/downloads/:id/speed-limit
func SetJobSpeedLimit(c *gin.Context) {
	var body jobSpeedBody
	if err := c.ShouldBindJSON(&body); err != nil || body.KBps < 0 {
		writeError(c, http.StatusBadRequest, dto.CodeValidation, "speed must be 0 or more")
		return
	}
	if GlobalManager == nil {
		writeError(c, http.StatusInternalServerError, dto.CodeInternal, "download engine is not ready")
		return
	}
	if err := GlobalManager.SetJobSpeedLimit(c.Param("id"), body.KBps); err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"kbps": body.KBps})
}
