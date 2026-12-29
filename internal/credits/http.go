package credits

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EsenWang/rag-knowledge-base/internal/logger"
	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func Register(group *gin.RouterGroup, admin gin.HandlerFunc) {
	group.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(Task(c.Request.Context(), ""))
		c.Next()
	})
	group.GET("/credits", endpoint(false, personal))
	group.GET("/credits/history", endpoint(false, history))
	g := group.Group("/system/admin/credits", admin)
	g.GET("", endpoint(true, overview))
	g.GET("/history", endpoint(true, history))
	g.POST("/adjust", endpoint(true, adjust))
	g.POST("/settings", endpoint(true, save))
}

type action func(*gin.Context, *gorm.DB, string) (any, error)

var errInvalid = errors.New("参数无效，请检查输入")
var errConflict = errors.New("数据已变更或操作编号重复，请刷新确认")

func endpoint(admin bool, fn action) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		uid, ok := types.UserIDFromContext(ctx)
		_, apiKey := types.TenantAPIKeyScopeFromContext(ctx)
		if !ok || uid == "" || types.IsSyntheticUserID(uid) || apiKey || admin && !types.IsSystemAdminFromContext(ctx) {
			c.AbortWithStatusJSON(403, gin.H{"message": "无权限"})
			return
		}
		db := store.Load()
		if db == nil {
			if !admin {
				c.JSON(200, gin.H{"mode": "off", "items": []any{}})
				return
			}
			c.JSON(503, gin.H{"message": "请先应用 PostgreSQL 积分迁移 141"})
			return
		}
		data, err := fn(c, db.WithContext(ctx), uid)
		if err != nil {
			switch err {
			case errInvalid, ErrBalance, errConflict:
				c.JSON(409, gin.H{"message": err.Error()})
			default:
				logger.Warnf(ctx, "[credits] operation failed: %v", err)
				c.JSON(500, gin.H{"message": "积分操作失败，请稍后重试"})
			}
			return
		}
		c.JSON(200, data)
	}
}
func query(db *gorm.DB, s string, args ...any) ([]map[string]any, error) {
	rows := make([]map[string]any, 0)
	err := db.Raw(s, args...).Scan(&rows).Error
	return rows, err
}
func personal(c *gin.Context, db *gorm.DB, uid string) (any, error) {
	cfg, _, err := settings(db, 0)
	if err != nil {
		return nil, err
	}
	if err = expire(db, uid); err != nil {
		return nil, err
	}
	var w wallet
	if err = db.Table("credit_wallets").Where("user_id=?", uid).Take(&w).Error; err != nil {
		return nil, err
	}
	out := gin.H{"balance": w.Balance, "frozen": w.Frozen, "mode": cfg.Mode, "low": cfg.Low, "contact": cfg.Contact, "link": cfg.Link, "exempt": w.Exempt || cfg.AdminFree && types.IsSystemAdminFromContext(c.Request.Context())}
	if c.Query("detail") == "1" {
		out["totals"], err = query(db, `SELECT COALESCE(sum(amount) FILTER(WHERE amount>0),0)::bigint issued,COALESCE(-sum(amount) FILTER(WHERE kind='usage'),0)::bigint consumed FROM credit_transactions WHERE user_id=?`, uid)
		if err != nil {
			return nil, err
		}
	}
	if session := c.Query("session"); session != "" {
		out["tasks"], err = query(db, `SELECT task, sum(charged)::bigint charged,sum(cost) FILTER(WHERE status='simulate')::bigint simulated, count(*) calls FROM model_usage_records WHERE user_id=? AND session_id=? AND status NOT IN ('pending','failed') GROUP BY task`, uid, session)
	}
	return out, err
}

func history(c *gin.Context, db *gorm.DB, uid string) (any, error) {
	admin := strings.Contains(c.FullPath(), "/system/admin/")
	if admin {
		uid = c.Query("user")
	}
	page, _ := strconv.Atoi(c.Query("page"))
	page = max(1, min(page, 1000000))
	table := "credit_transactions"
	cols := "t.id,t.user_id,t.kind,t.amount,t.balance,t.ref,t.remark,t.created_at,t.operator_id,t.cents"
	if c.Query("view") == "calls" {
		table = "model_usage_records"
		cols = "t.id,t.user_id,t.kind,t.model,t.task,t.purpose,t.input,t.output,t.cached,t.status,t.cost,t.charged,t.created_at,t.version"
	}
	grouped := c.Query("view") == "tasks"
	if grouped {
		table = "model_usage_records"
		cols = `t.task,t.user_id,max(t.created_at) AS created_at,count(*) calls,sum(t.input+t.output)::bigint tokens,
 sum(t.charged)::bigint charged,coalesce(sum(t.cost) FILTER(WHERE t.status='simulate'),0)::bigint simulated,
 count(*) FILTER(WHERE t.status IN ('missing','capped','expired','unpriced')) unresolved,
 count(*) FILTER(WHERE t.status='pending') pending,count(*) FILTER(WHERE t.status='failed') failed`
	}
	sql := "SELECT " + cols + " FROM " + table + " t WHERE true"
	args := []any{}
	if uid != "" {
		sql += " AND t.user_id=?"
		args = append(args, uid)
	}
	if task := c.Query("task"); task != "" && table == "model_usage_records" {
		sql += " AND t.task=?"
		args = append(args, task)
	}
	if filter := c.Query("kind"); filter != "" {
		sql += " AND t.kind=?"
		args = append(args, filter)
	}
	if days, _ := strconv.Atoi(c.Query("days")); days > 0 {
		sql += " AND t.created_at>=?"
		args = append(args, time.Now().AddDate(0, 0, -min(days, 3650)))
	}
	if grouped {
		sql += " GROUP BY t.user_id,t.task ORDER BY max(t.created_at) DESC,t.user_id,t.task LIMIT 51 OFFSET ?"
	} else {
		sql += " ORDER BY t.created_at DESC,t.id DESC LIMIT 51 OFFSET ?"
	}
	rows, err := query(db, sql, append(args, (page-1)*50)...)
	return gin.H{"items": rows[:min(len(rows), 50)], "more": len(rows) > 50}, err
}
func overview(c *gin.Context, db *gorm.DB, _ string) (any, error) {
	cfg, v, err := settings(db, 0)
	if err != nil {
		return nil, err
	}
	days, _ := strconv.Atoi(c.Query("days"))
	if days <= 0 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -min(days, 3650))
	result := gin.H{"config": cfg, "version": v}
	result["users"], err = query(db, `SELECT u.username,u.email,w.*,coalesce(t.recharged,0) recharged,coalesce(t.consumed,0) consumed
 FROM credit_wallets w JOIN users u ON u.id=w.user_id LEFT JOIN
 (SELECT user_id,sum(amount) FILTER(WHERE kind='recharge')::bigint recharged, -sum(amount) FILTER(WHERE kind='usage')::bigint consumed FROM credit_transactions GROUP BY user_id)t USING(user_id)
 WHERE u.deleted_at IS NULL ORDER BY w.balance DESC,u.username`)
	if err != nil {
		return nil, err
	}
	result["models"], err = query(db, `SELECT DISTINCT id model_id,name model,CASE type WHEN 'KnowledgeQA' THEN 'chat' WHEN 'VLLM' THEN 'vision' WHEN 'Embedding' THEN 'embedding' WHEN 'Rerank' THEN 'rerank' END kind FROM models WHERE deleted_at IS NULL AND type IN ('KnowledgeQA','VLLM','Embedding','Rerank')`)
	if err != nil {
		return nil, err
	}
	// Show the current gateway aliases, retaining the ID when the UI saves rates.
	for _, m := range result["models"].([]map[string]any) {
		for i := range cfg.Rates {
			r := &cfg.Rates[i]
			if r.ModelID != "" && r.ModelID == m["model_id"] && r.Kind == m["kind"] {
				if name, ok := m["model"].(string); ok {
					r.Model = name
				}
			}
		}
	}
	result["stats"], err = query(db, `SELECT model,kind,status,count(*) calls,sum(input+output)::bigint tokens,sum(cost)::bigint cost,sum(charged)::bigint charged FROM model_usage_records WHERE created_at>=? GROUP BY model,kind,status ORDER BY charged DESC`, since)
	if err != nil {
		return nil, err
	}
	result["kb"], err = query(db, `SELECT knowledge_base_id,count(*) calls,sum(charged)::bigint charged,sum(cost) FILTER (WHERE status='simulate')::bigint simulated FROM model_usage_records WHERE knowledge_base_id<>'' AND created_at>=? GROUP BY knowledge_base_id ORDER BY charged DESC LIMIT 20`, since)
	if err != nil {
		return nil, err
	}
	result["totals"], err = query(db, `SELECT COALESCE(sum(amount) FILTER(WHERE amount>0),0)::bigint issued,COALESCE(sum(cents),0)::bigint cents,COALESCE(-sum(amount) FILTER(WHERE kind='usage'),0)::bigint consumed FROM credit_transactions`)
	if err != nil {
		return nil, err
	}
	result["trend"], err = query(db, `SELECT to_char(created_at AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD') AS "day",count(distinct nullif(user_id,'')) users,sum(input+output)::bigint tokens,sum(charged)::bigint charged,sum(cost) FILTER(WHERE status='simulate')::bigint simulated FROM model_usage_records WHERE created_at>=? GROUP BY 1 ORDER BY 1 DESC`, since)
	return result, err
}
func save(c *gin.Context, db *gorm.DB, uid string) (any, error) {
	var req struct {
		Config  Config
		Version int64
	}
	if c.ShouldBindJSON(&req) != nil || !req.Config.valid() {
		return nil, errInvalid
	}
	raw, _ := json.Marshal(req.Config)
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("LOCK TABLE credit_settings IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
			return err
		}
		_, v, err := settings(tx, 0)
		if err != nil {
			return err
		}
		if v != req.Version {
			return errConflict
		}
		return tx.Exec("INSERT INTO credit_settings(config,operator_id) VALUES(?::jsonb,?)", string(raw), uid).Error
	})
	return gin.H{"success": err == nil}, err
}

type adjustment struct {
	Users             []string
	Kind, Remark, Ref string
	Amount, Cents     int64
}

func adjust(c *gin.Context, db *gorm.DB, uid string) (any, error) {
	var req adjustment
	if c.ShouldBindJSON(&req) != nil {
		return nil, errInvalid
	}
	err := apply(db, uid, req)
	return gin.H{"success": err == nil}, err
}
func apply(db *gorm.DB, uid string, r adjustment) error {
	if _, err := uuid.Parse(r.Ref); err != nil || len(r.Users) == 0 || len(r.Users) > 500 || len(r.Remark) > 500 || strings.TrimSpace(r.Remark) == "" || r.Cents < 0 || r.Cents > 1e10 || r.Amount > 1e12 || r.Amount < 0 || r.Kind != "recharge" && r.Cents != 0 {
		return errInvalid
	}
	switch r.Kind {
	case "exempt", "metered":
		if r.Amount != 0 {
			return errInvalid
		}
	case "recharge", "gift", "refund", "deduct":
		if r.Amount == 0 {
			return errInvalid
		}
		if r.Kind == "deduct" {
			r.Amount = -r.Amount
		}
	default:
		return errInvalid
	}
	sort.Strings(r.Users)
	ref := fmt.Sprintf("admin:%s:%s", uid, r.Ref)
	return db.Transaction(func(tx *gorm.DB) error {
		for i, id := range r.Users {
			if id == "" || i > 0 && r.Users[i-1] == id {
				return errInvalid
			}
			w, err := lock(tx, id)
			if err != nil {
				return err
			}
			var count int64
			if err = tx.Table("credit_transactions").Where("user_id=? AND ref=?", id, ref).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return errConflict
			}
			if w.Balance+r.Amount < w.Frozen {
				return ErrBalance
			}
			if w.Balance+r.Amount > 9e15 {
				return errInvalid
			}
			if r.Kind == "exempt" || r.Kind == "metered" {
				w.Exempt = r.Kind == "exempt"
			}
			if err = tx.Exec("UPDATE credit_wallets SET balance=balance+?,exempt=? WHERE user_id=?", r.Amount, w.Exempt, id).Error; err != nil {
				return err
			}
			if err = tx.Exec("INSERT INTO credit_transactions(user_id,kind,amount,balance,operator_id,ref,remark,cents) VALUES(?,?,?,?,?,?,?,?)", id, r.Kind, r.Amount, w.Balance+r.Amount, uid, ref, r.Remark, r.Cents).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
