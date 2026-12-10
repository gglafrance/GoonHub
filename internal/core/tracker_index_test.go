package core

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/trackers"
	"goonhub/internal/mocks"
	"goonhub/internal/searchquery"

	"go.uber.org/mock/gomock"
)

func TestBuildTextConditions(t *testing.T) {
	q := searchquery.Parse(`blue cody -bareback tag:muscle title:"hard rock"`, searchquery.ModeSmart)
	conds, rank, rankArgs := buildTextConditions(q, searchquery.ModeSmart)
	if len(conds) != 5 {
		t.Fatalf("conditions = %d: %+v", len(conds), conds)
	}
	if !strings.Contains(conds[0].SQL, "to_tsquery('simple', ?)") || !strings.Contains(conds[0].SQL, "<% lower(t.title)") ||
		conds[0].Args[0] != "'blue':*" || conds[0].Args[1] != "blue" {
		t.Fatalf("smart word = %+v", conds[0])
	}
	if !strings.HasPrefix(conds[2].SQL, "NOT ") {
		t.Fatalf("exclusion = %+v", conds[2])
	}
	if !strings.Contains(conds[3].SQL, "unnest(t.tags)") || conds[3].Args[0] != "muscle%" {
		t.Fatalf("tag = %+v", conds[3])
	}
	if conds[4].SQL != "lower(t.title) LIKE ?" || conds[4].Args[0] != "%hard rock%" {
		t.Fatalf("quoted title = %+v", conds[4])
	}
	if rank == "" || rankArgs[0] != "'blue':* | 'cody':* | 'hard':* | 'rock':*" {
		t.Fatalf("rank = %q %v", rank, rankArgs)
	}

	words := searchquery.Parse("sean cody", searchquery.ModeWords)
	wc, _, _ := buildTextConditions(words, searchquery.ModeWords)
	if wc[0].Args[0] != "'sean'" {
		t.Fatalf("words = %+v", wc)
	}
	exact := searchquery.Parse("[MEN] 50%", searchquery.ModeExact)
	ec, _, _ := buildTextConditions(exact, searchquery.ModeExact)
	if len(ec) != 1 || ec[0].Args[0] != `%[men] 50\%%` {
		t.Fatalf("exact = %+v", ec)
	}
	// symbols only in smart mode: literal search, no empty tsquery
	sym := searchquery.Parse("!!!", searchquery.ModeSmart)
	sc, rank2, _ := buildTextConditions(sym, searchquery.ModeSmart)
	if len(sc) != 1 || strings.Contains(sc[0].SQL, "tsquery") || rank2 != "" {
		t.Fatalf("symbols = %+v %q", sc, rank2)
	}
}

func TestExclusionMatching(t *testing.T) {
	acc := uint(7)
	rules := []data.TrackerExclusion{
		{Field: data.TrackerExcludeTag, Value: "scat"},
		{Field: data.TrackerExcludeCategory, Value: "trans", AccountID: &acc},
		{Field: data.TrackerExcludeKeyword, Value: "onlyfans"},
		{Field: data.TrackerExcludeUploader, Value: "spammer"},
	}
	cases := []struct {
		t       trackers.Torrent
		account uint
		want    bool
	}{
		{trackers.Torrent{Tags: []string{"Scat"}}, 1, true},
		{trackers.Torrent{CategoryName: "Trans"}, 7, true},
		{trackers.Torrent{CategoryName: "Trans"}, 8, false},
		{trackers.Torrent{Subcategories: []string{"trans"}}, 7, true},
		{trackers.Torrent{Title: "OnlyFans - someone"}, 2, true},
		{trackers.Torrent{Uploader: "Spammer"}, 2, true},
		{trackers.Torrent{Title: "Clean", Tags: []string{"anal"}}, 7, false},
	}
	for i, c := range cases {
		if got := excludedForAccount(rules, c.account, c.t); got != c.want {
			t.Errorf("case %d: excluded = %v, want %v", i, got, c.want)
		}
	}
}

func TestLiveFilter(t *testing.T) {
	added := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tor := trackers.Torrent{Size: 1 << 30, Seeders: 3, CategoryName: "Hunks", Tags: []string{"bareback"}, TagsKnown: true, AddedAt: added}
	after := added.Add(time.Hour)
	cases := []struct {
		req  TrackerSearchRequest
		want bool
	}{
		{TrackerSearchRequest{}, true},
		{TrackerSearchRequest{SizeMin: 2 << 30}, false},
		{TrackerSearchRequest{MinSeeders: 5}, false},
		{TrackerSearchRequest{Freeleech: true}, false},
		{TrackerSearchRequest{Categories: []string{"hunks"}}, true},
		{TrackerSearchRequest{Categories: []string{"twinks"}}, false},
		{TrackerSearchRequest{TagsNone: []string{"Bareback"}}, false},
		{TrackerSearchRequest{TagsAll: []string{"bareback"}}, true},
		{TrackerSearchRequest{TagsAll: []string{"solo"}}, false},
		{TrackerSearchRequest{AddedAfter: &after}, false},
	}
	for i, c := range cases {
		if got := liveFilter(c.req, tor); got != c.want {
			t.Errorf("case %d: %v, want %v", i, got, c.want)
		}
	}
}

func TestClientMatcher(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockTorrentRepository(ctrl)
	repo.EXPECT().List(false).Return([]data.Torrent{
		{ID: 1, Name: "Big Blue - Hard As Rock - 720p.mp4", TotalSize: 1612924116, TrackerHost: "tracker.gaytor.rent"},
		{ID: 2, Name: "Other", TotalSize: 5, TrackerHost: "tracker.gaytor.rent", Comment: "https://www.gaytor.rent/details.php?id=AbCdEf123"},
		{ID: 3, Name: "Big Blue - Hard As Rock - 720p.mp4", TotalSize: 1612924116, TrackerHost: "tracker.gay-torrents.net"},
	}, nil).Times(1)
	m := newTrackerClientMatcher(repo, time.Minute)
	byName := &TrackerTorrentView{ExternalID: "zzz", Title: "Big Blue - Hard As Rock - 720p", Size: 1610612736,
		DetailsURL: "https://www.gaytor.rent/details.php?id=zzz"}
	if got := m.match(byName); got == nil || got.ID != 1 || got.Method != "name_size" {
		t.Fatalf("name+size = %+v", got)
	}
	byID := &TrackerTorrentView{ExternalID: "AbCdEf123", Title: "whatever", DetailsURL: "https://www.gaytor.rent/details.php?id=AbCdEf123"}
	if got := m.match(byID); got == nil || got.ID != 2 || got.Method != "id" {
		t.Fatalf("id = %+v", got)
	}
	exactMiss := &TrackerTorrentView{Title: "Big Blue - Hard As Rock - 720p", Size: 1612924117, SizeExact: true,
		DetailsURL: "https://www.gaytor.rent/details.php?id=q"}
	if got := m.match(exactMiss); got != nil {
		t.Fatalf("exact size mismatch matched %+v", got)
	}
	otherTracker := &TrackerTorrentView{Title: "Big Blue - Hard As Rock - 720p", Size: 1612924116, SizeExact: true,
		DetailsURL: "https://www.gay-torrents.net/torrentdetails.php?torrentid=x"}
	if got := m.match(otherTracker); got == nil || got.ID != 3 {
		t.Fatalf("other tracker = %+v", got)
	}
}

func TestImageSignature(t *testing.T) {
	s := NewTrackerIndexService(nil, nil, nil, nil, nil)
	u := s.ImageURL("gaytor", "https://www.gaytor.rent/ti/1.jpg")
	if !strings.HasPrefix(u, "/api/v1/torrents/indexer/image?tr=gaytor&u=") {
		t.Fatalf("url = %s", u)
	}
	sig := s.imageSig("gaytor", "https://www.gaytor.rent/ti/1.jpg")
	if s.imageSig("gaytor", "https://www.gaytor.rent/logout.php") == sig || s.imageSig("other", "https://www.gaytor.rent/ti/1.jpg") == sig {
		t.Fatal("signature does not depend on the address and the tracker")
	}
	if _, _, err := s.Image(context.Background(), "gaytor", "aHR0cHM6Ly93d3cuZ2F5dG9yLnJlbnQvbG9nb3V0LnBocA", sig); err == nil {
		t.Fatal("a forged address was accepted")
	}
}

// fakeDriver serves a fixed catalogue of n torrents (newest first, pages of 3).
type fakeDriver struct {
	n       int
	details int
	query   string
	// missing is a torrent the tracker deleted (Details answers ErrNotFound)
	missing string
}

func (f *fakeDriver) Info() trackers.DriverInfo {
	return trackers.DriverInfo{ID: "fake", Name: "fake.test", BaseURL: "https://fake.test", Auth: []trackers.AuthKind{trackers.AuthCookie},
		Categories: []trackers.Category{{ID: "1", Name: "Hunks"}}, ImageHosts: []string{"fake.test"}}
}
func (f *fakeDriver) Login(context.Context, *trackers.Session) error { return nil }
func (f *fakeDriver) Verify(context.Context, *trackers.Session) (*trackers.AccountStatus, error) {
	return &trackers.AccountStatus{Username: "me"}, nil
}
func (f *fakeDriver) torrent(i int) trackers.Torrent {
	t := trackers.Torrent{ExternalID: fmt.Sprintf("t%03d", i), Title: fmt.Sprintf("Studio %d - Scene number %d", i%3, i),
		Category: "1", CategoryName: "Hunks", Size: int64(i+1) << 20, Seeders: i % 4, AddedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Hour),
		Description: "a description of scene " + fmt.Sprint(i), Images: []trackers.Image{{Thumb: "https://fake.test/t.jpg", Full: "https://fake.test/f.jpg"}}}
	if i == 4 {
		t.Title = "Blue Boys - Hard As Rock"
		t.Subcategories = []string{"Bareback"}
	}
	if i == 9 {
		// more than 2^31 bytes: every size goes through the SQL as a bigint
		t.Size = 3 << 30
	}
	return t
}
func (f *fakeDriver) List(_ context.Context, _ *trackers.Session, req trackers.ListRequest) (*trackers.Page, error) {
	f.query = req.Query
	start := 0
	if req.Cursor != "" {
		fmt.Sscanf(req.Cursor, "%d", &start)
	}
	page := &trackers.Page{Total: f.n}
	for i := start; i < start+3 && i < f.n; i++ {
		page.Torrents = append(page.Torrents, f.torrent(f.n-1-i))
	}
	if start+3 < f.n {
		page.HasMore, page.Next = true, fmt.Sprint(start+3)
	}
	return page, nil
}
func (f *fakeDriver) Details(_ context.Context, _ *trackers.Session, id string) (*trackers.Details, error) {
	f.details++
	if id == f.missing {
		return nil, trackers.ErrNotFound
	}
	var i int
	fmt.Sscanf(id, "t%d", &i)
	d := &trackers.Details{Torrent: f.torrent(i)}
	d.Tags, d.TagsKnown = []string{"muscle", fmt.Sprintf("tag%d", i%2)}, true
	if i == 4 {
		d.Tags = append(d.Tags, "bareback")
	}
	d.Size, d.SizeExact = d.Size+7, true
	return d, nil
}
func (f *fakeDriver) Files(context.Context, *trackers.Session, string) ([]trackers.File, error) {
	return []trackers.File{{Path: "a.mp4", Size: 10}}, nil
}
func (f *fakeDriver) Download(context.Context, *trackers.Session, string, string) ([]byte, string, error) {
	return nil, "", trackers.ErrQuota
}
func (f *fakeDriver) DetailsURL(id string) string { return "https://fake.test/details/" + id }
