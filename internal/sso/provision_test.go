package sso

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/EsenWang/rag-knowledge-base/internal/types"
	"github.com/EsenWang/rag-knowledge-base/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type provisioningUsers struct {
	interfaces.UserService
	db   *gorm.DB
	user *types.User
}

func (u *provisioningUsers) GetUserByEmail(context.Context, string) (*types.User, error) {
	return nil, gorm.ErrRecordNotFound
}

func (u *provisioningUsers) GetUserByUsername(context.Context, string) (*types.User, error) {
	return nil, gorm.ErrRecordNotFound
}

func (u *provisioningUsers) GetUserByID(context.Context, string) (*types.User, error) {
	return u.user, nil
}

func (u *provisioningUsers) Register(_ context.Context, req *types.RegisterRequest) (*types.User, error) {
	if req.TenantProvisioning != types.TenantProvisioningCreatePersonal {
		return nil, gorm.ErrInvalidData
	}
	u.user = &types.User{ID: "alice", Username: req.Username, TenantID: 1, IsActive: true}
	return u.user, u.db.Exec("INSERT INTO tenant_members(user_id, tenant_id, role) VALUES (?, ?, ?)", u.user.ID, u.user.TenantID, types.TenantRoleOwner).Error
}

func (u *provisioningUsers) UpdateUser(context.Context, *types.User) error { return nil }

func (u *provisioningUsers) GenerateTokens(context.Context, *types.User) (string, string, error) {
	return "", "", nil
}

func TestProvisionPreservesPersonalOwnerAndExistingRole(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.AutoMigrate(&bindingRow{}, &types.TenantMember{}); err != nil {
		t.Fatal(err)
	}
	users := &provisioningUsers{db: db}
	h := NewHandler(NewService(db, nil, users, nil, nil))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	cl := &claims{Username: "alice"}
	cl.Subject = "subject-1"
	for i, want := range []types.TenantRole{types.TenantRoleOwner, types.TenantRoleContributor} {
		if i == 1 {
			if err := db.Exec("UPDATE tenant_members SET role = ?", want).Error; err != nil {
				t.Fatal(err)
			}
		}
		result, err := h.provision(c, cl)
		if err != nil {
			t.Fatal(err)
		}
		var member types.TenantMember
		if err := db.First(&member).Error; err != nil {
			t.Fatal(err)
		}
		if member.Role != want || result.NewUser != (i == 0) || result.User.IsSystemAdmin {
			t.Fatalf("login %d: role=%s, new=%t, system admin=%t", i, member.Role, result.NewUser, result.User.IsSystemAdmin)
		}
	}
}
