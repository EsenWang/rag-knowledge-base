package docparser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/EsenWang/rag-knowledge-base/internal/logger"

	"github.com/EsenWang/rag-knowledge-base/internal/models/providers"
	"github.com/EsenWang/rag-knowledge-base/internal/models/utils"
	"github.com/EsenWang/rag-knowledge-base/internal/types"
	secutils "github.com/EsenWang/rag-knowledge-base/internal/utils"
	"github.com/google/uuid"
)

const (
	// defaultDomusCloudPollTimeout bounds how long one async task is polled;
	// DOMUS_DOMUSCLOUD_TIMEOUT overrides it. It must stay below
	// DOMUS_DOCREADER_CALL_TIMEOUT (default 30m) or the hardcoded value, not
	// the configured one, is what fails a slow parse.
	defaultDomusCloudPollTimeout = 20 * time.Minute
)

// DomusCloudSignedDocumentReader implements the docreader HTTP protocol with DomusCloud signing.
type DomusCloudSignedDocumentReader struct {
	appID               string
	apiKey              string
	client              *http.Client
	initialPollInterval time.Duration
	maxPollInterval     time.Duration
	pollTimeout         time.Duration
}

func NewDomusCloudSignedDocumentReader(appID, apiKey string) (*DomusCloudSignedDocumentReader, error) {
	if appID == "" {
		return nil, fmt.Errorf("DomusCloud appID is required")
	}
	if apiKey == "" {
		return nil, fmt.Errorf("DomusCloud apiKey is required")
	}
	clientCfg := secutils.DefaultSSRFSafeHTTPClientConfig()
	clientCfg.Timeout = 500 * time.Minute
	return &DomusCloudSignedDocumentReader{
		appID:               appID,
		apiKey:              apiKey,
		initialPollInterval: 500 * time.Millisecond,
		maxPollInterval:     10 * time.Second,
		pollTimeout:         requestTimeoutFromEnv("DOMUS_DOMUSCLOUD_TIMEOUT", defaultDomusCloudPollTimeout),
		client:              secutils.NewSSRFSafeHTTPClient(clientCfg),
	}, nil
}

func (p *DomusCloudSignedDocumentReader) Reconnect(addr string) error {
	return nil
}

func (p *DomusCloudSignedDocumentReader) IsConnected() bool { return true }

func (p *DomusCloudSignedDocumentReader) ListEngines(ctx context.Context, overrides map[string]string) ([]types.ParserEngineInfo, error) {
	return []types.ParserEngineInfo{{
		Name:        DomusCloudEngineName,
		Description: "DomusCloud signed docreader",
		FileTypes:   []string{"docx", "doc", "pdf", "md", "markdown", "xlsx", "xls", "pptx", "ppt"},
		Available:   true,
	}}, nil
}

func (p *DomusCloudSignedDocumentReader) Read(ctx context.Context, req *types.ReadRequest) (*types.ReadResult, error) {
	if providers.DomusCloudBaseURL == "" {
		return nil, fmt.Errorf("DOMUS_CLOUD_BASE_URL is not configured")
	}
	logger.Infof(ctx, "[DomusCloud] read start file=%q type=%q engine=%q hasURL=%v contentLen=%d requestID=%q",
		req.FileName, req.FileType, req.ParserEngine, strings.TrimSpace(req.URL) != "", len(req.FileContent), req.RequestID)
	body := httpReadRequest{
		FileName:  req.FileName,
		FileType:  req.FileType,
		URL:       req.URL,
		Title:     req.Title,
		RequestID: req.RequestID,
		Config: &httpReadConfig{
			ParserEngine:          req.ParserEngine,
			ParserEngineOverrides: req.ParserEngineOverrides,
		},
	}
	if len(req.FileContent) > 0 {
		body.FileContent = base64.StdEncoding.EncodeToString(req.FileContent)
	}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		logger.Errorf(context.Background(), "[DomusCloud] marshal read request: %v", err)
		return nil, fmt.Errorf("http marshal read request: %w", err)
	}
	httpReq, err := p.newSignedRequest(ctx, http.MethodPost, providers.DomusCloudBaseURL+"/api/v1/doc/reader", jsonBody)
	if err != nil {
		logger.Errorf(context.Background(), "[DomusCloud] signed read request: %v", err)
		return nil, err
	}
	resp, err := p.client.Do(httpReq)
	if err != nil {
		logger.Errorf(context.Background(), "[DomusCloud] http read request failed: %v", err)
		return nil, fmt.Errorf("http read failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		preview := readErrorPreview(resp.Body)
		logger.Errorf(context.Background(), "[DomusCloud] http read unexpected status %d: %s",
			resp.StatusCode, preview)
		return nil, fmt.Errorf("http read status %d: %s", resp.StatusCode, preview)
	}
	bodyBytes, err := readCapped(resp.Body, maxJSONResponseBytes)
	if err != nil {
		return nil, fmt.Errorf("http read response: %w", err)
	}
	var submit domusCloudAsyncSubmitResponse
	if err := json.Unmarshal(bodyBytes, &submit); err != nil {
		logger.Errorf(context.Background(), "[DomusCloud] decode read submit response: %v", err)
		return nil, fmt.Errorf("http decode read submit response: %w", err)
	}
	if strings.TrimSpace(submit.TaskID) == "" {
		logger.Errorf(context.Background(), "[DomusCloud] submit response missing task_id (status=%q message=%q)", submit.Status, submit.Message)
		return nil, fmt.Errorf("domuscloud docreader submit response missing task_id")
	}
	logger.Infof(ctx, "[DomusCloud] task submitted task_id=%s file=%q type=%q", submit.TaskID, req.FileName, req.FileType)
	return p.pollTaskResult(ctx, submit.TaskID)
}

type domusCloudAsyncSubmitResponse struct {
	TaskID    string `json:"task_id"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	CreatedAt int64  `json:"created_at"`
}

type domusCloudAsyncTaskResponse struct {
	TaskID    string            `json:"task_id"`
	Status    string            `json:"status"`
	Message   string            `json:"message"`
	Progress  float64           `json:"progress"`
	Result    *httpReadResponse `json:"result"`
	Error     string            `json:"error"`
	CreatedAt int64             `json:"created_at"`
	UpdatedAt int64             `json:"updated_at"`
}

func (p *DomusCloudSignedDocumentReader) pollTaskResult(ctx context.Context, taskID string) (*types.ReadResult, error) {
	pollCtx := ctx
	if p.pollTimeout > 0 {
		var cancel context.CancelFunc
		pollCtx, cancel = context.WithTimeout(ctx, p.pollTimeout)
		defer cancel()
	}
	statusURL := providers.DomusCloudBaseURL + "/api/v1/doc/" + taskID
	currentInterval := p.initialPollInterval
	for {
		httpReq, err := p.newSignedRequest(pollCtx, http.MethodGet, statusURL, nil)
		if err != nil {
			logger.Errorf(context.Background(), "[DomusCloud] poll signed request task_id=%s: %v", taskID, err)
			return nil, err
		}
		resp, err := p.client.Do(httpReq)
		if err != nil {
			logger.Errorf(context.Background(), "[DomusCloud] http poll task_id=%s failed: %v", taskID, err)
			return nil, fmt.Errorf("http poll task failed: %w", err)
		}
		var taskResp domusCloudAsyncTaskResponse
		func() {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				preview := readErrorPreview(resp.Body)
				err = fmt.Errorf("http poll task status %d: %s", resp.StatusCode, preview)
				logger.Errorf(context.Background(), "[DomusCloud] poll task_id=%s status %d: %s",
					taskID, resp.StatusCode, preview)
				return
			}
			bodyBytes, readErr := readCapped(resp.Body, maxResultResponseBytes)
			if readErr != nil {
				err = fmt.Errorf("http poll task response: %w", readErr)
				logger.Errorf(context.Background(), "[DomusCloud] poll task_id=%s read response: %v", taskID, readErr)
				return
			}
			if decodeErr := json.Unmarshal(bodyBytes, &taskResp); decodeErr != nil {
				err = fmt.Errorf("http decode task response: %w", decodeErr)
				logger.Errorf(context.Background(), "[DomusCloud] poll task_id=%s decode response: %v", taskID, decodeErr)
			}
		}()
		if err != nil {
			return nil, err
		}
		switch taskResp.Status {
		case "completed":
			if taskResp.Result == nil {
				logger.Infof(ctx, "[DomusCloud] task_id=%s completed with no result payload", taskID)
				return &types.ReadResult{}, nil
			}
			res := fromHTTPReadResponse(taskResp.Result)
			if res.Error != "" {
				logger.Errorf(ctx, "[DomusCloud] task_id=%s completed with result.error: %s", taskID, res.Error)
			} else {
				logger.Debugf(ctx, "[DomusCloud] task_id=%s completed ok markdownLen=%d", taskID, len(res.MarkdownContent))
			}
			return res, nil
		case "failed":
			if taskResp.Error != "" {
				logger.Errorf(context.Background(), "[DomusCloud] task_id=%s failed: %s", taskID, taskResp.Error)
				return nil, fmt.Errorf("domuscloud docreader task failed: %s", taskResp.Error)
			}
			logger.Errorf(context.Background(), "[DomusCloud] task_id=%s failed: %s", taskID, taskResp.Message)
			return nil, fmt.Errorf("domuscloud docreader task failed: %s", taskResp.Message)
		case "cancelled":
			if taskResp.Error != "" {
				logger.Errorf(context.Background(), "[DomusCloud] task_id=%s cancelled: %s", taskID, taskResp.Error)
				return nil, fmt.Errorf("domuscloud docreader task cancelled: %s", taskResp.Error)
			}
			logger.Errorf(context.Background(), "[DomusCloud] task_id=%s cancelled", taskID)
			return nil, fmt.Errorf("domuscloud docreader task cancelled")
		}
		if err := pollCtx.Err(); err != nil {
			logger.Errorf(ctx, "[DomusCloud] poll task_id=%s aborted before sleep: %v", taskID, err)
			return nil, err
		}

		// Exponential backoff: multiply by 1.5 each time, cap at maxPollInterval
		select {
		case <-pollCtx.Done():
			logger.Errorf(ctx, "[DomusCloud] poll task_id=%s stopped: %v", taskID, pollCtx.Err())
			return nil, pollCtx.Err()
		case <-time.After(currentInterval):
			// Update interval for next iteration
			nextInterval := time.Duration(float64(currentInterval) * 1.5)
			if nextInterval > p.maxPollInterval {
				nextInterval = p.maxPollInterval
			}
			currentInterval = nextInterval
		}
	}
}

func (p *DomusCloudSignedDocumentReader) newSignedRequest(ctx context.Context, method, url string, body []byte) (*http.Request, error) {
	requestID := uuid.New().String()
	if len(body) == 0 {
		body = []byte("{}")
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		logger.Errorf(context.Background(), "[DomusCloud] http new request %s %s: %v", method, url, err)
		return nil, fmt.Errorf("http new request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.ContentLength = int64(len(body))
	for k, v := range utils.Sign(p.appID, p.apiKey, requestID, string(body)) {
		httpReq.Header.Set(k, v)
	}
	return httpReq, nil
}

// PreprocessImage is not offered by the cloud-signed reader: page straightening
// runs in the local docreader service, while this reader talks to DomusCloud.
// It reports that as a verdict — fallback=true, no error — so the caller's only
// fallback (OCR the original bytes) needs no special case and nothing looks like
// a failure in the logs.
func (p *DomusCloudSignedDocumentReader) PreprocessImage(_ context.Context, _ []byte) ([]byte, bool, error) {
	return nil, true, nil
}
