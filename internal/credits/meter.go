// Package credits meters provider calls. Money is stored as integer microcredits.
package credits

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/EsenWang/rag-knowledge-base/internal/logger"
	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const Scale int64 = 1_000_000

var store atomic.Pointer[gorm.DB]
var ErrBalance = errors.New("积分不足或已达到任务上限，请联系管理员充值或调整额度")

// Bind is called after migrations. Existing installations with automatic
// migrations disabled can keep running before they install the schema.
func Bind(db *gorm.DB) {
	if db.Dialector.Name() != "postgres" || !db.Migrator().HasTable("credit_settings") {
		logger.Warnf(context.Background(), "[credits] PostgreSQL migration 141 unavailable, billing disabled")
		return
	}
	store.Store(db)
}

type Rate struct {
	ModelID string `json:"model_id,omitempty"`
	Kind    string `json:"kind"`
	Model   string `json:"model"`
	Input   int64  `json:"input"`
	Output  int64  `json:"output"`
	Cache   int64  `json:"cache"`
}
type Config struct {
	Mode      string `json:"mode"`
	Unit      int64  `json:"unit"`
	Gift      int64  `json:"gift"`
	Limit     int64  `json:"limit"`
	Low       int64  `json:"low"`
	AdminFree bool   `json:"admin_free"`
	Link      string `json:"link"`
	Contact   string `json:"contact"`
	Rates     []Rate `json:"rates"`
}

func (c Config) valid() bool {
	if (c.Mode != "off" && c.Mode != "live") || c.Unit < 1 || c.Unit > 1000000 || c.Gift < 0 || c.Low < 0 || c.Limit < 1 || max(c.Gift, c.Low, c.Limit) > 1e12 || len(c.Contact) > 2000 || len(c.Rates) > 500 {
		return false
	}
	if c.Link != "" {
		u, err := url.Parse(c.Link)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(c.Link) > 1024 {
			return false
		}
	}
	seen := map[string]bool{}
	for _, r := range c.Rates {
		k := r.Kind + ":" + strings.ToLower(r.Model)
		if seen[k] || strings.TrimSpace(r.Model) == "" || len(r.Model) > 200 || min(r.Input, r.Output, r.Cache) < 0 || max(r.Input, r.Output, r.Cache) > 1000000 {
			return false
		}
		switch r.Kind {
		case "chat", "vision", "embedding", "rerank":
		default:
			return false
		}
		if r.ModelID != "" {
			idKey := "id:" + r.Kind + ":" + r.ModelID
			if seen[idKey] || len(r.ModelID) > 100 {
				return false
			}
			seen[idKey] = true
		}
		seen[k] = true
	}
	return true
}

// Rules seeded before model aliases were configurable only carry the original
// name. Bind those four defaults by ID without rewriting past pricing versions.
func (c Config) bindBuiltinRates() {
	for i := range c.Rates {
		r := &c.Rates[i]
		if r.ModelID != "" {
			continue
		}
		switch r.Kind + ":" + strings.ToLower(r.Model) {
		case "chat:deepseek-flash":
			r.ModelID = "domus-deepseek-chat"
		case "vision:deepseek-flash":
			r.ModelID = "domus-deepseek-vision"
		case "embedding:baai/bge-m3":
			r.ModelID = "domus-bge-m3"
		case "rerank:baai/bge-reranker-v2-m3":
			r.ModelID = "domus-bge-reranker"
		}
	}
}

func (c Config) rate(kind, model, id string) (Rate, bool) {
	if id != "" {
		for _, r := range c.Rates {
			if r.Kind == kind && r.ModelID == id {
				return r, true
			}
		}
	}
	for _, r := range c.Rates {
		if r.Kind == kind && strings.EqualFold(r.Model, model) {
			return r, true
		}
	}
	return Rate{}, false
}

type snapshot struct {
	Version int64
	Config  string
}

func settings(tx *gorm.DB, version int64) (Config, int64, error) {
	var row snapshot
	q := tx.Table("credit_settings").Select("version,config").Order("version DESC")
	if version > 0 {
		q = q.Where("version=?", version)
	}
	if err := q.Take(&row).Error; err != nil {
		return Config{}, 0, err
	}
	var c Config
	if err := json.Unmarshal([]byte(row.Config), &c); err != nil {
		return c, 0, err
	}
	// Tasks started before migration 142 must never be charged retroactively.
	if version > 0 && c.Mode == "simulate" {
		c.Mode = "off"
	}
	if !c.valid() {
		return c, 0, errors.New("invalid credit settings")
	}
	c.bindBuiltinRates()
	return c, row.Version, nil
}

type Usage struct {
	Input  int64 `json:"prompt_tokens"`
	Output int64 `json:"completion_tokens"`
	Total  int64 `json:"total_tokens"`
	Cached int64 `json:"cached_tokens"`
}

func FromToken(u *types.TokenUsage) *Usage {
	if u == nil {
		return nil
	}
	return &Usage{int64(u.PromptTokens), int64(u.CompletionTokens), int64(u.TotalTokens), int64(max(u.CacheReadTokens, u.CachedTokens))}
}
func (u Usage) cost(r Rate, unit int64) (int64, bool) {
	if min(u.Input, u.Output, u.Cached, u.Total) < 0 || max(u.Input, u.Output, u.Total) > 100000000 || u.Cached > u.Input || u.Input+u.Output == 0 {
		return 0, false
	}
	n := (u.Input-u.Cached)*r.Input + u.Output*r.Output + u.Cached*r.Cache
	return (n*1000 + unit/2) / unit, true
}

type Ticket struct {
	id, uid, mode string
	rate          Rate
	unit, hold    int64
	MaxOutput     int
}
type wallet struct {
	Balance, Frozen       int64
	Exempt, IsSystemAdmin bool
}

func lock(tx *gorm.DB, uid string) (wallet, error) {
	var w wallet
	res := tx.Raw("SELECT w.*,u.is_system_admin FROM credit_wallets w JOIN users u ON u.id=w.user_id WHERE w.user_id=? AND u.deleted_at IS NULL FOR UPDATE OF w", uid).Scan(&w)
	if res.Error != nil {
		return w, res.Error
	}
	if res.RowsAffected != 1 {
		return w, errors.New("积分账户不存在")
	}
	return w, nil
}
func expire(tx *gorm.DB, uid string) error {
	// Match the wallet-before-call lock ordering used by settlement.
	return tx.Exec(`WITH locked AS (SELECT user_id FROM credit_wallets WHERE user_id=? AND EXISTS (SELECT 1 FROM model_usage_records WHERE user_id=? AND status='pending' AND created_at<now()-interval '2 hours') FOR UPDATE),
 stale AS (UPDATE model_usage_records SET status='expired' WHERE user_id IN (SELECT user_id FROM locked) AND status='pending' AND created_at < now()-interval '2 hours' RETURNING reserved)
 UPDATE credit_wallets SET frozen=frozen-(SELECT sum(reserved) FROM stale) WHERE user_id=? AND EXISTS(SELECT 1 FROM stale)`, uid, uid, uid).Error
}

type actor struct {
	User, Task, Purpose, KB string
	Retry                   bool
	Free                    bool
}

func identity(ctx context.Context) actor {
	a, _ := ctx.Value(types.CreditContextKey).(actor)
	if a.User == "" {
		a.User = types.TaskInitiatorFromContext(ctx).UserID
	}
	if a.Task == "" {
		a.Task = uuid.NewString()
	}
	return a
}
func Free(ctx context.Context, reason string) context.Context {
	a := identity(ctx)
	a.Free = true
	a.Purpose = reason
	return context.WithValue(ctx, types.CreditContextKey, a)
}

// Begin takes a short wallet lock, never held across network I/O.
// Estimates are used only for holds. Actual billing requires provider usage.
func Begin(ctx context.Context, kind, model, modelID string, input, budget int) (*Ticket, error) {
	db := store.Load()
	if db == nil {
		return nil, nil
	}
	a := identity(ctx)
	tenant, _ := types.TenantIDFromContext(ctx)
	session, _ := types.SessionIDFromContext(ctx)
	purpose, _ := types.LLMCallMetadataFromContext(ctx)
	if a.Purpose != "" {
		purpose = a.Purpose
	}
	t := &Ticket{id: uuid.NewString(), uid: a.User}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var w wallet
		var err error
		if a.User != "" {
			if err = expire(tx, a.User); err != nil {
				return err
			}
			w, err = lock(tx, a.User)
			if err != nil {
				return err
			}
		}
		var v int64
		if err = tx.Raw("SELECT version FROM credit_tasks WHERE user_id=? AND task=?", a.User, a.Task).Scan(&v).Error; err != nil {
			return err
		}
		cfg, ver, err := settings(tx, v)
		if err != nil {
			return err
		}
		if cfg.Mode == "live" && a.User == "" && !a.Free {
			if id, _ := types.UserIDFromContext(ctx); types.IsSyntheticUserID(id) {
				return errors.New("该接口身份未绑定积分钱包")
			}
		}
		if cfg.Mode == "off" {
			return nil
		}
		if v == 0 {
			if err = tx.Exec("INSERT INTO credit_tasks VALUES(?,?,?) ON CONFLICT DO NOTHING", a.User, a.Task, ver).Error; err != nil {
				return err
			}
		}
		t.mode = cfg.Mode
		t.unit = cfg.Unit
		r, found := cfg.rate(kind, model, modelID)
		t.rate = r
		if a.User == "" || a.Free || w.Exempt || (cfg.AdminFree && w.IsSystemAdmin) {
			t.mode = "free"
		}
		if !found {
			if t.mode == "live" {
				return errors.New("模型尚未配置积分倍率，请联系管理员")
			}
			t.mode = "unpriced"
		}
		if a.Retry && t.mode == "live" {
			// A denied call must not become free just because a worker retried it.
			var previous bool
			if err = tx.Raw("SELECT EXISTS(SELECT 1 FROM model_usage_records WHERE user_id=? AND task=? AND model=? AND kind=? AND purpose=? AND status IN ('live','capped'))", a.User, a.Task, model, kind, purpose).Scan(&previous).Error; err != nil {
				return err
			}
			if previous {
				t.mode = "free"
			}
		}
		if t.mode == "live" && max(r.Input, r.Output, r.Cache) > 0 {
			var used int64
			if err = tx.Raw("SELECT COALESCE(sum(CASE WHEN status='pending' THEN reserved ELSE charged END),0) FROM model_usage_records WHERE user_id=? AND task=?", a.User, a.Task).Scan(&used).Error; err != nil {
				return err
			}
			available := min(w.Balance-w.Frozen, cfg.Limit-used)
			if available <= 0 {
				return ErrBalance
			}
			// Allow incremental spending even on small balances. Never debit beyond the hold.
			estimate := int64(min(max(input, 1), 100000000)) * max(r.Input, r.Cache)
			if r.Output > 0 {
				if budget <= 0 {
					budget = 8192
				}
				budget = min(budget, 1000000)
				affordable := (available*cfg.Unit/1000 - estimate) / r.Output
				if affordable <= 0 {
					return ErrBalance
				}
				t.MaxOutput = min(budget, int(affordable))
				estimate += int64(t.MaxOutput) * r.Output
			}
			t.hold = (estimate*1000 + cfg.Unit - 1) / cfg.Unit
			if t.hold > available {
				return ErrBalance
			}
			if err = tx.Exec("UPDATE credit_wallets SET frozen=frozen+? WHERE user_id=?", t.hold, a.User).Error; err != nil {
				return err
			}
		}
		return tx.Exec(`INSERT INTO model_usage_records(id,user_id,task,tenant_id,session_id,knowledge_base_id,model,kind,purpose,version,status,reserved) VALUES(?,?,?,?,?,?,?,?,?,?,'pending',?)`, t.id, a.User, a.Task, tenant, session, a.KB, model, kind, purpose, ver, t.hold).Error
	})
	if err != nil || t.mode == "" {
		return nil, err
	}
	return t, nil
}

func (t *Ticket) Finish(u *Usage, success bool) {
	if t == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var err error
	for i := 0; i < 3; i++ {
		if err = t.settle(store.Load().WithContext(ctx), u, success); err == nil {
			return
		}
	}
	logger.Warnf(ctx, "[credits] settlement requires review call=%s error=%v", t.id, err)
}
func (t *Ticket) settle(db *gorm.DB, u *Usage, success bool) error {
	var usage Usage
	if u != nil {
		usage = *u
	}
	if t.rate.Kind == "embedding" || t.rate.Kind == "rerank" {
		if usage.Input == 0 {
			usage.Input = usage.Total
		}
		usage.Cached = 0
	}
	cost, valid := usage.cost(t.rate, t.unit)
	status := t.mode
	var debit int64
	switch {
	case !success:
		status = "failed"
	case !valid:
		status = "missing"
	case t.mode == "live":
		debit = min(cost, t.hold)
		if cost > t.hold {
			status = "capped"
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var w wallet
		var err error
		if t.hold > 0 {
			w, err = lock(tx, t.uid)
			if err != nil {
				return err
			}
		}
		res := tx.Exec(`UPDATE model_usage_records SET input=?,output=?,cached=?,cost=?,charged=?,status=? WHERE id=? AND status='pending'`, usage.Input, usage.Output, usage.Cached, cost, debit, status, t.id)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		if t.hold == 0 {
			return nil
		}
		if err = tx.Exec("UPDATE credit_wallets SET balance=balance-?,frozen=frozen-? WHERE user_id=?", debit, t.hold, t.uid).Error; err != nil {
			return err
		}
		if debit == 0 {
			return nil
		}
		return tx.Exec("INSERT INTO credit_transactions(user_id,kind,amount,balance,operator_id,ref) VALUES(?,'usage',?,?,?,?)", t.uid, -debit, w.Balance-debit, t.uid, fmt.Sprintf("call:%s", t.id)).Error
	})
}
