package data

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Integration test of the invites against PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a
// disposable database, see importTestDB): create, list, redeem with the role and overrides,
// states refused under lock, taken username, concurrent redemptions of the last uses (no
// over-use), revoke, delete (the accounts keep who invited them).
func TestInviteRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	ctx := context.Background()
	repo := NewInviteRepository(db)
	suffix := uuid.NewString()[:8]

	inviter := User{Username: "inv-owner-" + suffix, Password: "x", Role: "user"}
	if err := db.Create(&inviter).Error; err != nil {
		t.Fatalf("create inviter: %v", err)
	}
	var created []uint
	t.Cleanup(func() {
		ids := append([]uint{inviter.ID}, created...)
		if err := db.Exec(`DELETE FROM users WHERE id IN ?`, ids).Error; err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	now := time.Now().UTC().Truncate(time.Second)
	role := "user"
	three := 3
	later := now.Add(time.Hour)
	inv := &Invite{
		CodeHash:    "hash-" + suffix,
		CodePrefix:  "abcdef",
		CreatedBy:   inviter.ID,
		Role:        &role,
		Permissions: InvitePermissions{{Permission: "scenes:view", Effect: PermissionEffectDeny}, {Permission: "unknown:perm", Effect: PermissionEffectAllow}},
		MaxUses:     &three,
		ExpiresAt:   &later,
		AutoFriend:  false,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := repo.Create(ctx, inv); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetByCodeHash(ctx, "hash-"+suffix)
	if err != nil || got.ID != inv.ID || got.AutoFriend || len(got.Permissions) != 2 || *got.MaxUses != 3 {
		t.Fatalf("get by hash: %+v, %v", got, err)
	}
	if _, err := repo.GetByCodeHash(ctx, "nope-"+suffix); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("unknown hash: %v", err)
	}
	if n, err := repo.CountActiveByCreator(ctx, inviter.ID, now); err != nil || n != 1 {
		t.Fatalf("active = %d, %v", n, err)
	}

	// a taken username consumes nothing
	if _, _, err := repo.Redeem(ctx, RedeemInviteInput{InviteID: inv.ID, Username: inviter.Username, PasswordHash: "h", Now: now}); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("taken username: %v", err)
	}

	// 10 concurrent sign-ups on the 3 uses: exactly 3 accounts
	const attempts = 10
	var wg sync.WaitGroup
	var mu sync.Mutex
	results := map[string]int{}
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			u, _, err := repo.Redeem(ctx, RedeemInviteInput{InviteID: inv.ID, Username: fmt.Sprintf("inv-%s-%d", suffix, i), PasswordHash: "h", Now: now})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				results["ok"]++
				created = append(created, u.ID)
			case errors.Is(err, ErrInviteUsedUp):
				results["used_up"]++
			default:
				results[err.Error()]++
			}
		}(i)
	}
	wg.Wait()
	if results["ok"] != 3 || results["used_up"] != attempts-3 {
		t.Fatalf("concurrent redemptions = %+v", results)
	}
	got, _ = repo.GetByID(ctx, inv.ID)
	if got.Uses != 3 {
		t.Fatalf("uses = %d", got.Uses)
	}
	if n, _ := repo.CountActiveByCreator(ctx, inviter.ID, now); n != 0 {
		t.Fatalf("a used up invite is still active (%d)", n)
	}

	// the accounts have the role, the known overrides and their redemption
	var newUser User
	if err := db.First(&newUser, created[0]).Error; err != nil || newUser.Role != "user" {
		t.Fatalf("new user: %+v, %v", newUser, err)
	}
	var overrides []UserPermissionOverride
	if err := db.Where("user_id = ?", created[0]).Find(&overrides).Error; err != nil || len(overrides) != 1 || overrides[0].Effect != PermissionEffectDeny {
		t.Fatalf("overrides = %+v, %v", overrides, err)
	}
	accounts, err := repo.ListAccounts(ctx, []uint{inv.ID})
	if err != nil || len(accounts) != 3 {
		t.Fatalf("accounts = %+v, %v", accounts, err)
	}
	by, err := repo.InvitedBy(ctx, []uint{created[0], inviter.ID})
	if err != nil || len(by) != 1 || by[0].InviterUsername != inviter.Username || by[0].InviteID == nil || *by[0].InviteID != inv.ID {
		t.Fatalf("invited by = %+v, %v", by, err)
	}

	rows, total, err := repo.List(ctx, InviteListFilter{CreatedBy: &inviter.ID, Page: 1, Limit: 10})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].CreatorUsername != inviter.Username || rows[0].Uses != 3 {
		t.Fatalf("list = %+v (%d), %v", rows, total, err)
	}

	// the database refuses an over-use even outside Redeem
	if err := db.Exec(`UPDATE invites SET uses = uses + 1 WHERE id = ?`, inv.ID).Error; err == nil {
		t.Fatal("uses above max_uses accepted")
	}

	// expired and revoked invites are refused under lock
	past := now.Add(-time.Minute)
	expired := &Invite{CodeHash: "hash2-" + suffix, CodePrefix: "x", CreatedBy: inviter.ID, Role: &role, ExpiresAt: &past, CreatedAt: now, UpdatedAt: now}
	if err := repo.Create(ctx, expired); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.Redeem(ctx, RedeemInviteInput{InviteID: expired.ID, Username: "inv-exp-" + suffix, PasswordHash: "h", Now: now}); !errors.Is(err, ErrInviteExpired) {
		t.Fatalf("expired: %v", err)
	}
	unlimited := &Invite{CodeHash: "hash3-" + suffix, CodePrefix: "y", CreatedBy: inviter.ID, Role: &role, CreatedAt: now, UpdatedAt: now}
	if err := repo.Create(ctx, unlimited); err != nil {
		t.Fatal(err)
	}
	if ok, err := repo.Revoke(ctx, unlimited.ID, inviter.ID, now); err != nil || !ok {
		t.Fatalf("revoke: %v, %v", ok, err)
	}
	if ok, _ := repo.Revoke(ctx, unlimited.ID, inviter.ID, now); ok {
		t.Fatal("revoked twice")
	}
	if _, _, err := repo.Redeem(ctx, RedeemInviteInput{InviteID: unlimited.ID, Username: "inv-rev-" + suffix, PasswordHash: "h", Now: now}); !errors.Is(err, ErrInviteRevoked) {
		t.Fatalf("revoked: %v", err)
	}
	if _, _, err := repo.Redeem(ctx, RedeemInviteInput{InviteID: 0, Username: "inv-none-" + suffix, PasswordHash: "h", Now: now}); !errors.Is(err, ErrInviteNotFound) {
		t.Fatalf("unknown invite: %v", err)
	}

	taken, err := repo.UsernameTaken(ctx, inviter.Username)
	if err != nil || !taken {
		t.Fatalf("username taken: %v, %v", taken, err)
	}
	card, err := repo.UserCard(ctx, inviter.ID)
	if err != nil || card.Username != inviter.Username {
		t.Fatalf("card = %+v, %v", card, err)
	}

	// deleting the invite keeps who invited the accounts
	if ok, err := repo.Delete(ctx, inv.ID); err != nil || !ok {
		t.Fatalf("delete: %v, %v", ok, err)
	}
	by, err = repo.InvitedBy(ctx, []uint{created[0]})
	if err != nil || len(by) != 1 || by[0].InviteID != nil || by[0].InviterID == nil || *by[0].InviterID != inviter.ID {
		t.Fatalf("invited by after delete = %+v, %v", by, err)
	}
}
