package handler

import (
	"fmt"
	"net/http"
	"testing"

	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type adminAPI struct {
	*apiFixture
	*apiRouter
	users *data.UserRepositoryImpl
	super *core.UserAccess
}

func newAdminAPI(t *testing.T) *adminAPI {
	f := newAPIFixture(t)
	log := zap.NewNop()
	users, roles := data.NewUserRepository(f.db), data.NewRoleRepository(f.db)
	rbac, err := core.NewRBACService(roles, data.NewPermissionRepository(f.db), users, log)
	if err != nil {
		t.Fatal(err)
	}
	h := NewAdminHandler(core.NewAdminService(users, roles, rbac, log), rbac, nil, nil)
	a := &adminAPI{apiFixture: f, users: users, apiRouter: newAPIRouter(func(g *gin.RouterGroup) {
		g.GET("/users", h.ListUsers)
		g.POST("/users", h.CreateUser)
		g.PUT("/users/:id/role", h.UpdateUserRole)
		g.PUT("/users/:id/share-markers", h.UpdateUserShareMarkers)
		g.PUT("/users/:id/password", h.ResetUserPassword)
		g.DELETE("/users/:id", h.DeleteUser)
	})}
	a.super = core.NewUserAccess(a.viewer(t, "super").UserID, "admin", true)
	return a
}

func TestAdminAPI_Accounts(t *testing.T) {
	a := newAdminAPI(t)
	name, password := a.prefix+"-new", "Correct1Horse"
	account := gin.H{"username": name, "password": password, "role": "user"}
	a.ok(t, a.super, http.StatusCreated, "POST", "/users", account)
	u, err := a.users.GetByUsername(name)
	if err != nil {
		t.Fatal(err)
	}
	path := func(suffix string) string { return fmt.Sprintf("/users/%d%s", u.ID, suffix) }
	stored := func() *data.User {
		t.Helper()
		got, err := a.users.GetByID(u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if u.Role != "user" || bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password)) != nil {
		t.Fatalf("account = %+v", u)
	}

	page := a.ok(t, a.super, 200, "GET", "/users?limit=100", nil)
	found := false
	list, _ := page.get("users").([]any)
	for i := range list {
		if page.id("users", i, "id") == u.ID {
			found = page.str("users", i, "username") == name && page.str("users", i, "role") == "user"
		}
		if _, leaked := list[i].(map[string]any)["password"]; leaked {
			t.Fatal("the password hashes are sent")
		}
	}
	if !found {
		t.Fatalf("the account is not listed: %s", page.raw)
	}
	a.ok(t, a.super, 200, "GET", "/users?page=-1&limit=1000", nil).want(t, map[string]any{"page": 1.0, "limit": 20.0})

	a.ok(t, a.super, 200, "PUT", path("/role"), gin.H{"role": "moderator"})
	a.ok(t, a.super, 200, "PUT", path("/share-markers"), gin.H{"share_markers": true})
	a.ok(t, a.super, 200, "PUT", path("/password"), gin.H{"new_password": "Another1Horse"})
	if got := stored(); got.Role != "moderator" || !got.ShareMarkers || bcrypt.CompareHashAndPassword([]byte(got.Password), []byte("Another1Horse")) != nil {
		t.Fatalf("changed account = %+v", got)
	}

	a.checkRefused(t, []refused{
		{"name taken", a.super, "POST", "/users", account, 400, "username already exists"},
		{"unknown role", a.super, "PUT", path("/role"), gin.H{"role": "nobody"}, 400, "invalid role: nobody"},
		{"user of the role", a.super, "PUT", "/users/x/role", gin.H{"role": "user"}, 400, "Invalid user ID"},
		{"unknown user", a.super, "PUT", "/users/999999999/role", gin.H{"role": "user"}, 404, "NOT_FOUND"},
		{"unknown user to delete", a.super, "DELETE", "/users/999999999", nil, 404, "NOT_FOUND"},
		{"password of an unknown user", a.super, "PUT", "/users/999999999/password", gin.H{"new_password": "Another1Horse"}, 404, "NOT_FOUND"},
		{"markers of an unknown user", a.super, "PUT", "/users/999999999/share-markers", gin.H{"share_markers": true}, 404, "NOT_FOUND"},
		{"markers without a value", a.super, "PUT", path("/share-markers"), gin.H{}, 400, "VALIDATION_ERROR"},
		{"oneself", a.super, "DELETE", fmt.Sprintf("/users/%d", a.super.UserID), nil, 400, "cannot delete your own account"},
	})
	for _, weak := range []string{"short1A", "alllowercase123", "NoDigitsInThisOne"} {
		if got := a.call(a.super, "POST", "/users", gin.H{"username": a.prefix + "-weak", "password": weak, "role": "user"}); got.code != 400 {
			t.Errorf("password %q accepted: %d %s", weak, got.code, got.raw)
		}
		if got := a.call(a.super, "PUT", path("/password"), gin.H{"new_password": weak}); got.code != 400 {
			t.Errorf("new password %q = %d %s", weak, got.code, got.raw)
		}
	}
	a.ok(t, a.super, 200, "DELETE", path(""), nil)
	if exists, err := a.users.Exists(name); err != nil || exists {
		t.Fatalf("the deleted account exists = %v, %v", exists, err)
	}
}

// A user who manages the accounts without being a superuser never gets more than they have.
func TestAdminAPI_Delegation(t *testing.T) {
	a := newAdminAPI(t)
	boss := &data.User{Username: a.prefix + "-boss", Password: "x", Role: "admin"}
	target := &data.User{Username: a.prefix + "-target", Password: "x", Role: "user"}
	a.create(t, boss)
	a.create(t, target)
	manager := a.viewer(t, "manager", core.PermUsersManage)
	path := func(u *data.User, suffix string) string { return fmt.Sprintf("/users/%d%s", u.ID, suffix) }
	password := gin.H{"new_password": "Another1Horse"}

	a.checkRefused(t, []refused{
		{"create an administrator", manager, "POST", "/users", gin.H{"username": a.prefix + "-x", "password": "Correct1Horse", "role": "admin"}, 403, "FORBIDDEN"},
		{"promote to administrator", manager, "PUT", path(target, "/role"), gin.H{"role": "admin"}, 403, "FORBIDDEN"},
		{"demote an administrator", manager, "PUT", path(boss, "/role"), gin.H{"role": "user"}, 403, "FORBIDDEN"},
		{"password of an administrator", manager, "PUT", path(boss, "/password"), password, 403, "FORBIDDEN"},
		{"delete an administrator", manager, "DELETE", path(boss, ""), nil, 403, "FORBIDDEN"},
	})
	if got, err := a.users.GetByID(boss.ID); err != nil || got.Role != "admin" || got.Password != "x" {
		t.Fatalf("administrator = %+v, %v", got, err)
	}
	if exists, _ := a.users.Exists(a.prefix + "-x"); exists {
		t.Fatal("the refused account was created")
	}
}
