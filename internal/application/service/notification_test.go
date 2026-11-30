package service

import (
	"context"
	"fmt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"path/filepath"
	"testing"
	"time"

	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/stretchr/testify/require"
)

func TestNotificationHistoryCursorAndOwnerIsolation(t *testing.T) {
	f := newNotificationFixture(t)
	svc := NewNotificationService(f.db)
	svc.now = func() time.Time { return f.now }
	for i := 0; i < 25; i++ {
		svc.Notify(f.ctx, &types.Notification{
			ID: fmt.Sprintf("n-%02d", i), TenantID: notificationTenant, UserID: "u",
			Kind: types.NotificationAutomationSucceeded, Title: "done", CreatedAt: f.now,
		})
	}
	svc.Notify(f.ctx, &types.Notification{
		TenantID: notificationTenant, UserID: "other",
		Kind: types.NotificationAutomationFailed, Title: "private", CreatedAt: f.now,
	})
	svc.Notify(f.ctx, &types.Notification{
		TenantID: notificationTenant + 1, UserID: "u",
		Kind: types.NotificationAutomationFailed, Title: "other tenant", CreatedAt: f.now,
	})
	page, err := svc.List(f.ctx, 20, false, "")
	require.NoError(t, err)
	require.Len(t, page.Items, 20)
	require.EqualValues(t, 25, page.Unread)
	require.Equal(t, "n-24", page.Items[0].ID)
	require.NotEmpty(t, page.NextCursor)
	// A new arrival and a deleted boundary row must not shift the second page.
	svc.Notify(f.ctx, &types.Notification{
		TenantID: notificationTenant, UserID: "u",
		Kind: types.NotificationAutomationSucceeded, Title: "new", CreatedAt: f.now.Add(time.Minute),
	})
	require.NoError(t, f.db.Delete(&types.Notification{}, "id = ?", page.Items[19].ID).Error)
	next, err := svc.List(f.ctx, 20, false, page.NextCursor)
	require.NoError(t, err)
	require.Len(t, next.Items, 5)
	require.Equal(t, "n-04", next.Items[0].ID)
	require.Equal(t, "n-00", next.Items[4].ID)
	require.Empty(t, next.NextCursor)
	_, err = svc.List(f.ctx, 20, false, "broken")
	require.Error(t, err)
}

func TestNotificationClearReadOnlyTouchesCallersReadHistory(t *testing.T) {
	f := newNotificationFixture(t)
	svc := NewNotificationService(f.db)
	svc.now = func() time.Time { return f.now }
	rows := []*types.Notification{
		{ID: "read", TenantID: notificationTenant, UserID: "u", ReadAt: &f.now},
		{ID: "unread", TenantID: notificationTenant, UserID: "u"},
		{ID: "other-user", TenantID: notificationTenant, UserID: "other", ReadAt: &f.now},
		{ID: "other-tenant", TenantID: notificationTenant + 1, UserID: "u", ReadAt: &f.now},
	}
	for _, row := range rows {
		row.Kind = types.NotificationAutomationSucceeded
		svc.Notify(f.ctx, row)
	}
	require.NoError(t, svc.ClearRead(f.ctx))
	var remaining []types.Notification
	require.NoError(t, f.db.Order("id").Find(&remaining).Error)
	require.Len(t, remaining, 3)
	require.Equal(t, "other-tenant", remaining[0].ID)
	require.Equal(t, "other-user", remaining[1].ID)
	require.Equal(t, "unread", remaining[2].ID)
	require.NoError(t, svc.MarkRead(f.ctx, []string{"unread", "other-user"}))
	page, err := svc.List(f.ctx, 20, true, "")
	require.NoError(t, err)
	require.Empty(t, page.Items)
	require.EqualValues(t, 1, page.ReadCount)
	require.Zero(t, page.Unread)
}

const notificationTenant uint64 = 7

func newNotificationFixture(t *testing.T) *struct {
	db  *gorm.DB
	ctx context.Context
	now time.Time
} {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "notifications.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&types.Notification{}))
	return &struct {
		db  *gorm.DB
		ctx context.Context
		now time.Time
	}{db, types.WithCaller(context.Background(), types.Caller{TenantID: notificationTenant, UserID: "u"}), time.Now().UTC()}
}
