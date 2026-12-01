package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tiredbooy/Rum/backend/internal/pkg/api/dto"
	"github.com/tiredbooy/Rum/backend/internal/pkg/scp"
)

type scpBody struct {
	User string `json:"user"`
	Host string `json:"host"`
	Path string `json:"path"`
}

// CopyScp adds an SSH copy to the download list and starts it.
//
//	POST /api/v1/downloads/scp
func CopyScp(c *gin.Context) {
	var body scpBody
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, dto.CodeValidation, "invalid request body")
		return
	}
	setting, ok := loadSettings(c)
	if !ok {
		return
	}
	if GlobalManager == nil {
		writeError(c, http.StatusInternalServerError, dto.CodeInternal, "download engine is not ready")
		return
	}
	job, err := GlobalManager.AddScpJob(body.User, body.Host, body.Path, setting.OutDir)
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, scp.ErrBad) {
			code = http.StatusBadRequest
		}
		writeError(c, code, dto.CodeValidation, err.Error())
		return
	}
	go GlobalManager.StartJob(context.Background(), job.ID)
	c.JSON(http.StatusOK, gin.H{"id": job.ID, "path": job.GetOutputPath()})
}
