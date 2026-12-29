package credits

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestRates(t *testing.T) {
	r := Rate{Input: 500, Output: 2000, Cache: 10}
	cost, ok := (Usage{Input: 6000, Cached: 2000, Output: 800}).cost(r, 1000)
	require.True(t, ok)
	require.EqualValues(t, 3620000, cost)
	_, ok = (Usage{Input: 20, Cached: 50}).cost(r, 1000)
	require.False(t, ok)
	cost, _ = (Usage{Input: 50}).cost(Rate{Input: 10}, 1000)
	require.EqualValues(t, 500, cost)
}
func OpenTestDatabase(t *testing.T) *gorm.DB {
	if os.Getenv("CREDIT_TEST_DATABASE") != "local" {
		t.Skip("requires local PostgreSQL")
	}
	schema := "billing_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	u := url.URL{Scheme: "postgres", Host: "127.0.0.1:" + os.Getenv("DB_PORT"), User: url.UserPassword(os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD")), Path: os.Getenv("DB_NAME"), RawQuery: "sslmode=disable&search_path=" + schema}
	db, err := gorm.Open(postgres.Open(u.String()), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, db.Exec("CREATE SCHEMA "+schema).Error)
	t.Cleanup(func() { db.Exec("DROP SCHEMA " + schema + " CASCADE") })
	require.NoError(t, db.Exec(`CREATE TABLE users(id text primary key,username text,email text,is_system_admin boolean default false,deleted_at timestamptz);
 CREATE TABLE models(id text,name text,type text,deleted_at timestamptz);
 INSERT INTO models(id,name,type) VALUES ('domus-deepseek-chat','gateway-alias','KnowledgeQA');
 INSERT INTO users(id) VALUES ('old')`).Error)
	migration, err := os.ReadFile("../../migrations/versioned/000141_credits.up.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(migration)).Error)
	applyCreditMigration(t, db, "up")
	Bind(db)
	require.Same(t, db, store.Load())
	t.Cleanup(func() { store.Store(nil) })
	return db
}
func TestPostgresBilling(t *testing.T) {
	db := OpenTestDatabase(t)
	require.NoError(t, db.Exec("INSERT INTO users(id) VALUES ('new'),('admin');UPDATE users SET is_system_admin=true WHERE id='admin'").Error)
	balance := func(id string, b, f int64) {
		w, e := lock(db, id)
		require.NoError(t, e)
		require.Equal(t, b, w.Balance)
		require.Equal(t, f, w.Frozen)
	}
	balance("old", 0, 0)
	balance("new", 100*Scale, 0)
	ctx := Task(context.WithValue(context.Background(), types.UserIDContextKey, "old"), "live")
	usage := &Usage{Input: 6000, Cached: 2000, Output: 800}
	start := func(ctx context.Context) *Ticket {
		a, e := Begin(ctx, "chat", "deepseek-flash", "domus-deepseek-chat", 6500, 1000)
		require.NoError(t, e)
		require.NotNil(t, a)
		return a
	}
	_, err := Begin(ctx, "chat", "deepseek-flash", "domus-deepseek-chat", 100, 1)
	require.ErrorIs(t, err, ErrBalance)
	req := adjustment{Kind: "recharge", Ref: uuid.NewString(), Amount: 10 * Scale, Remark: "test", Users: []string{"old", "new"}}
	require.NoError(t, apply(db, "admin", req))
	require.ErrorIs(t, apply(db, "admin", req), errConflict)
	balance("old", 10*Scale, 0)
	balance("new", 110*Scale, 0)
	a := start(ctx)
	a.Finish(usage, true)
	a.Finish(usage, true)
	balance("old", 6380000, 0)
	start(ctx).Finish(nil, false)
	start(ctx).Finish(nil, true)
	balance("old", 6380000, 0)
	var wg sync.WaitGroup
	var acquired = make(chan *Ticket, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tkt, e := Begin(ctx, "chat", "deepseek-flash", "domus-deepseek-chat", 6500, 1000)
			if e == nil {
				acquired <- tkt
			}
		}()
	}
	wg.Wait()
	close(acquired)
	require.Len(t, acquired, 1)
	for tkt := range acquired {
		tkt.Finish(usage, true)
	}
	balance("old", 2760000, 0)
	job := NewTask(ctx, "doc", []byte("{}"))
	worker := Worker(context.Background(), job, 0)
	require.Equal(t, "old", identity(worker).User)
	embed, err := Begin(worker, "embedding", "BAAI/bge-m3", "domus-bge-m3", 300, 0)
	require.NoError(t, err)
	embed.Finish(&Usage{Total: 50}, true)
	rank, err := Begin(worker, "rerank", "BAAI/bge-reranker-v2-m3", "domus-bge-reranker", 6000, 0)
	require.NoError(t, err)
	rank.Finish(&Usage{Total: 5000}, true)
	balance("old", 2659500, 0)
	retry, e := Begin(Worker(context.Background(), job, 1), "embedding", "BAAI/bge-m3", "domus-bge-m3", 300, 0)
	require.NoError(t, e)
	retry.Finish(&Usage{Total: 50}, true)
	balance("old", 2659500, 0)
	router := gin.New()
	Register(router.Group("/api"), func(c *gin.Context) { c.Next() })
	get := func(path string, admin bool, status int) string {
		r := httptest.NewRequest("GET", path, nil).WithContext(context.WithValue(ctx, types.SystemAdminContextKey, admin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		require.Equal(t, status, w.Code, w.Body.String())
		require.True(t, json.Valid(w.Body.Bytes()))
		return w.Body.String()
	}
	get("/api/system/admin/credits", false, 403)
	require.Contains(t, get("/api/system/admin/credits", true, 200), "gateway-alias")
	require.Contains(t, get("/api/credits?session=test&detail=1", false, 200), "2659500")
	require.NotContains(t, get("/api/credits/history?user=new", false, 200), `"user_id":"new"`)
	require.Contains(t, get("/api/credits/history?view=tasks", false, 200), `"charged":7340500`)
	require.Contains(t, get("/api/credits/history?view=calls", false, 200), "missing")
	// Expiration returns held funds and cannot be settled again.
	oldTicket, e := Begin(ctx, "embedding", "BAAI/bge-m3", "domus-bge-m3", 1000, 0)
	require.NoError(t, e)
	require.NoError(t, db.Exec("UPDATE model_usage_records SET created_at=now()-interval '3 hours' WHERE id=?", oldTicket.id).Error)
	require.NoError(t, expire(db, "old"))
	oldTicket.Finish(&Usage{Input: 1000}, true)
	balance("old", 2659500, 0)
	// Settings use optimistic version checks and open tasks retain their price.
	cfg, ver, e := settings(db, 0)
	require.NoError(t, e)
	cfg.Rates[0].Output = 999
	body, _ := json.Marshal(map[string]any{"config": cfg, "version": ver})
	for _, code := range []int{200, 409} {
		request := httptest.NewRequest("POST", "/api/system/admin/credits/settings", strings.NewReader(string(body))).WithContext(context.WithValue(ctx, types.SystemAdminContextKey, true))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)
		require.Equal(t, code, w.Code, w.Body.String())
	}
	prior, e := Begin(ctx, "chat", "deepseek-flash", "domus-deepseek-chat", 200, 100)
	require.NoError(t, e)
	require.EqualValues(t, 2000, prior.rate.Output)
	prior.Finish(nil, false)
	next, e := Begin(Task(ctx, "new-price"), "chat", "deepseek-flash", "domus-deepseek-chat", 200, 100)
	require.NoError(t, e)
	require.EqualValues(t, 999, next.rate.Output)
	next.Finish(nil, false)
	// The session principal, never the supplied target user, authorizes writes.
	post := func(admin bool, r adjustment, expected int) {
		raw, e := json.Marshal(r)
		require.NoError(t, e)
		req := httptest.NewRequest("POST", "/api/system/admin/credits/adjust", strings.NewReader(string(raw)))
		principal := ctx
		if admin {
			principal = context.WithValue(ctx, types.UserIDContextKey, "admin")
		}
		req = req.WithContext(context.WithValue(principal, types.SystemAdminContextKey, admin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, expected, w.Code, w.Body.String())
	}
	req = adjustment{Users: []string{"old", "new"}, Kind: "gift", Amount: Scale, Ref: uuid.NewString(), Remark: "bulk"}
	post(false, req, 403)
	balance("old", 2659500, 0)
	post(true, req, 200)
	post(true, req, 409)
	balance("old", 3659500, 0)
	balance("new", 111*Scale, 0)
	req.Kind = "deduct"
	req.Amount = 5 * Scale
	req.Ref = uuid.NewString()
	post(true, req, 409)
	// The other recipient's adjustment is rolled back too.
	balance("new", 111*Scale, 0)
	req.Kind = "exempt"
	req.Amount = 0
	req.Ref = uuid.NewString()
	post(true, req, 200)
	start(ctx).Finish(usage, true)
	balance("old", 3659500, 0)
	req.Kind = "metered"
	req.Ref = uuid.NewString()
	post(true, req, 200)
	req.Users = []string{"old"}
	req.Kind = "recharge"
	req.Amount = Scale
	req.Cents = 10
	req.Ref = uuid.NewString()
	post(true, req, 200)
	balance("old", 4659500, 0)
	require.Contains(t, get("/api/system/admin/credits/history?kind=recharge", true, 200), `"cents":10`)
	down, err := os.ReadFile("../../migrations/versioned/000141_credits.down.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(down)).Error)
}

func applyCreditMigration(t *testing.T, db *gorm.DB, direction string) {
	t.Helper()
	sql, err := os.ReadFile("../../migrations/versioned/000142_live_credits." + direction + ".sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(sql)).Error)
}

func TestLiveMigration(t *testing.T) {
	db := OpenTestDatabase(t)
	cfg, v, err := settings(db, 0)
	require.NoError(t, err)
	require.Equal(t, "live", cfg.Mode)
	cfg.Mode = "simulate"
	require.False(t, cfg.valid())
	applyCreditMigration(t, db, "up")
	_, next, err := settings(db, 0)
	require.NoError(t, err)
	require.Equal(t, v, next)
	applyCreditMigration(t, db, "down")
	var mode string
	require.NoError(t, db.Raw("SELECT config->>'mode' FROM credit_settings ORDER BY version DESC LIMIT 1").Scan(&mode).Error)
	require.Equal(t, "simulate", mode)
	require.NoError(t, db.Exec("INSERT INTO credit_tasks(user_id,task,version) SELECT 'old','legacy',max(version) FROM credit_settings").Error)
	applyCreditMigration(t, db, "up")
	ctx := Task(context.WithValue(context.Background(), types.UserIDContextKey, "old"), "legacy")
	ticket, err := Begin(ctx, "chat", "deepseek-flash", "domus-deepseek-chat", 100, 10)
	require.NoError(t, err)
	require.Nil(t, ticket)
	require.NoError(t, db.Exec(`INSERT INTO credit_settings(config, operator_id) SELECT jsonb_set(config,'{mode}','"off"'),'admin' FROM credit_settings ORDER BY version DESC LIMIT 1`).Error)
	for _, direction := range []string{"down", "up"} {
		applyCreditMigration(t, db, direction)
		cfg, _, err = settings(db, 0)
		require.NoError(t, err)
		require.Equal(t, "off", cfg.Mode)
	}
}
