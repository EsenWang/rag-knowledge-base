package router

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/EsenWang/rag-knowledge-base/internal/config"
	"github.com/EsenWang/rag-knowledge-base/internal/handler"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestNewRouterFrontendStaticEditionOptIn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name      string
		edition   string
		webDir    string
		wantIndex bool
	}{
		{name: "standard explicit directory", edition: "standard", webDir: "web", wantIndex: true},
		{name: "standard default directory", edition: "standard"},
		{name: "standard missing directory", edition: "standard", webDir: "missing"},
		{name: "standard missing index", edition: "standard", webDir: "empty"},
		{name: "lite default directory", edition: "lite", wantIndex: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)
			require.NoError(t, os.MkdirAll(filepath.Join(root, "web", "assets"), 0o700))
			require.NoError(t, os.Mkdir(filepath.Join(root, "empty"), 0o700))
			index := "<!doctype html><html><body>Domus</body></html>"
			asset := "console.log('Domus');"
			require.NoError(t, os.WriteFile(filepath.Join(root, "web", "index.html"), []byte(index), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(root, "web", "assets", "app-test.js"), []byte(asset), 0o600))
			webDir := ""
			if tc.webDir != "" {
				webDir = filepath.Join(root, tc.webDir)
			}
			t.Setenv("DOMUS_WEB_DIR", webDir)
			t.Setenv("LOCAL_STORAGE_BASE_DIR", filepath.Join(root, "files"))
			previousEdition := handler.Edition
			handler.Edition = tc.edition
			t.Cleanup(func() { handler.Edition = previousEdition })

			r := NewRouter(RouterParams{
				Config:        &config.Config{},
				SystemHandler: &handler.SystemHandler{},
			})
			for _, path := range []string{"/", "/login", "/assets/app-test.js"} {
				recorder := httptest.NewRecorder()
				r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
				if !tc.wantIndex {
					require.Equal(t, http.StatusUnauthorized, recorder.Code, path)
					continue
				}
				require.Equal(t, http.StatusOK, recorder.Code, path)
				if path == "/assets/app-test.js" {
					require.Equal(t, asset, recorder.Body.String())
				} else {
					require.Contains(t, recorder.Header().Get("Content-Type"), "text/html")
					require.Equal(t, index, recorder.Body.String())
				}
			}

			recorder := httptest.NewRecorder()
			r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
			require.Equal(t, http.StatusUnauthorized, recorder.Code)
			require.Contains(t, recorder.Body.String(), "missing authentication")

			for _, route := range r.Routes() {
				require.NotContains(t, route.Path, "/mcp/", "removed MCP server route")
				require.NotContains(t, route.Path, "/automations", "removed automation route")
			}

		})
	}
}

func TestFrontendStaticDoesNotInterceptMatchedBackendRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	webDir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(webDir, "backend"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(webDir, "index.html"), []byte("spa"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(webDir, "backend", "collision"), []byte("static file"), 0o600))
	t.Setenv("DOMUS_WEB_DIR", webDir)

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			r := gin.New()
			serveFrontendStatic(r)
			authCalled := false
			handlerCalled := false
			r.Handle(method, "/backend/:id", func(c *gin.Context) {
				authCalled = true
				c.AbortWithStatus(http.StatusUnauthorized)
			}, func(c *gin.Context) {
				handlerCalled = true
				c.Status(http.StatusOK)
			})

			recorder := httptest.NewRecorder()
			r.ServeHTTP(recorder, httptest.NewRequest(method, "/backend/collision", nil))

			require.Equal(t, http.StatusUnauthorized, recorder.Code)
			require.True(t, authCalled, "matched backend authentication must run before static serving")
			require.False(t, handlerCalled, "authentication rejection must stop the backend handler")
			require.Empty(t, recorder.Header().Get("Cache-Control"))
		})
	}
}

func TestFrontendStaticDoesNotInterceptResourceGrant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	webDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(webDir, "index.html"), []byte("spa"), 0o600))
	t.Setenv("DOMUS_WEB_DIR", webDir)

	r := gin.New()
	serveFrontendStatic(r)
	r.GET("/r/:token", func(c *gin.Context) { c.String(http.StatusOK, "resource") })

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/r/token", nil)
	r.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "resource", recorder.Body.String())
}
