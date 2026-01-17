package api

type NotifyRequest struct {
	Provider string                 `json:"provider" binding:"required"`
	BizID    string                 `json:"biz_id" binding:"required"`
	Data     map[string]interface{} `json:"data" binding:"required"`
}
