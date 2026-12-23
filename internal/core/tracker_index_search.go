package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/trackers"
	"goonhub/internal/searchquery"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// TrackerSearchRequest is GET /torrents/indexer/search.
type TrackerSearchRequest struct {
	// UserID marks the torrents of the user's wishlist
	UserID uint
	Query  string
	Mode   string
	// Trackers limits the search (empty: every enabled account)
	Trackers []string
	// Source "live" asks every tracker live, even those with an index
	Source       string
	Categories   []string
	TagsAll      []string
	TagsNone     []string
	SizeMin      int64
	SizeMax      int64
	AddedAfter   *time.Time
	AddedBefore  *time.Time
	MinSeeders   int
	Freeleech    bool
	HideDead     bool
	ShowExcluded bool
	Sort         string
	Desc         bool
	Page         int
	PerPage      int
	// LiveCursors are the "more" cursors of the live sections, by tracker
	LiveCursors map[string]string
}

// TrackerImageView is a picture through the image proxy.
type TrackerImageView struct {
	Thumb string `json:"thumb,omitempty"`
	Full  string `json:"full,omitempty"`
}

// TrackerClientMatch tells that a torrent is (probably) already in qBittorrent, with its live
// progress (0-1) and state (the search page follows them with the torrent:updated events).
type TrackerClientMatch struct {
	ID        uint   `json:"id"`
	TorrentID string `json:"torrent_id"`
	Name      string `json:"name"`
	// Method: "id" (the .torrent comment holds the tracker id), "name_size"
	Method   string  `json:"method"`
	Progress float64 `json:"progress"`
	State    string  `json:"state"`
	DLSpeed  int64   `json:"dlspeed"`
}

// TrackerTorrentView is a torrent of the index or of a live search.
type TrackerTorrentView struct {
	Key           string              `json:"key"`
	Tracker       string              `json:"tracker"`
	TrackerName   string              `json:"tracker_name"`
	ExternalID    string              `json:"external_id"`
	Title         string              `json:"title"`
	Category      string              `json:"category"`
	CategoryName  string              `json:"category_name"`
	Subcategories []string            `json:"subcategories"`
	Tags          []string            `json:"tags"`
	TagsKnown     bool                `json:"tags_known"`
	Description   string              `json:"description"`
	Size          int64               `json:"size"`
	SizeExact     bool                `json:"size_exact"`
	FileCount     int                 `json:"file_count"`
	Seeders       int                 `json:"seeders"`
	Leechers      int                 `json:"leechers"`
	Snatched      int                 `json:"snatched"`
	Uploader      string              `json:"uploader,omitempty"`
	AddedAt       *time.Time          `json:"added_at"`
	Freeleech     bool                `json:"freeleech"`
	Images        []TrackerImageView  `json:"images"`
	Extra         map[string]string   `json:"extra,omitempty"`
	DetailsURL    string              `json:"details_url"`
	Source        string              `json:"source"`
	HasDetails    bool                `json:"has_details"`
	InClient      *TrackerClientMatch `json:"in_client,omitempty"`
	// Wishlisted: in the wishlist of the user asking (WishlistID: the item)
	Wishlisted bool `json:"wishlisted"`
	WishlistID uint `json:"wishlist_id,omitempty"`
}

// TrackerTorrentDetailView adds the full description and the files.
type TrackerTorrentDetailView struct {
	TrackerTorrentView
	Files            []data.TrackerFile `json:"files,omitempty"`
	FilesKnown       bool               `json:"files_known"`
	DetailsFetchedAt *time.Time         `json:"details_fetched_at,omitempty"`
	FirstSeenAt      *time.Time         `json:"first_seen_at,omitempty"`
	LastSeenAt       *time.Time         `json:"last_seen_at,omitempty"`
}

// TrackerSearchAccount describes how an account was searched.
type TrackerSearchAccount struct {
	Tracker string `json:"tracker"`
	Name    string `json:"name"`
	// Mode: index or live
	Mode string `json:"mode"`
	// Complete: the whole list is indexed (false while the first full read runs)
	Complete bool  `json:"complete"`
	Indexed  int64 `json:"indexed"`
	Remote   int   `json:"remote"`
}

// TrackerIndexSection is the part of the results from the local index.
type TrackerIndexSection struct {
	Items   []TrackerTorrentView `json:"items"`
	Total   int                  `json:"total"`
	Capped  bool                 `json:"capped"`
	Page    int                  `json:"page"`
	PerPage int                  `json:"per_page"`
}

// TrackerLiveSection is the result of a live search of one tracker.
type TrackerLiveSection struct {
	Tracker string               `json:"tracker"`
	Items   []TrackerTorrentView `json:"items"`
	Total   int                  `json:"total"`
	Next    string               `json:"next,omitempty"`
	Error   string               `json:"error,omitempty"`
	Code    string               `json:"code,omitempty"`
	// Filtered is the number of results the exclusions and filters hid
	Filtered int `json:"filtered"`
}

// TrackerSearchResponse is the answer of a search.
type TrackerSearchResponse struct {
	Accounts []TrackerSearchAccount `json:"accounts"`
	Index    *TrackerIndexSection   `json:"index,omitempty"`
	Live     []TrackerLiveSection   `json:"live"`
	Sort     string                 `json:"sort"`
	// Text is the parsed query (what was understood)
	Text *TextQueryView `json:"text_query,omitempty"`
}

// --- text query ---

var tokenSplitRe = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func textTokens(s string) []string {
	var out []string
	for _, t := range tokenSplitRe.Split(strings.ToLower(s), -1) {
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func likeContains(s string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(s)) + "%"
}

func tsAnd(tokens []string, prefix bool) string {
	parts := make([]string, len(tokens))
	for i, t := range tokens {
		parts[i] = "'" + t + "'"
		if prefix {
			parts[i] += ":*"
		}
	}
	return strings.Join(parts, " & ")
}

// termCondition is the SQL of one term of the query.
func termCondition(term searchquery.Term, mode searchquery.Mode) (string, []any) {
	text := strings.TrimSpace(term.Text)
	toks := textTokens(text)
	lowerText := strings.ToLower(text)
	exactAny := func() (string, []any) {
		return "(lower(t.title) LIKE ? OR t.meta_text LIKE ?)", []any{likeContains(text), likeContains(text)}
	}
	switch term.Field {
	case searchquery.FieldTitle:
		switch {
		case mode == searchquery.ModeExact || term.Quoted || len(toks) == 0:
			return "lower(t.title) LIKE ?", []any{likeContains(text)}
		case mode == searchquery.ModeWords:
			conds := make([]string, len(toks))
			args := make([]any, len(toks))
			for i, tok := range toks {
				conds[i] = "lower(t.title) ~ ?"
				args[i] = `\m` + regexp.QuoteMeta(tok) + `\M`
			}
			return "(" + strings.Join(conds, " AND ") + ")", args
		default:
			conds := make([]string, len(toks))
			args := make([]any, 0, len(toks)+1)
			for i, tok := range toks {
				conds[i] = "lower(t.title) LIKE ?"
				args = append(args, likeContains(tok))
			}
			args = append(args, lowerText)
			return "((" + strings.Join(conds, " AND ") + ") OR ? <% lower(t.title))", args
		}
	case searchquery.FieldTags:
		if mode == searchquery.ModeSmart && !term.Quoted {
			return "EXISTS (SELECT 1 FROM unnest(t.tags) g WHERE g LIKE ?)", []any{strings.NewReplacer(`%`, `\%`, `_`, `\_`).Replace(lowerText) + "%"}
		}
		return "? = ANY(t.tags)", []any{lowerText}
	case searchquery.FieldDescription:
		if len(toks) > 0 {
			return "(t.search_tsv @@ phraseto_tsquery('simple', ?) AND lower(t.description) LIKE ?)", []any{strings.Join(toks, " "), likeContains(text)}
		}
		return "lower(t.description) LIKE ?", []any{likeContains(text)}
	case searchquery.FieldActors, searchquery.FieldStudio:
		return "t.meta_text LIKE ?", []any{likeContains(text)}
	case searchquery.FieldFile:
		return "(t.files IS NOT NULL AND lower(t.files::text) LIKE ?)", []any{likeContains(text)}
	}
	// any field
	if len(toks) == 0 || mode == searchquery.ModeExact {
		return exactAny()
	}
	if term.Quoted {
		return "t.search_tsv @@ phraseto_tsquery('simple', ?)", []any{strings.Join(toks, " ")}
	}
	if mode == searchquery.ModeWords {
		return "t.search_tsv @@ to_tsquery('simple', ?)", []any{tsAnd(toks, false)}
	}
	return "(t.search_tsv @@ to_tsquery('simple', ?) OR ? <% lower(t.title))", []any{tsAnd(toks, true), lowerText}
}

// buildTextConditions turns a parsed query into SQL conditions and a relevance expression.
func buildTextConditions(q searchquery.Query, mode searchquery.Mode) ([]data.TrackerTextCondition, string, []any) {
	var conds []data.TrackerTextCondition
	var rankToks []string
	var rankText []string
	for _, c := range q.Clauses {
		parts := make([]string, 0, len(c.Terms))
		var args []any
		for _, term := range c.Terms {
			sqlStr, a := termCondition(term, mode)
			parts = append(parts, sqlStr)
			args = append(args, a...)
			if !c.Exclude && (term.Field == searchquery.FieldAny || term.Field == searchquery.FieldTitle) {
				rankToks = append(rankToks, textTokens(term.Text)...)
				rankText = append(rankText, strings.ToLower(term.Text))
			}
		}
		cond := parts[0]
		if len(parts) > 1 {
			cond = "(" + strings.Join(parts, " OR ") + ")"
		}
		if c.Exclude {
			cond = "NOT " + cond
		}
		conds = append(conds, data.TrackerTextCondition{SQL: cond, Args: args})
	}
	if len(rankToks) == 0 {
		return conds, "", nil
	}
	ors := make([]string, len(rankToks))
	for i, t := range rankToks {
		ors[i] = "'" + t + "':*"
	}
	tsq := strings.Join(ors, " | ")
	density, args := coverDensitySQL(rankToks, tsq)
	return conds, density + " + word_similarity(?, lower(t.title))", append(args, strings.Join(rankText, " "))
}

var asciiWordRe = regexp.MustCompile(`^[a-z]+$`)

// coverDensitySQL is ts_rank_cd(t.search_tsv, tsq) where tsq is any of the tokens (prefixes): the
// sum of the weights of their positions (A 1.0, B 0.4, C 0.2). Each call of ts_rank_cd costs about
// ten times ts_rank (it clears a large buffer per word of the query), so ts_rank answers first for the
// usual rows: nothing found, or found only in the tags and the description, once per word. Its value is then
// the same sum (up to a constant factor), and no other repartition of the positions gives the sums 0.2 to
// 0.8. This needs one lexeme per token and no word matching two tokens; the other rows and
// queries use ts_rank_cd.
func coverDensitySQL(tokens []string, tsq string) (string, []any) {
	const exact = "ts_rank_cd(t.search_tsv, to_tsquery('simple', ?))"
	for i, a := range tokens {
		if !asciiWordRe.MatchString(a) {
			return exact, []any{tsq}
		}
		for j, b := range tokens {
			if i != j && strings.HasPrefix(b, a) {
				return exact, []any{tsq}
			}
		}
	}
	// a document holding k words of weight C and a query of as many tokens give the values
	words := make([]string, len(tokens))
	for i := range words {
		words[i] = "z" + strconv.Itoa(i) + ":*"
	}
	refQuery := "'" + strings.Join(words, " | ") + "'::tsquery"
	var sb strings.Builder
	sb.WriteString("CASE ts_rank(t.search_tsv, to_tsquery('simple', ?)) WHEN 0 THEN 0")
	doc := ""
	for k := 1; k <= 4; k++ {
		doc += " z0x" + strconv.Itoa(k) + ":" + strconv.Itoa(k) + "C"
		ref := "('" + doc[1:] + "'::tsvector, " + refQuery + ")"
		sb.WriteString(" WHEN ts_rank" + ref + " THEN ts_rank_cd" + ref)
	}
	sb.WriteString(" ELSE " + exact + " END")
	return sb.String(), []any{tsq, tsq}
}

// --- search ---

type searchAccount struct {
	account data.TrackerAccount
	driver  trackers.Driver
	live    bool
}

func (s *TrackerIndexService) searchAccounts(req TrackerSearchRequest) ([]searchAccount, error) {
	accounts, err := s.repo.ListAccounts()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the tracker accounts", err)
	}
	want := map[string]bool{}
	for _, t := range req.Trackers {
		if t = strings.TrimSpace(t); t != "" {
			want[t] = true
		}
	}
	var out []searchAccount
	for _, a := range accounts {
		d, ok := s.drivers[a.Tracker]
		if !ok || !a.Enabled || (len(want) > 0 && !want[a.Tracker]) {
			continue
		}
		out = append(out, searchAccount{account: a, driver: d, live: !a.IndexEnabled || req.Source == "live"})
	}
	return out, nil
}

// Search searches the index of the accounts with an index, and the trackers live for the
// others (or for all of them with source=live).
func (s *TrackerIndexService) Search(ctx context.Context, req TrackerSearchRequest) (*TrackerSearchResponse, error) {
	accounts, err := s.searchAccounts(req)
	if err != nil {
		return nil, err
	}
	mode := searchquery.ParseMode(req.Mode)
	parsed := searchquery.Parse(req.Query, mode)
	rules, err := s.repo.ListExclusions()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the exclusions", err)
	}
	resp := &TrackerSearchResponse{Live: []TrackerLiveSection{}}
	if !parsed.IsEmpty() {
		tv := textQueryView(parsed, mode, nil)
		resp.Text = &tv
	}
	var indexIDs []uint
	var live []searchAccount
	for _, sa := range accounts {
		info := TrackerSearchAccount{Tracker: sa.account.Tracker, Name: sa.driver.Info().Name, Mode: "index"}
		if sa.live {
			info.Mode = "live"
			live = append(live, sa)
		} else {
			indexIDs = append(indexIDs, sa.account.ID)
			if st, err := s.repo.GetCrawlState(sa.account.ID); err == nil {
				info.Complete = st.BackfillDone || st.BackfillFinishedAt != nil
				info.Remote = st.RemoteTotal
			}
			if stats, err := s.repo.IndexStats(sa.account.ID); err == nil {
				info.Indexed = stats.Torrents
			}
		}
		resp.Accounts = append(resp.Accounts, info)
	}
	sortKey := req.Sort
	if sortKey == "" {
		sortKey = "relevance"
	}
	if sortKey == "relevance" && parsed.IsEmpty() {
		sortKey = "added"
		req.Desc = true
	}
	resp.Sort = sortKey

	var wg sync.WaitGroup
	var mu sync.Mutex
	if len(indexIDs) > 0 {
		section, err := s.searchIndex(ctx, req, parsed, mode, indexIDs, rules, sortKey)
		if err != nil {
			return nil, err
		}
		resp.Index = section
	}
	liveText := liveQueryText(parsed)
	liveExcl := liveExcludedTexts(parsed)
	for _, sa := range live {
		wg.Add(1)
		go func(sa searchAccount) {
			defer wg.Done()
			sec := s.searchLive(ctx, sa, liveText, liveExcl, req, rules)
			mu.Lock()
			resp.Live = append(resp.Live, sec)
			mu.Unlock()
		}(sa)
	}
	wg.Wait()
	sort.Slice(resp.Live, func(i, j int) bool { return resp.Live[i].Tracker < resp.Live[j].Tracker })
	s.markInClient(resp)
	s.markWishlisted(req.UserID, resp)
	return resp, nil
}

func (s *TrackerIndexService) searchIndex(ctx context.Context, req TrackerSearchRequest, parsed searchquery.Query, mode searchquery.Mode, ids []uint,
	rules []data.TrackerExclusion, sortKey string) (*TrackerIndexSection, error) {
	perPage := req.PerPage
	if perPage <= 0 || perPage > 100 {
		perPage = 50
	}
	page := max(req.Page, 1)
	conds, rank, rankArgs := buildTextConditions(parsed, mode)
	params := data.TrackerSearchParams{AccountIDs: ids, Text: conds, RankSQL: rank, RankArgs: rankArgs,
		Categories: req.Categories, TagsAll: lowerAll(req.TagsAll), TagsNone: lowerAll(req.TagsNone), SizeMin: req.SizeMin,
		SizeMax: req.SizeMax, AddedAfter: req.AddedAfter, AddedBefore: req.AddedBefore, MinSeeders: req.MinSeeders,
		Freeleech: req.Freeleech, HideDead: req.HideDead, Sort: sortKey, Desc: req.Desc, Limit: perPage, Offset: (page - 1) * perPage}
	if !req.ShowExcluded {
		params.Exclusions = rules
	}
	res, err := s.repo.Search(ctx, params)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to search the tracker index", err)
	}
	names := s.accountTrackers()
	section := &TrackerIndexSection{Total: res.Total, Capped: res.Capped, Page: page, PerPage: perPage, Items: make([]TrackerTorrentView, 0, len(res.Items))}
	for _, t := range res.Items {
		section.Items = append(section.Items, s.rowView(t, names[t.AccountID]))
	}
	return section, nil
}

func lowerAll(in []string) []string {
	var out []string
	for _, v := range in {
		if v = strings.ToLower(strings.TrimSpace(v)); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// liveQueryText is what a tracker's own search gets: the positive words (field prefixes and
// exclusions are applied afterwards on the results).
func liveQueryText(q searchquery.Query) string {
	var parts []string
	for _, c := range q.Clauses {
		if c.Exclude || len(c.Terms) != 1 {
			continue
		}
		parts = append(parts, c.Terms[0].Text)
	}
	return strings.Join(parts, " ")
}

// liveExcludedTexts are the excluded terms of the query (lower case), applied to the titles,
// descriptions and tags of the live results.
func liveExcludedTexts(q searchquery.Query) []string {
	var out []string
	for _, c := range q.Clauses {
		if c.Exclude && len(c.Terms) == 1 {
			out = append(out, strings.ToLower(c.Terms[0].Text))
		}
	}
	return out
}

func excludedByText(t trackers.Torrent, texts []string) bool {
	if len(texts) == 0 {
		return false
	}
	hay := strings.ToLower(t.Title + " | " + t.Description + " | " + strings.Join(t.Tags, " "))
	for _, x := range texts {
		if x != "" && strings.Contains(hay, x) {
			return true
		}
	}
	return false
}

func (s *TrackerIndexService) searchLive(ctx context.Context, sa searchAccount, text string, excludedTexts []string, req TrackerSearchRequest, rules []data.TrackerExclusion) TrackerLiveSection {
	sec := TrackerLiveSection{Tracker: sa.account.Tracker, Items: []TrackerTorrentView{}}
	ts, err := s.sessionFor(sa.account.ID)
	if err != nil {
		sec.Error, sec.Code = err.Error(), "TRACKER_CONFIG"
		return sec
	}
	ctx, cancel := context.WithTimeout(trackers.Interactive(ctx), 45*time.Second)
	defer cancel()
	var page *trackers.Page
	err = ts.session.WithLogin(ctx, func() error {
		var lerr error
		page, lerr = ts.driver.List(ctx, ts.session, trackers.ListRequest{Query: text, Cursor: req.LiveCursors[sa.account.Tracker]})
		return lerr
	})
	s.noteResult(ts, err)
	if err != nil {
		sec.Error, sec.Code = trackerErrorMessage(err), "TRACKER_"+strings.ToUpper(trackerErrorCode(err))
		return sec
	}
	s.saveCookies(ts)
	sec.Total, sec.Next = page.Total, page.Next
	for _, t := range page.Torrents {
		if !req.ShowExcluded && excludedForAccount(rules, sa.account.ID, t) || !liveFilter(req, t) || excludedByText(t, excludedTexts) {
			sec.Filtered++
			continue
		}
		sec.Items = append(sec.Items, s.liveView(sa.account.Tracker, sa.driver, t))
	}
	return sec
}

func excludedForAccount(rules []data.TrackerExclusion, accountID uint, t trackers.Torrent) bool {
	for _, r := range rules {
		if (r.AccountID == nil || *r.AccountID == accountID) &&
			exclusionMatches(r, t.Category, t.CategoryName, t.Subcategories, t.Tags, t.Title, t.Uploader) {
			return true
		}
	}
	return false
}

// liveFilter applies the filters of the request to a live result.
func liveFilter(req TrackerSearchRequest, t trackers.Torrent) bool {
	if req.SizeMin > 0 && t.Size < req.SizeMin || req.SizeMax > 0 && t.Size > req.SizeMax {
		return false
	}
	if req.MinSeeders > 0 && t.Seeders < req.MinSeeders || req.HideDead && t.Seeders == 0 || req.Freeleech && !t.Freeleech {
		return false
	}
	if req.AddedAfter != nil && !t.AddedAt.IsZero() && t.AddedAt.Before(*req.AddedAfter) {
		return false
	}
	if req.AddedBefore != nil && !t.AddedAt.IsZero() && t.AddedAt.After(*req.AddedBefore) {
		return false
	}
	if len(req.Categories) > 0 {
		ok := false
		for _, c := range req.Categories {
			c = strings.ToLower(c)
			lc := strings.ToLower(t.Category)
			if lc == c || strings.SplitN(lc, "/", 2)[0] == c || strings.ToLower(t.CategoryName) == c {
				ok = true
			}
			for _, sc := range t.Subcategories {
				if strings.ToLower(sc) == c {
					ok = true
				}
			}
		}
		if !ok {
			return false
		}
	}
	tags := map[string]bool{}
	for _, tg := range t.Tags {
		tags[strings.ToLower(tg)] = true
	}
	for _, tg := range req.TagsNone {
		if tags[strings.ToLower(tg)] {
			return false
		}
	}
	if len(req.TagsAll) > 0 && t.TagsKnown {
		for _, tg := range req.TagsAll {
			if !tags[strings.ToLower(tg)] {
				return false
			}
		}
	}
	return true
}

// --- views ---

func trackerKey(tracker, externalID string) string { return tracker + ":" + externalID }

// ParseTrackerKey splits "tracker:external_id".
func ParseTrackerKey(key string) (tracker, externalID string, ok bool) {
	tracker, externalID, ok = strings.Cut(key, ":")
	return tracker, externalID, ok && tracker != "" && externalID != ""
}

func (s *TrackerIndexService) imageViews(tracker string, imgs []data.TrackerImage) []TrackerImageView {
	out := make([]TrackerImageView, 0, len(imgs))
	for _, img := range imgs {
		out = append(out, TrackerImageView{Thumb: s.ImageURL(tracker, img.Thumb), Full: s.ImageURL(tracker, img.Full)})
	}
	return out
}

// ImageURL is the proxied address of a tracker picture ("" for none).
func (s *TrackerIndexService) ImageURL(tracker, raw string) string {
	if raw == "" {
		return ""
	}
	u := base64.RawURLEncoding.EncodeToString([]byte(raw))
	return "/api/v1/torrents/indexer/image?tr=" + url.QueryEscape(tracker) + "&u=" + u + "&s=" + s.imageSig(tracker, raw)
}

func (s *TrackerIndexService) rowView(t data.TrackerTorrent, tracker string) TrackerTorrentView {
	var imgs []data.TrackerImage
	_ = json.Unmarshal(t.Images, &imgs)
	var extra map[string]string
	_ = json.Unmarshal(t.Extra, &extra)
	v := TrackerTorrentView{Key: trackerKey(tracker, t.ExternalID), Tracker: tracker, ExternalID: t.ExternalID, Title: t.Title,
		Category: t.Category, CategoryName: t.CategoryName, Subcategories: nonNilStrings(t.Subcategories), Tags: nonNilStrings(t.Tags),
		TagsKnown: t.TagsKnown, Description: t.Description, Size: t.SizeBytes, SizeExact: t.SizeExact, FileCount: t.FileCount,
		Seeders: t.Seeders, Leechers: t.Leechers, Snatched: t.Snatched, Uploader: t.Uploader, AddedAt: t.AddedAt,
		Freeleech: t.Freeleech, Images: s.imageViews(tracker, imgs), Extra: extra, Source: "index", HasDetails: t.DetailsFetchedAt != nil}
	if d, ok := s.drivers[tracker]; ok {
		v.TrackerName = d.Info().Name
		v.DetailsURL = d.DetailsURL(t.ExternalID)
	}
	return v
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (s *TrackerIndexService) liveView(tracker string, d trackers.Driver, t trackers.Torrent) TrackerTorrentView {
	imgs := make([]data.TrackerImage, 0, len(t.Images))
	for _, img := range t.Images {
		imgs = append(imgs, data.TrackerImage{Thumb: img.Thumb, Full: img.Full})
	}
	v := TrackerTorrentView{Key: trackerKey(tracker, t.ExternalID), Tracker: tracker, TrackerName: d.Info().Name,
		ExternalID: t.ExternalID, Title: t.Title, Category: t.Category, CategoryName: t.CategoryName,
		Subcategories: nonNilStrings(t.Subcategories), Tags: nonNilStrings(trackers.UniqueTags(t.Tags)), TagsKnown: t.TagsKnown,
		Description: trackers.Truncate(t.Description, 600), Size: t.Size, SizeExact: t.SizeExact, FileCount: t.FileCount,
		Seeders: t.Seeders, Leechers: t.Leechers, Snatched: t.Snatched, Uploader: t.Uploader, Freeleech: t.Freeleech,
		Images: s.imageViews(tracker, imgs), Extra: t.Extra, DetailsURL: d.DetailsURL(t.ExternalID), Source: "live"}
	if !t.AddedAt.IsZero() {
		at := t.AddedAt
		v.AddedAt = &at
	}
	return v
}

func (s *TrackerIndexService) markInClient(resp *TrackerSearchResponse) {
	if resp.Index != nil {
		for i := range resp.Index.Items {
			resp.Index.Items[i].InClient = s.clientMatch.match(&resp.Index.Items[i])
		}
	}
	for j := range resp.Live {
		for i := range resp.Live[j].Items {
			resp.Live[j].Items[i].InClient = s.clientMatch.match(&resp.Live[j].Items[i])
		}
	}
}

// --- details, files, download, images ---

// accountOf returns the enabled account of a tracker.
func (s *TrackerIndexService) accountOf(tracker string) (*data.TrackerAccount, trackers.Driver, error) {
	d, err := s.driver(tracker)
	if err != nil {
		return nil, nil, err
	}
	a, err := s.repo.GetAccountByTracker(tracker)
	if err != nil {
		return nil, nil, apperrors.NewInternalError("failed to read the account", err)
	}
	if a == nil || !a.Enabled {
		return nil, nil, apperrors.NewNotFoundError("tracker account", tracker)
	}
	return a, d, nil
}

// Details returns a torrent with its full description. An indexed torrent whose details page
// was never read (or refresh=true) is read now and stored; a torrent of an account without index
// is read live.
func (s *TrackerIndexService) Details(ctx context.Context, tracker, externalID string, refresh bool) (*TrackerTorrentDetailView, error) {
	a, _, err := s.accountOf(tracker)
	if err != nil {
		return nil, err
	}
	ctx = trackers.Interactive(ctx)
	if a.IndexEnabled {
		row, err := s.repo.GetTorrent(a.ID, externalID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewInternalError("failed to read the torrent", err)
		}
		if row != nil && row.Excluded {
			return nil, apperrors.NewNotFoundError("torrent", externalID)
		}
		if row != nil && row.DetailsFetchedAt != nil && !refresh {
			return s.detailView(*row, tracker), nil
		}
		ts, err := s.sessionFor(a.ID)
		if err != nil {
			return nil, err
		}
		d, err := ts.driver.Details(ctx, ts.session, externalID)
		s.noteResult(ts, err)
		if err != nil {
			if row != nil && !errors.Is(err, trackers.ErrNotFound) {
				// the stored row is still useful
				v := s.detailView(*row, tracker)
				return v, nil
			}
			return nil, trackerAppError(err)
		}
		if row == nil {
			// found by a live search before the crawl reached it: index it now
			d.ExternalID = externalID
			if _, err := s.repo.UpsertTorrents(a.ID, []data.TrackerTorrentUpsert{toUpsert(d.Torrent, s.indexRules(a.ID))}, false); err != nil {
				return nil, apperrors.NewInternalError("failed to store the torrent", err)
			}
			if row, err = s.repo.GetTorrent(a.ID, externalID); err != nil {
				return nil, apperrors.NewInternalError("failed to read the torrent", err)
			}
		}
		if err := s.repo.ApplyDetails(row.ID, detailsToData(d, s.indexRules(a.ID))); err != nil {
			return nil, apperrors.NewInternalError("failed to store the details", err)
		}
		if row, err = s.repo.GetTorrent(a.ID, externalID); err != nil {
			return nil, apperrors.NewInternalError("failed to read the torrent", err)
		}
		if row.Excluded {
			return nil, apperrors.NewNotFoundError("torrent", externalID)
		}
		return s.detailView(*row, tracker), nil
	}
	ts, err := s.sessionFor(a.ID)
	if err != nil {
		return nil, err
	}
	d, err := ts.driver.Details(ctx, ts.session, externalID)
	s.noteResult(ts, err)
	if err != nil {
		return nil, trackerAppError(err)
	}
	d.ExternalID = externalID
	v := &TrackerTorrentDetailView{TrackerTorrentView: s.liveView(tracker, ts.driver, d.Torrent)}
	v.Description = d.Description
	v.HasDetails = true
	v.InClient = s.clientMatch.match(&v.TrackerTorrentView)
	return v, nil
}

func (s *TrackerIndexService) detailView(row data.TrackerTorrent, tracker string) *TrackerTorrentDetailView {
	v := &TrackerTorrentDetailView{TrackerTorrentView: s.rowView(row, tracker), DetailsFetchedAt: row.DetailsFetchedAt}
	first, last := row.FirstSeenAt, row.LastSeenAt
	v.FirstSeenAt, v.LastSeenAt = &first, &last
	if len(row.Files) > 0 {
		var files []data.TrackerFile
		if json.Unmarshal(row.Files, &files) == nil {
			v.Files, v.FilesKnown = files, true
		}
	}
	v.InClient = s.clientMatch.match(&v.TrackerTorrentView)
	return v
}

// filesMaxAge is how long a stored file list is served before being read again.
const filesMaxAge = 7 * 24 * time.Hour

// Files returns the file list of a torrent (stored for a week for indexed torrents).
func (s *TrackerIndexService) Files(ctx context.Context, tracker, externalID string) ([]data.TrackerFile, error) {
	a, _, err := s.accountOf(tracker)
	if err != nil {
		return nil, err
	}
	var row *data.TrackerTorrent
	if a.IndexEnabled {
		row, _ = s.repo.GetTorrent(a.ID, externalID)
		if row != nil && row.FilesFetchedAt != nil && time.Since(*row.FilesFetchedAt) < filesMaxAge && len(row.Files) > 0 {
			var files []data.TrackerFile
			if json.Unmarshal(row.Files, &files) == nil {
				return files, nil
			}
		}
	}
	ts, err := s.sessionFor(a.ID)
	if err != nil {
		return nil, err
	}
	files, err := ts.driver.Files(trackers.Interactive(ctx), ts.session, externalID)
	s.noteResult(ts, err)
	if err != nil {
		return nil, trackerAppError(err)
	}
	out := make([]data.TrackerFile, 0, len(files))
	for _, f := range files {
		out = append(out, data.TrackerFile{Path: f.Path, Size: f.Size})
	}
	if row != nil && !row.Excluded {
		if err := s.repo.SetFiles(row.ID, out); err != nil {
			s.logger.Warn("failed to store the file list", zap.Error(err))
		}
	}
	return out, nil
}

// Inspect downloads the .torrent of a tracker torrent (counted by the tracker) and inspects it
// like an upload: the Add dialog opens with it.
func (s *TrackerIndexService) Inspect(ctx context.Context, access *UserAccess, tracker, externalID string) ([]TorrentInspectItem, error) {
	if s.add == nil {
		return nil, apperrors.ErrTorrentsDisabled()
	}
	a, _, err := s.accountOf(tracker)
	if err != nil {
		return nil, err
	}
	title := externalID
	if row, err := s.repo.GetTorrent(a.ID, externalID); err == nil && row.Title != "" {
		title = row.Title
	}
	ts, err := s.sessionFor(a.ID)
	if err != nil {
		return nil, err
	}
	raw, name, err := ts.driver.Download(trackers.Interactive(ctx), ts.session, externalID, title)
	s.noteResult(ts, err)
	if err != nil {
		return nil, trackerAppError(err)
	}
	s.logger.Info("tracker torrent downloaded for the Add dialog", zap.String("tracker", tracker), zap.Uint("user_id", access.UserID))
	return s.add.Inspect(ctx, access, []TorrentUpload{{Filename: safeUploadName(strings.TrimSuffix(name, ".torrent")) + ".torrent", Data: raw}}, nil)
}

// Image fetches a proxied picture (signed address only).
func (s *TrackerIndexService) Image(ctx context.Context, tracker, encoded, sig string) ([]byte, string, error) {
	rawBytes, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, "", apperrors.NewValidationError("bad image address")
	}
	raw := string(rawBytes)
	if !hmacEqual(sig, s.imageSig(tracker, raw)) {
		return nil, "", apperrors.NewForbiddenError("unknown image address")
	}
	a, d, err := s.accountOf(tracker)
	if err != nil {
		return nil, "", err
	}
	ts, err := s.sessionFor(a.ID)
	if err != nil {
		return nil, "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, ct, err := ts.session.Image(ctx, raw, d.Info().ImageHosts)
	if err != nil {
		if errors.Is(err, trackers.ErrUnsupported) {
			return nil, "", apperrors.NewForbiddenError("image host not allowed")
		}
		return nil, "", trackerAppError(err)
	}
	return body, ct, nil
}

func hmacEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

// --- facets ---

// TrackerFacets are the values of the filters.
type TrackerFacets struct {
	Categories []TrackerFacetGroup `json:"categories"`
	Tags       []data.TrackerFacet `json:"tags"`
}

// TrackerFacetGroup is the categories of a tracker (the driver's list, with the indexed counts).
type TrackerFacetGroup struct {
	Tracker    string              `json:"tracker"`
	Name       string              `json:"name"`
	Categories []trackers.Category `json:"categories"`
	Counts     map[string]int      `json:"counts"`
}

// Facets returns the categories of every enabled tracker and the most used tags of the index.
func (s *TrackerIndexService) Facets(ctx context.Context) (*TrackerFacets, error) {
	if v, ok := s.facets.get("facets"); ok {
		return v.(*TrackerFacets), nil
	}
	accounts, err := s.repo.ListAccounts()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the accounts", err)
	}
	out := &TrackerFacets{Categories: []TrackerFacetGroup{}, Tags: []data.TrackerFacet{}}
	var ids []uint
	byID := map[uint]int{}
	for _, a := range accounts {
		d, ok := s.drivers[a.Tracker]
		if !ok || !a.Enabled {
			continue
		}
		byID[a.ID] = len(out.Categories)
		out.Categories = append(out.Categories, TrackerFacetGroup{Tracker: a.Tracker, Name: d.Info().Name,
			Categories: d.Info().Categories, Counts: map[string]int{}})
		if a.IndexEnabled {
			ids = append(ids, a.ID)
		}
	}
	if len(ids) > 0 {
		cats, err := s.repo.CategoryFacets(ids)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to count the categories", err)
		}
		for _, c := range cats {
			if i, ok := byID[c.AccountID]; ok {
				out.Categories[i].Counts[c.Value] = c.Count
			}
		}
		tags, err := s.repo.TopTags(ids, 400)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to count the tags", err)
		}
		if tags != nil {
			out.Tags = tags
		}
	}
	s.facets.put("facets", out)
	return out, nil
}

// --- qBittorrent matching ---

// trackerClientMatcher finds the qBittorrent torrent of a tracker torrent: the .torrent
// comment holding the tracker id, else the same tracker host, a size within the rounding of the
// list and the same normalized name.
type trackerClientMatcher struct {
	repo data.TorrentRepository
	// live gives the progress of the snapshot of the integration (nil: the stored values)
	live func(dbID uint) (progress float64, state string, dlspeed int64, ok bool)
	ttl  time.Duration
	mu   sync.Mutex
	at   time.Time
	list []clientTorrent
}

type clientTorrent struct {
	id       uint
	qbitID   string
	progress float64
	state    string
	name     string
	norm     string
	size     int64
	host     string
	comment  string
}

func newTrackerClientMatcher(repo data.TorrentRepository, ttl time.Duration) *trackerClientMatcher {
	return &trackerClientMatcher{repo: repo, ttl: ttl}
}

var videoExtRe = regexp.MustCompile(`(?i)\.(mp4|m4v|mkv|avi|wmv|mov|flv|webm|mpg|mpeg|ts|zip|rar)$`)

func normalizeTorrentName(s string) string {
	s = videoExtRe.ReplaceAllString(strings.TrimSpace(s), "")
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (m *trackerClientMatcher) torrents() []clientTorrent {
	if m == nil || m.repo == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.list != nil && time.Since(m.at) < m.ttl {
		return m.list
	}
	rows, err := m.repo.List(false)
	if err != nil {
		return m.list
	}
	list := make([]clientTorrent, 0, len(rows))
	for _, r := range rows {
		list = append(list, clientTorrent{id: r.ID, qbitID: r.TorrentID, progress: r.Progress, state: r.State, name: r.Name,
			norm: normalizeTorrentName(r.Name), size: r.TotalSize, host: strings.ToLower(r.TrackerHost), comment: r.Comment})
	}
	m.list, m.at = list, time.Now()
	return list
}

func (m *trackerClientMatcher) result(c clientTorrent, method string) *TrackerClientMatch {
	out := &TrackerClientMatch{ID: c.id, TorrentID: c.qbitID, Name: c.name, Method: method, Progress: c.progress, State: c.state}
	if m.live != nil {
		if p, st, dl, ok := m.live(c.id); ok {
			out.Progress, out.State, out.DLSpeed = p, st, dl
		}
	}
	return out
}

func (m *trackerClientMatcher) match(v *TrackerTorrentView) *TrackerClientMatch {
	list := m.torrents()
	if len(list) == 0 {
		return nil
	}
	domain := ""
	if u, err := url.Parse(v.DetailsURL); err == nil {
		domain = strings.TrimPrefix(u.Hostname(), "www.")
	}
	norm := normalizeTorrentName(v.Title)
	for _, c := range list {
		if domain != "" && !strings.HasSuffix(c.host, domain) {
			continue
		}
		if len(v.ExternalID) >= 6 && strings.Contains(c.comment, v.ExternalID) {
			return m.result(c, "id")
		}
	}
	if norm == "" || v.Size <= 0 {
		return nil
	}
	for _, c := range list {
		if domain != "" && !strings.HasSuffix(c.host, domain) {
			continue
		}
		if !sizeClose(c.size, v.Size, v.SizeExact) {
			continue
		}
		if c.norm == norm || (len(norm) >= 12 && (strings.Contains(c.norm, norm) || strings.Contains(norm, c.norm) && len(c.norm) >= 12)) {
			return m.result(c, "name_size")
		}
	}
	return nil
}

// sizeClose compares a qBittorrent size with a tracker size ("1.50 GB" is rounded to 0.01).
func sizeClose(client, tracker int64, exact bool) bool {
	if exact {
		return client == tracker
	}
	diff := client - tracker
	if diff < 0 {
		diff = -diff
	}
	return float64(diff) <= float64(tracker)*0.006+1024
}

// TextQueryView is how the search text was understood (same shape as the scene search).
type TextQueryView struct {
	Mode       string               `json:"mode"`
	UsesSyntax bool                 `json:"uses_syntax"`
	Clauses    []TextQueryViewTerms `json:"clauses"`
	Ignored    []string             `json:"ignored,omitempty"`
}

// TextQueryViewTerms is one clause (several terms are joined by OR).
type TextQueryViewTerms struct {
	Terms []struct {
		Field  string `json:"field,omitempty"`
		Text   string `json:"text"`
		Quoted bool   `json:"quoted,omitempty"`
	} `json:"terms"`
	Exclude bool `json:"exclude,omitempty"`
}

func textQueryView(q searchquery.Query, mode searchquery.Mode, _ []string) TextQueryView {
	v := TextQueryView{Mode: string(mode), UsesSyntax: q.Syntax, Ignored: q.Dropped, Clauses: make([]TextQueryViewTerms, 0, len(q.Clauses))}
	for _, c := range q.Clauses {
		out := TextQueryViewTerms{Exclude: c.Exclude}
		for _, t := range c.Terms {
			out.Terms = append(out.Terms, struct {
				Field  string `json:"field,omitempty"`
				Text   string `json:"text"`
				Quoted bool   `json:"quoted,omitempty"`
			}{Field: string(t.Field), Text: t.Text, Quoted: t.Quoted})
		}
		v.Clauses = append(v.Clauses, out)
	}
	return v
}

// retryFailedDetails lets the crawl read again the details pages that failed.
func (s *TrackerIndexService) retryFailedDetails(accountID uint) (int64, error) {
	return s.repo.ResetFailedDetails(accountID)
}
