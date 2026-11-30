package router

import (
	"github.com/EsenWang/rag-knowledge-base/internal/handler"
	"github.com/EsenWang/rag-knowledge-base/internal/sandbox"
	"github.com/EsenWang/rag-knowledge-base/internal/sandbox/allocation"
)

func deploymentCapabilitiesFromRouter(params RouterParams) handler.DeploymentCapabilitiesData {
	return handler.BuildDeploymentCapabilities(handler.Edition, handler.DeploymentFeatureAvailability{
		Organizations: params.OrganizationHandler != nil,
		Agents:        params.CustomAgentHandler != nil,
		IM:            params.IMHandler != nil,
		// Match RegisterEmbedChannelRoutes: management routes depend on handler only.
		Embed:     params.EmbedChannelHandler != nil,
		MCPServer: false,
		API:       params.TenantHandler != nil && params.TenantAPIKeyService != nil,
		MCP: params.MCPServiceHandler != nil &&
			params.MCPCredentialsHandler != nil &&
			params.MCPOAuthHandler != nil,
		WebSearch: params.WebSearchHandler != nil &&
			params.WebSearchProviderHandler != nil &&
			params.WebSearchCredentialsHandler != nil,
		VectorStore:           params.VectorStoreHandler != nil,
		Storage:               params.StorageBackendHandler != nil,
		Sandbox:               params.SandboxConfigHandler != nil,
		SandboxDocker:         sandbox.DockerBackendEnabled(),
		SandboxHost:           params.HostSandbox.Manager != nil,
		SandboxRemote:         params.SandboxConfigHandler != nil && !params.HostSandbox.Desktop,
		SandboxUserAllocation: allocation.UserModeAvailable(),
	})
}
