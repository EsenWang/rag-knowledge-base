package handler

import (
	"net/http"

	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/EsenWang/rag-knowledge-base/internal/types/interfaces"
	"github.com/gin-gonic/gin"
)

// Keeps types imported so swag can resolve DomusCloudStatusResult.
var _ types.DomusCloudStatusResult

// DomusCloudHandler 处理 DomusCloud 凭证管理
type DomusCloudHandler struct {
	svc interfaces.DomusCloudService
}

// NewDomusCloudHandler 构造函数
func NewDomusCloudHandler(svc interfaces.DomusCloudService) *DomusCloudHandler {
	return &DomusCloudHandler{svc: svc}
}

// Status GET /api/v1/models/domuscloud/status
// 检查当前空间的 DomusCloud 凭证是否完好，如需重新初始化则返回 needs_reinit=true
//
// Status godoc
// @Summary      检查 DomusCloud 凭证状态
// @Description  检查当前空间的 DomusCloud 凭证是否完好；needs_reinit=true 表示需要重新保存
// @Tags         DomusCloud
// @Produce      json
// @Success      200  {object}  types.DomusCloudStatusResult  "凭证状态"
// @Failure      500  {object}  map[string]interface{}  "服务器错误"
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /models/domuscloud/status [get]
func (h *DomusCloudHandler) Status(c *gin.Context) {
	result, err := h.svc.CheckStatus(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}
