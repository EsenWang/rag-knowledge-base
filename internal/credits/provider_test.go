package credits_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EsenWang/rag-knowledge-base/internal/credits"
	"github.com/EsenWang/rag-knowledge-base/internal/models/api"
	"github.com/EsenWang/rag-knowledge-base/internal/models/api/cohererank"
	"github.com/EsenWang/rag-knowledge-base/internal/models/api/openaiembeddings"
	"github.com/EsenWang/rag-knowledge-base/internal/models/chat"
	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/stretchr/testify/require"
)

// Exercise the actual model wrappers, including a usage-only SSE trailer.
// No vendor credentials or public network access are needed.
func TestProviderBilling(t *testing.T) {
	db := credits.OpenTestDatabase(t)
	require.NoError(t, db.Exec(`INSERT INTO credit_settings(config,operator_id) SELECT jsonb_set(config,'{mode}','"live"'),'test' FROM credit_settings;
 INSERT INTO users(id) VALUES('tester')`).Error)
	t.Setenv("SSRF_WHITELIST", "127.0.0.1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"content":"ok"}}]}

data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

data: {"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":7,"prompt_cache_hit_tokens":4,"prompt_cache_miss_tokens":8}}

data: [DONE]

`)
		case "/embeddings":
			fmt.Fprint(w, `{"data":[{"index":0,"embedding":[0.1]}],"usage":{"prompt_tokens":3,"total_tokens":3}}`)
		case "/rerank":
			fmt.Fprint(w, `{"results":[{"index":0,"relevance_score":0.8}],"meta":{"billed_units":{"input_tokens":12}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := credits.Task(context.WithValue(context.Background(), types.UserIDContextKey, "tester"), "one-turn")
	model, err := chat.NewChat(&chat.ChatConfig{Source: types.ModelSourceRemote, BaseURL: srv.URL, ModelName: "gateway-alias", ModelID: "domus-deepseek-chat", Provider: "deepseek"}, nil)
	require.NoError(t, err)
	for range 2 {
		stream, err := model.ChatStream(ctx, []chat.Message{{Role: "user", Content: "test"}}, nil)
		require.NoError(t, err)
		for range stream {
		}
	}
	embed := openaiembeddings.New(openaiembeddings.Config{Endpoint: api.Endpoint{Model: "BAAI/bge-m3", BaseURL: srv.URL}})
	_, err = embed.Embed(ctx, []string{"test"}, api.EmbedQuery)
	require.NoError(t, err)
	rank := cohererank.New(cohererank.Config{Endpoint: api.Endpoint{Model: "BAAI/bge-reranker-v2-m3", BaseURL: srv.URL}})
	_, err = rank.Rerank(ctx, "test", []string{"demo"})
	require.NoError(t, err)
	var row struct{ Balance, Frozen, Calls int64 }
	require.NoError(t, db.Raw("SELECT balance,frozen,(SELECT count(*) FROM model_usage_records WHERE task='one-turn') calls FROM credit_wallets WHERE user_id='tester'").Scan(&row).Error)
	require.EqualValues(t, 4, row.Calls)
	require.Zero(t, row.Frozen)
	require.EqualValues(t, 100*credits.Scale-2*18040-30-240, row.Balance)
}
