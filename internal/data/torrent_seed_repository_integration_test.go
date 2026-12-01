package data

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// Integration test of the seeding storage (migration 129) against PostgreSQL
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable database, see importTestDB): settings
// singleton and its checks, policies (default row, unique host, the default cannot be
// deleted), states upsert and cascade, log listing and bounds, snapshots upsert and purge,
// RSS follows.
func TestTorrentSeedRepositoryIntegration(t *testing.T) {
	db := importTestDB(t)
	repo := NewTorrentSeedRepository(db)
	follows := NewTorrentRSSFollowRepository(db)
	suffix := uuid.NewString()[:8]
	hostA, hostB := "a-"+suffix+".example", "b-"+suffix+".example"
	t.Cleanup(func() {
		db.Exec(`DELETE FROM torrent_seeding_policies WHERE tracker_host LIKE ?`, "%"+suffix+"%")
		db.Exec(`DELETE FROM torrent_tracker_snapshots WHERE tracker_host LIKE ?`, "%"+suffix+"%")
		db.Exec(`DELETE FROM torrent_seeding_log WHERE tracker_host LIKE ?`, "%"+suffix+"%")
		db.Exec(`DELETE FROM torrents WHERE torrent_id LIKE ?`, "%"+suffix)
		_ = repo.SaveSettings(&TorrentSeedingSettings{IntervalSeconds: 300, MaxActive: 180, MinActiveMinutes: 60, MaxChangesPerRun: 50,
			ManagedTag: "goonhub:seeding", TrackerCheckMinutes: 15, SnapshotRetentionDays: 365, LogRetentionDays: 30})
	})

	// settings: the row of the migration (off), a save, the checks
	set, err := repo.GetSettings()
	if err != nil || set == nil || set.Enabled || set.MaxActive != 180 || set.ManagedTag != "goonhub:seeding" || set.IntervalSeconds != 300 {
		t.Fatalf("settings %+v, %v", set, err)
	}
	set.Enabled, set.MaxActive = true, 150
	if err := repo.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.GetSettings(); !got.Enabled || got.MaxActive != 150 {
		t.Fatalf("saved settings %+v", got)
	}
	bad := *set
	bad.ManagedTag = "a,b"
	if err := repo.SaveSettings(&bad); err == nil {
		t.Fatal("a tag with a comma was accepted")
	}

	// policies: the default row exists; one per host; the default cannot be deleted
	policies, err := repo.ListPolicies()
	if err != nil || len(policies) == 0 || policies[0].TrackerHost != "" || policies[0].MinSeedingMinutes != 4320 ||
		len(policies[0].PriorityOrder) != 4 || policies[0].PriorityOrder[0] != "hnr" {
		t.Fatalf("policies %+v, %v", policies, err)
	}
	def := policies[0]
	limit := 10080
	pa := TorrentSeedingPolicy{TrackerHost: hostA, Enabled: true, MinSeedingMinutes: 4320, TargetRatio: 1.5, MaxSeedingMinutes: &limit,
		MaxActive: 100, PriorityOrder: []string{"ratio"}, ExcludeTags: []string{"keep"}}
	if err := repo.CreatePolicy(&pa); err != nil || pa.ID == 0 {
		t.Fatalf("create %+v, %v", pa, err)
	}
	if err := repo.CreatePolicy(&TorrentSeedingPolicy{TrackerHost: hostA}); err == nil {
		t.Fatal("duplicate host accepted")
	}
	tooLow := 5
	if err := repo.CreatePolicy(&TorrentSeedingPolicy{TrackerHost: hostB, MinSeedingMinutes: 60, MaxSeedingMinutes: &tooLow}); err == nil {
		t.Fatal("max below min accepted")
	}
	pa.TargetRatio, pa.ExcludeCategories = 2, []string{"x"}
	if err := repo.UpdatePolicy(&pa); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetPolicy(pa.ID)
	if err != nil || got.TargetRatio != 2 || got.ExcludeCategories[0] != "x" || *got.MaxSeedingMinutes != 10080 || got.ExcludeTags[0] != "keep" {
		t.Fatalf("policy %+v, %v", got, err)
	}
	if err := repo.DeletePolicy(def.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetPolicy(def.ID); err != nil {
		t.Fatal("the default policy was deleted")
	}
	if err := repo.DeletePolicy(pa.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetPolicy(pa.ID); err == nil {
		t.Fatal("policy not deleted")
	}

	// states: upsert, update, cascade with the torrent
	torrentRepo := NewTorrentRepository(db)
	ids, err := torrentRepo.UpsertSyncStates([]TorrentSyncState{{TorrentID: "seed0000000000000000000000000000" + suffix, Name: "S", State: "stoppedUP", Progress: 1}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tid := ids["seed0000000000000000000000000000"+suffix]
	now := time.Now().Truncate(time.Second)
	if err := repo.SaveStates([]TorrentSeedingState{{TorrentID: tid, Pinned: true, LastAction: SeedActionStart, LastActionAt: &now}}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveStates([]TorrentSeedingState{{TorrentID: tid, Override: SeedOverrideStopped, OverrideAt: &now, LastAction: SeedActionStart, LastActionAt: &now}}); err != nil {
		t.Fatal(err)
	}
	st, err := repo.GetState(tid)
	if err != nil || st == nil || st.Pinned || st.Override != SeedOverrideStopped || st.LastAction != SeedActionStart || !st.LastActionAt.Equal(now) {
		t.Fatalf("state %+v, %v", st, err)
	}
	if err := repo.SaveStates([]TorrentSeedingState{{TorrentID: tid, Override: "bogus"}}); err == nil {
		t.Fatal("unknown override accepted")
	}
	if none, _ := repo.GetState(tid + 100000); none != nil {
		t.Fatal("unexpected state")
	}

	// log: listing per torrent, bounded
	var entries []TorrentSeedingLogEntry
	for i := 0; i < 5; i++ {
		entries = append(entries, TorrentSeedingLogEntry{TorrentID: &tid, TorrentName: "S", TrackerHost: hostA, Action: SeedLogStart,
			Reason: "selected_hnr", CreatedAt: now.Add(time.Duration(i) * time.Second)})
	}
	entries = append(entries, TorrentSeedingLogEntry{TorrentName: "old", TrackerHost: hostA, Action: SeedLogStop, CreatedAt: now.AddDate(0, 0, -40)})
	if err := repo.AddLog(entries); err != nil {
		t.Fatal(err)
	}
	list, total, err := repo.ListLog(&tid, 3, 0)
	if err != nil || total != 5 || len(list) != 3 || !list[0].CreatedAt.After(list[1].CreatedAt) {
		t.Fatalf("log %+v %d, %v", list, total, err)
	}
	if _, err := repo.PurgeLog(now.AddDate(0, 0, -30), 0); err != nil {
		t.Fatal(err)
	}
	var old int64
	db.Model(&TorrentSeedingLogEntry{}).Where("tracker_host = ? AND torrent_name = 'old'", hostA).Count(&old)
	if old != 0 {
		t.Fatal("old log entry not purged")
	}
	if _, err := repo.PurgeLog(now.AddDate(0, 0, -30), 2); err != nil {
		t.Fatal(err)
	}
	var left int64
	db.Model(&TorrentSeedingLogEntry{}).Count(&left)
	if left != 2 {
		t.Fatalf("log rows after the bound: %d", left)
	}

	// cascade: the state follows the torrent row
	db.Exec(`DELETE FROM torrents WHERE id = ?`, tid)
	if st, _ := repo.GetState(tid); st != nil {
		t.Fatal("state not deleted with its torrent")
	}

	// snapshots: upsert of the day, listing, purge
	day := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	if err := repo.UpsertSnapshots([]TorrentTrackerSnapshot{{Day: day, TrackerHost: hostA, Torrents: 3, Uploaded: 10, Downloaded: 5},
		{Day: day.AddDate(0, 0, -400), TrackerHost: hostA, Torrents: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertSnapshots([]TorrentTrackerSnapshot{{Day: day, TrackerHost: hostA, Torrents: 4, Uploaded: 20, Downloaded: 5, Seeding: 2, HnrRisk: 1}}); err != nil {
		t.Fatal(err)
	}
	snaps, err := repo.ListSnapshots(day.AddDate(0, 0, -1))
	var mine []TorrentTrackerSnapshot
	for _, s := range snaps {
		if s.TrackerHost == hostA {
			mine = append(mine, s)
		}
	}
	if err != nil || len(mine) != 1 || mine[0].Torrents != 4 || mine[0].Uploaded != 20 || mine[0].HnrRisk != 1 || mine[0].Day.Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("snapshots %+v, %v", mine, err)
	}
	if n, err := repo.PurgeSnapshots(day.AddDate(0, 0, -365)); err != nil || n < 1 {
		t.Fatalf("purge %d, %v", n, err)
	}

	// follows: one per actor, unique rule names, sync update, cascade with the actor
	actor := &Actor{Name: "Follow " + suffix, Aliases: []string{"Alias " + suffix}}
	if err := db.Create(actor).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(actor) })
	f := TorrentRSSFollow{ActorID: actor.ID, RuleName: "GoonHub follow: " + suffix, SyncedNames: []string{"Follow " + suffix}}
	if err := follows.Create(&f); err != nil || f.ID == 0 {
		t.Fatalf("follow %+v, %v", f, err)
	}
	if err := follows.Create(&TorrentRSSFollow{ActorID: actor.ID, RuleName: "other " + suffix}); err == nil {
		t.Fatal("second follow of the actor accepted")
	}
	f.SyncedNames, f.SyncedAt, f.SyncError = []string{"A", "B"}, &now, "oops"
	if err := follows.UpdateSync(&f); err != nil {
		t.Fatal(err)
	}
	gf, err := follows.GetByActor(actor.ID)
	if err != nil || gf == nil || len(gf.SyncedNames) != 2 || gf.SyncError != "oops" {
		t.Fatalf("follow %+v, %v", gf, err)
	}
	if none, _ := follows.GetByActor(actor.ID + 100000); none != nil {
		t.Fatal("unexpected follow")
	}
	db.Unscoped().Delete(actor)
	if _, err := follows.GetByID(f.ID); err == nil {
		t.Fatal("follow not deleted with its actor")
	}
}
