package qbtfake_test

import (
	"context"
	"net/http"
	"testing"

	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/infrastructure/qbittorrent/qbtfake"
)

func client(fake *qbtfake.Server) *qbittorrent.HTTPClient {
	return qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: fake.URL(), Username: qbtfake.DefaultUsername, Password: qbtfake.DefaultPassword})
}

func TestMainDataCategoriesTagsAndNewTorrents(t *testing.T) {
	fake := qbtfake.New(t)
	c := client(fake)
	ctx := context.Background()
	fake.SetCategory("a", "/a")
	fake.SetCategory("b", "/b")
	if err := c.CreateTags(ctx, []string{"t1", "t2"}); err != nil {
		t.Fatal(err)
	}
	md, err := c.MainData(ctx, 0)
	if err != nil || !md.FullUpdate || len(md.Categories) != 2 || len(md.Tags) != 2 || md.Torrents == nil {
		t.Fatalf("full %+v %v", md, err)
	}

	fake.SetCategory("b", "/b2")
	if err := c.RemoveCategories(ctx, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteTags(ctx, []string{"t1"}); err != nil {
		t.Fatal(err)
	}
	if err := c.CreateTags(ctx, []string{"t3"}); err != nil {
		t.Fatal(err)
	}
	fake.AddTorrent(qbittorrent.TorrentInfo{Hash: "cc", Name: "new"}, nil, nil)

	md2, err := c.MainData(ctx, md.Rid)
	if err != nil || md2.FullUpdate {
		t.Fatalf("incremental %+v %v", md2, err)
	}
	if len(md2.Categories) != 1 || md2.Categories["b"].SavePath != "/b2" {
		t.Fatalf("categories %v", md2.Categories)
	}
	if len(md2.CategoriesRemoved) != 1 || md2.CategoriesRemoved[0] != "a" {
		t.Fatalf("categories removed %v", md2.CategoriesRemoved)
	}
	if len(md2.Tags) != 1 || md2.Tags[0] != "t3" || len(md2.TagsRemoved) != 1 || md2.TagsRemoved[0] != "t1" {
		t.Fatalf("tags %v removed %v", md2.Tags, md2.TagsRemoved)
	}
	// a new torrent comes with all its fields
	if _, ok := md2.Torrents["cc"]["name"]; !ok || len(md2.Torrents["cc"]) < 20 {
		t.Fatalf("new torrent %v", md2.Torrents["cc"])
	}
	if _, ok := md2.Torrents["cc"]["hash"]; ok {
		t.Fatal("hash field inside the torrent object")
	}

	// an older rid still answers relative to its own snapshot
	md3, err := c.MainData(ctx, md.Rid)
	if err != nil || md3.FullUpdate || len(md3.Torrents) != 1 {
		t.Fatalf("replay old rid %+v %v", md3, err)
	}
	// an unknown rid gets a full update
	md4, err := c.MainData(ctx, 9999)
	if err != nil || !md4.FullUpdate {
		t.Fatalf("unknown rid %+v %v", md4, err)
	}
}

func TestAuthAndFailNext(t *testing.T) {
	fake := qbtfake.New(t)
	resp, err := http.Post(fake.URL()+"/api/v2/app/version", "application/x-www-form-urlencoded", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("without session: %d", resp.StatusCode)
	}
	c := client(fake)
	fake.FailNext("torrents/tags", http.StatusInternalServerError)
	if _, err := c.Tags(context.Background()); err == nil {
		t.Fatal("FailNext ignored")
	}
	if _, err := c.Tags(context.Background()); err != nil {
		t.Fatalf("FailNext not consumed: %v", err)
	}
}

func TestFilterAndStates(t *testing.T) {
	fake := qbtfake.New(t, qbtfake.WithWebAPIVersion("2.9.3"))
	c := client(fake)
	ctx := context.Background()
	fake.AddTorrent(qbittorrent.TorrentInfo{Hash: "done", Progress: 1, State: qbittorrent.StateStalledUP, Tags: "x"}, nil, nil)
	fake.AddTorrent(qbittorrent.TorrentInfo{Hash: "half", Progress: 0.5, State: qbittorrent.StatePausedDL}, nil, nil)
	got, err := c.Torrents(ctx, qbittorrent.TorrentFilter{Filter: "completed"})
	if err != nil || len(got) != 1 || got[0].Hash != "done" {
		t.Fatalf("completed %v %v", got, err)
	}
	none := ""
	got, _ = c.Torrents(ctx, qbittorrent.TorrentFilter{Tag: &none})
	if len(got) != 1 || got[0].Hash != "half" {
		t.Fatalf("untagged %v", got)
	}
	if err := c.Stop(ctx, []string{"done"}); err != nil {
		t.Fatal(err)
	}
	if ti, _ := fake.Torrent("done"); ti.State != qbittorrent.StatePausedUP {
		t.Fatalf("state %s", ti.State)
	}
	got, _ = c.Torrents(ctx, qbittorrent.TorrentFilter{Filter: "stopped", Offset: 1})
	if len(got) != 1 {
		t.Fatalf("offset %v", got)
	}
}
