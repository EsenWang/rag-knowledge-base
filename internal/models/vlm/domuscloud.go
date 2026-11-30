package vlm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/EsenWang/rag-knowledge-base/internal/logger"
	"github.com/EsenWang/rag-knowledge-base/internal/models/api"
	"github.com/EsenWang/rag-knowledge-base/internal/models/utils"
	"github.com/google/uuid"
)

const (
	domusCloudVLMPath = "/api/v1/chat/completions"
	// maxDomusCloudVLMErrorPreviewBytes bounds how much of a failed response
	// is echoed into the returned error and the caller's logs.
	maxDomusCloudVLMErrorPreviewBytes = 4 << 10
)

// DomusCloudVLM implements VLM via the DomusCloud API.
type DomusCloudVLM struct {
	modelName       string
	remoteModelName string
	modelID         string
	appID           string
	apiKey          string
	baseURL         string
	client          *http.Client
}

// NewDomusCloudVLM creates a DomusCloud-backed VLM instance.
func NewDomusCloudVLM(config *Config) (*DomusCloudVLM, error) {
	if config.AppID == "" {
		return nil, fmt.Errorf("DomusCloud VLM: AppID is required")
	}
	if config.AppSecret == "" {
		return nil, fmt.Errorf("DomusCloud VLM: AppSecret is required")
	}
	baseURL := strings.TrimRight(config.BaseURL, "/")
	if err := validateVLMBaseURL(baseURL); err != nil {
		return nil, err
	}
	remoteModelName := ""
	if config.Extra != nil {
		if v, ok := config.Extra["remote_model_name"]; ok {
			if vs, ok := v.(string); ok {
				remoteModelName = strings.TrimSpace(vs)
			}
		}
	}
	return &DomusCloudVLM{
		modelName:       config.ModelName,
		remoteModelName: remoteModelName,
		modelID:         config.ModelID,
		appID:           config.AppID,
		apiKey:          config.AppSecret,
		baseURL:         baseURL,
		client:          newVLMHTTPClient(vlmHTTPTimeout()),
	}, nil
}

type domusCloudVLMContentPart struct {
	Type     string                 `json:"type"`
	Text     string                 `json:"text,omitempty"`
	ImageURL *domusCloudVLMImageURL `json:"image_url,omitempty"`
}

type domusCloudVLMImageURL struct {
	URL string `json:"url"`
}

type domusCloudVLMMessage struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"`
}

type domusCloudVLMRequest struct {
	Model       string                 `json:"model"`
	Messages    []domusCloudVLMMessage `json:"messages"`
	MaxTokens   int                    `json:"max_tokens,omitempty"`
	Temperature float64                `json:"temperature,omitempty"`
	Stream      bool                   `json:"stream"`
}

type domusCloudVLMResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Predict sends images with a text prompt to the DomusCloud API.
func (v *DomusCloudVLM) Predict(ctx context.Context, imgBytesList [][]byte, prompt string) (string, error) {
	return v.PredictWithOptions(ctx, imgBytesList, prompt, nil)
}

// PredictWithOptions satisfies the interface. The hosted endpoint exposes no
// thinking switch, so the options are accepted and used for nothing — the same
// call goes out as Predict sends.
func (v *DomusCloudVLM) PredictWithOptions(
	ctx context.Context, imgBytesList [][]byte, prompt string, _ *PredictOptions,
) (string, error) {
	var parts []domusCloudVLMContentPart

	parts = append(parts, domusCloudVLMContentPart{
		Type: "text",
		Text: prompt,
	})

	for _, imgBytes := range imgBytesList {
		if len(imgBytes) > 0 {
			mimeType := detectImageMIME(imgBytes)
			b64 := base64.StdEncoding.EncodeToString(imgBytes)
			dataURI := fmt.Sprintf("data:%s;base64,%s", mimeType, b64)
			parts = append(parts, domusCloudVLMContentPart{
				Type: "image_url",
				ImageURL: &domusCloudVLMImageURL{
					URL: dataURI,
				},
			})
		}
	}

	reqBody := domusCloudVLMRequest{
		Model: v.effectiveModelName(),
		Messages: []domusCloudVLMMessage{
			{
				Role:    "user",
				Content: parts,
			},
		},
		MaxTokens:   defaultMaxToks,
		Temperature: float64(defaultTemp),
		Stream:      false,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("domuscloud VLM: marshal: %w", err)
	}

	requestID := uuid.New().String()
	headers := utils.Sign(v.appID, v.apiKey, requestID, string(bodyBytes))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.baseURL+domusCloudVLMPath, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("domuscloud VLM: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, hv := range headers {
		req.Header.Set(k, hv)
	}

	totalImageSize := 0
	for _, img := range imgBytesList {
		totalImageSize += len(img)
	}
	logger.Infof(ctx, "[VLM] Calling DomusCloud API, model=%s, baseURL=%s, numImages=%d, totalImageSize=%d",
		v.effectiveModelName(), v.baseURL, len(imgBytesList), totalImageSize)

	resp, err := v.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("domuscloud VLM: do request: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := readDomusCloudVLMResponse(resp)
	if err != nil {
		return "", err
	}

	var vlmResp domusCloudVLMResponse
	if err := json.Unmarshal(respBytes, &vlmResp); err != nil {
		return "", fmt.Errorf("domuscloud VLM: unmarshal: %w", err)
	}
	if len(vlmResp.Choices) == 0 {
		return "", fmt.Errorf("domuscloud VLM: no choices in response")
	}

	content := vlmResp.Choices[0].Message.Content
	logger.Infof(ctx, "[VLM] DomusCloud response received, len=%d", len(content))
	return content, nil
}

// readDomusCloudVLMResponse reads a completed VLM call. The success body is
// the model's answer, so it goes through the same cap as every other
// non-streaming provider reply instead of being buffered whole. A failed body
// is a vendor error message that callers put in an error and a log line, so
// only a bounded preview is kept.
func readDomusCloudVLMResponse(resp *http.Response) ([]byte, error) {
	if resp.StatusCode != http.StatusOK {
		preview, _ := io.ReadAll(io.LimitReader(resp.Body, maxDomusCloudVLMErrorPreviewBytes))
		return nil, fmt.Errorf("domuscloud VLM: status %d: %s",
			resp.StatusCode, trimPartialUTF8(string(preview)))
	}
	data, err := api.ReadResponseCapped(resp.Body, api.MaxResponseBytes)
	if err != nil {
		return nil, fmt.Errorf("domuscloud VLM: read response: %w", err)
	}
	return data, nil
}

// trimPartialUTF8 drops a trailing incomplete rune. A preview stops on a byte
// count, so a multi-byte error body can end mid-rune; carrying that into an
// error string would put invalid UTF-8 into logs and API responses.
func trimPartialUTF8(s string) string {
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func (v *DomusCloudVLM) effectiveModelName() string {
	if v.remoteModelName != "" {
		return v.remoteModelName
	}
	return v.modelName
}

func (v *DomusCloudVLM) GetModelName() string { return v.modelName }
func (v *DomusCloudVLM) GetModelID() string   { return v.modelID }
