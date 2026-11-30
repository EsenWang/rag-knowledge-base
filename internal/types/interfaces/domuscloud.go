package interfaces

import (
	"context"

	"github.com/EsenWang/rag-knowledge-base/internal/types"
)

// DomusCloudService 处理 DomusCloud 凭证管理
type DomusCloudService interface {
	// CheckStatus 检查当前空间的 DomusCloud 凭证是否可正常解密
	// needsReinit=true 表示加密状态已损坏（salt 变更等），需要用户重新填写凭证
	CheckStatus(ctx context.Context) (*types.DomusCloudStatusResult, error)
}
