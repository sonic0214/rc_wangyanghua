package api

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"notify-service/internal/service"
)

// Handler holds API dependencies.
type Handler struct {
	notifyService *service.NotifyService
}

func NewHandler(notifyService *service.NotifyService) *Handler {
	return &Handler{notifyService: notifyService}
}

func (h *Handler) SendNotify(c *gin.Context) {
	var req NotifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "detail": err.Error()})
		return
	}

	resp, err := h.notifyService.SendNotify(c.Request.Context(), &service.NotifyRequest{
		Provider: req.Provider,
		BizID:    req.BizID,
		Data:     req.Data,
	})
	if err != nil {
		if err == service.ErrProviderNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "provider not found"})
			return
		}
		if err == service.ErrBizIDRequired {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "detail": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error", "detail": err.Error()})
		return
	}

	statusCode := http.StatusOK
	if resp.Status == "retrying" {
		statusCode = http.StatusAccepted
	}

	c.JSON(statusCode, NotifyResponse{
		Status:         resp.Status,
		MessageID:      resp.MessageID,
		OriginalStatus: resp.OriginalStatus,
		Reason:         resp.Reason,
	})
}

func (h *Handler) GetStatus(c *gin.Context) {
	messageID := c.Param("message_id")
	if messageID == "" || len(messageID) > 64 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	msg, err := h.notifyService.GetStatus(c.Request.Context(), messageID)
	if err != nil {
		if err == service.ErrMessageNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error", "detail": err.Error()})
		return
	}

	var payload map[string]interface{}
	if len(msg.Payload) > 0 {
		_ = json.Unmarshal(msg.Payload, &payload)
	}

	c.JSON(http.StatusOK, StatusResponse{
		MessageID:  msg.MessageID,
		Provider:   msg.Provider,
		BizID:      msg.BizID,
		Status:     string(msg.Status),
		Data:       payload,
		CreatedAt:  msg.CreatedAt,
		UpdatedAt:  msg.UpdatedAt,
		RetryCount: msg.RetryCount,
		LastError:  msg.LastError,
	})
}
