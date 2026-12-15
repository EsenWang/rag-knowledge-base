package service

import (
	"context"
	"strings"

	"github.com/EsenWang/rag-knowledge-base/internal/models/providers"
	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/EsenWang/rag-knowledge-base/internal/types/interfaces"
	"github.com/EsenWang/rag-knowledge-base/internal/utils"
)

type domusCloudService struct {
	tenantRepo interfaces.TenantRepository
}

// NewDomusCloudService 构造 DomusCloudService
func NewDomusCloudService(
	repo interfaces.ModelRepository,
	tenantRepo interfaces.TenantRepository,
) interfaces.DomusCloudService {
	return &domusCloudService{
		tenantRepo: tenantRepo,
	}
}

func IsDomusCloudDocReaderAddr(addr string) bool {
	if providers.DomusCloudBaseURL == "" {
		return false
	}
	readerURL := strings.TrimRight(providers.DomusCloudBaseURL, "/") + "/api/v1/doc/reader"
	return strings.TrimSuffix(strings.TrimSpace(addr), "/") == readerURL
}

// CheckStatus 检查 DomusCloud 凭证是否可正常解密
func (s *domusCloudService) CheckStatus(ctx context.Context) (*types.DomusCloudStatusResult, error) {
	tenantID := types.MustTenantIDFromContext(ctx)

	tenant, err := s.tenantRepo.GetTenantByID(ctx, tenantID)
	if err != nil || tenant == nil {
		return &types.DomusCloudStatusResult{HasModels: false, NeedsReinit: false}, nil
	}

	creds := tenant.Credentials.GetDomusCloud()
	if creds == nil {
		return &types.DomusCloudStatusResult{HasModels: false, NeedsReinit: false}, nil
	}

	// CredentialsConfig.Scan already attempts decryption.
	// If the AES key has rotated, Scan silently keeps the enc:v1:... blob.
	if strings.HasPrefix(creds.AppSecret, utils.EncPrefix) {
		return &types.DomusCloudStatusResult{
			HasModels:   true,
			NeedsReinit: true,
			Reason:      "DomusCloud 凭证解密失败（服务重启后加密密钥已变更），请重新填写 APPID 和 APPSECRET",
		}, nil
	}

	return &types.DomusCloudStatusResult{HasModels: true, NeedsReinit: false}, nil
}
