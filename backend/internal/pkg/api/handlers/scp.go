package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tiredbooy/Rum/backend/internal/pkg/api/dto"
	"github.com/tiredbooy/Rum/backend/internal/pkg/scp"
)

type scpBody struct {
	User string `json:"user"`
	Host string `json:"host"`
	Path string `json:"path"`
}

// CopyScp downloads one file with the local scp program.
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
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Minute)
	defer cancel()
	dest, err := scp.Copy(ctx, scp.Request{
		User: body.User, Host: body.Host, Path: body.Path, Dir: setting.OutDir,
	})
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, scp.ErrBad) {
			code = http.StatusBadRequest
		}
		writeError(c, code, dto.CodeValidation, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"path": dest})
}
