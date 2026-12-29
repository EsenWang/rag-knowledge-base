package credits

import (
	"context"
	"encoding/json"

	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/hibiken/asynq"
)

func Task(ctx context.Context, id string) context.Context {
	a := identity(ctx)
	if id != "" {
		a.Task = id
	}
	return context.WithValue(ctx, types.CreditContextKey, a)
}

// NewTask attaches a billing identity only, never authorization grants.
// Preserve numbers and arbitrary user content as raw JSON.
func NewTask(ctx context.Context, kind string, body []byte, opts ...asynq.Option) *asynq.Task {
	if store.Load() != nil {
		a := identity(ctx)
		var data map[string]json.RawMessage
		if a.User != "" && json.Unmarshal(body, &data) == nil && data != nil {
			a.Purpose = kind
			if raw := data["knowledge_base_id"]; raw != nil {
				_ = json.Unmarshal(raw, &a.KB)
			}
			data["_credit_actor"], _ = json.Marshal(a)
			if b, err := json.Marshal(data); err == nil {
				body = b
			}
		}
	}
	return asynq.NewTask(kind, body, opts...)
}
func Worker(ctx context.Context, t *asynq.Task, attempt int) context.Context {
	var envelope struct {
		Actor actor `json:"_credit_actor"`
	}
	if json.Unmarshal(t.Payload(), &envelope) != nil || envelope.Actor.User == "" {
		return ctx
	}
	a := envelope.Actor
	a.Retry = a.Retry || attempt > 0
	return context.WithValue(ctx, types.CreditContextKey, a)
}
func Size(v any) int {
	if store.Load() == nil {
		return 0
	}
	b, _ := json.Marshal(v)
	return len(b)
}

// BillingOwner carries attribution for a single document in a mixed-user
// wiki batch. Shared reduce/maintenance work stays platform-funded.
type BillingOwner struct{ User, Task, KB string }

func Owner(ctx context.Context) *BillingOwner {
	if store.Load() == nil {
		return nil
	}
	a := identity(ctx)
	if a.User == "" || a.Free {
		return nil
	}
	return &BillingOwner{a.User, a.Task, a.KB}
}
func (o *BillingOwner) Context(ctx context.Context) context.Context {
	if o == nil {
		return ctx
	}
	return context.WithValue(ctx, types.CreditContextKey, actor{User: o.User, Task: o.Task, KB: o.KB, Purpose: "wiki", Free: identity(ctx).Free})
}
