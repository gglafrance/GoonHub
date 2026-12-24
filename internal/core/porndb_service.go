package core

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"go.uber.org/zap"
)

const pornDBBaseURL = "https://api.theporndb.net"

// PornDBPerformer represents a performer from search results
type PornDBPerformer struct {
	ID    string `json:"id"`
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Image string `json:"image,omitempty"`
	Bio   string `json:"bio,omitempty"`
}

// pornDBPerformerExtras contains the nested extras data from PornDB API
type pornDBPerformerExtras struct {
	Gender          string `json:"gender,omitempty"`
	Birthday        string `json:"birthday,omitempty"`
	Deathday        string `json:"deathday,omitempty"`
	Birthplace      string `json:"birthplace,omitempty"`
	Astrology       string `json:"astrology,omitempty"`
	Ethnicity       string `json:"ethnicity,omitempty"`
	Nationality     string `json:"nationality,omitempty"`
	HairColour      string `json:"hair_colour,omitempty"`
	EyeColour       string `json:"eye_colour,omitempty"`
	Weight          string `json:"weight,omitempty"` // e.g. "50kg"
	Height          string `json:"height,omitempty"` // e.g. "160cm"
	Measurements    string `json:"measurements,omitempty"`
	Cupsize         string `json:"cupsize,omitempty"`
	Tattoos         string `json:"tattoos,omitempty"`
	Piercings       string `json:"piercings,omitempty"`
	CareerStartYear *int   `json:"career_start_year,omitempty"`
	CareerEndYear   *int   `json:"career_end_year,omitempty"`
	FakeBoobs       *bool  `json:"fake_boobs,omitempty"`
	SameSexOnly     *bool  `json:"same_sex_only,omitempty"`
}

// pornDBPerformerRaw is the raw API response structure
type pornDBPerformerRaw struct {
	ID      string                 `json:"id"`
	Slug    string                 `json:"slug"`
	Name    string                 `json:"name"`
	Image   string                 `json:"image,omitempty"`
	Bio     string                 `json:"bio,omitempty"`
	Aliases []string               `json:"aliases,omitempty"`
	Extras  *pornDBPerformerExtras `json:"extras,omitempty"`
}

// PornDBPerformerDetails is the flattened response we send to the frontend
type PornDBPerformerDetails struct {
	ID              string   `json:"id"`
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	Image           string   `json:"image,omitempty"`
	Bio             string   `json:"bio,omitempty"`
	Aliases         []string `json:"aliases,omitempty"`
	Gender          string   `json:"gender,omitempty"`
	Birthday        string   `json:"birthday,omitempty"`
	Deathday        string   `json:"deathday,omitempty"`
	Birthplace      string   `json:"birthplace,omitempty"`
	Astrology       string   `json:"astrology,omitempty"`
	Ethnicity       string   `json:"ethnicity,omitempty"`
	Nationality     string   `json:"nationality,omitempty"`
	HairColour      string   `json:"hair_colour,omitempty"`
	EyeColour       string   `json:"eye_colour,omitempty"`
	Height          *int     `json:"height,omitempty"`
	Weight          *int     `json:"weight,omitempty"`
	Measurements    string   `json:"measurements,omitempty"`
	Cupsize         string   `json:"cupsize,omitempty"`
	Tattoos         string   `json:"tattoos,omitempty"`
	Piercings       string   `json:"piercings,omitempty"`
	CareerStartYear *int     `json:"career_start_year,omitempty"`
	CareerEndYear   *int     `json:"career_end_year,omitempty"`
	FakeBoobs       *bool    `json:"fake_boobs,omitempty"`
	SameSexOnly     *bool    `json:"same_sex_only,omitempty"`
}

// PornDBScene represents a scene from ThePornDB
type PornDBScene struct {
	ID          string                 `json:"id"`
	Title       string                 `json:"title"`
	Description string                 `json:"description,omitempty"`
	Date        string                 `json:"date,omitempty"`
	Duration    int                    `json:"duration,omitempty"`
	Image       string                 `json:"image,omitempty"`
	Poster      string                 `json:"poster,omitempty"`
	Site        *PornDBSite            `json:"site,omitempty"`
	Performers  []PornDBScenePerformer `json:"performers,omitempty"`
	Tags        []PornDBTag            `json:"tags,omitempty"`
	Markers     []PornDBMarker         `json:"markers,omitempty"`
	Parse       string                 `json:"parse,omitempty"`
}

// PornDBSite represents a site/studio from ThePornDB (lightweight for scene responses)
type PornDBSite struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

// PornDBSiteDetails represents detailed site information from ThePornDB
type PornDBSiteDetails struct {
	ID          string   `json:"id"`
	UUID        string   `json:"uuid,omitempty"`
	Slug        string   `json:"slug,omitempty"`
	Name        string   `json:"name"`
	ShortName   string   `json:"short_name,omitempty"`
	URL         string   `json:"url,omitempty"`
	Description string   `json:"description,omitempty"`
	Rating      *float64 `json:"rating,omitempty"`
	Logo        string   `json:"logo,omitempty"`
	Favicon     string   `json:"favicon,omitempty"`
	Poster      string   `json:"poster,omitempty"`
	Network     string   `json:"network,omitempty"`
	Parent      string   `json:"parent,omitempty"`
	NetworkID   string   `json:"network_id,omitempty"`
	ParentID    string   `json:"parent_id,omitempty"`
}

// PornDBScenePerformer represents a performer in a scene
type PornDBScenePerformer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image,omitempty"`
}

// PornDBTag represents a tag from ThePornDB
type PornDBTag struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// PornDBMarker represents a marker/chapter from ThePornDB
type PornDBMarker struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	StartTime int    `json:"start_time"`
	EndTime   *int   `json:"end_time,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// pornDBPerformerSiteRaw is the raw API response structure for a performer site
type pornDBPerformerSiteRaw struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Bio       string `json:"bio,omitempty"`
	Image     string `json:"image,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
}

// pornDBPerformerSiteExtras contains the nested extra data from performer-sites API
type pornDBPerformerSiteExtras struct {
	Gender       string `json:"gender,omitempty"`
	Birthday     string `json:"birthday,omitempty"`
	Birthplace   string `json:"birthplace,omitempty"`
	Astrology    string `json:"astrology,omitempty"`
	Ethnicity    string `json:"ethnicity,omitempty"`
	Nationality  string `json:"nationality,omitempty"`
	HairColor    string `json:"haircolor,omitempty"` // Note: different field name than /performers
	EyeColour    string `json:"eye_colour,omitempty"`
	Weight       string `json:"weight,omitempty"`
	Height       string `json:"height,omitempty"`
	Measurements string `json:"measurements,omitempty"`
	Cupsize      string `json:"cupsize,omitempty"`
	Tattoos      string `json:"tattoos,omitempty"`
	Piercings    string `json:"piercings,omitempty"`
	FakeBoobs    *bool  `json:"fakeboobs,omitempty"` // Note: different field name than /performers
}

// pornDBPerformerSiteDetailRaw is the raw API response for /performer-sites/{id}
type pornDBPerformerSiteDetailRaw struct {
	ID        string                     `json:"id"`
	Name      string                     `json:"name"`
	Bio       string                     `json:"bio,omitempty"`
	Image     string                     `json:"image,omitempty"`
	Thumbnail string                     `json:"thumbnail,omitempty"`
	Aliases   []string                   `json:"aliases,omitempty"`
	Extra     *pornDBPerformerSiteExtras `json:"extra,omitempty"` // Note: "extra" not "extras"
}

// pornDBSceneRaw is the raw API response structure for a scene
type pornDBSceneRaw struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Date        string `json:"date,omitempty"`
	Duration    int    `json:"duration,omitempty"`
	Image       string `json:"image,omitempty"`
	Poster      string `json:"poster,omitempty"`
	Background  *struct {
		Full   string `json:"full,omitempty"`
		Large  string `json:"large,omitempty"`
		Medium string `json:"medium,omitempty"`
		Small  string `json:"small,omitempty"`
	} `json:"background,omitempty"`
	Site *struct {
		Name string `json:"name"`
		URL  string `json:"url,omitempty"`
	} `json:"site,omitempty"`
	Performers []struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Image string `json:"image,omitempty"`
	} `json:"performers,omitempty"`
	Tags []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"tags,omitempty"`
	Markers []struct {
		ID        int    `json:"id"`
		Title     string `json:"title"`
		StartTime int    `json:"start_time"`
		EndTime   *int   `json:"end_time,omitempty"`
		CreatedAt string `json:"created_at,omitempty"`
	} `json:"markers,omitempty"`
}

// PornDBService handles communication with ThePornDB API
type PornDBService struct {
	apiKey string
	client *http.Client
	logger *zap.Logger
}

// NewPornDBService creates a new PornDB service
func NewPornDBService(apiKey string, logger *zap.Logger) *PornDBService {
	return &PornDBService{
		apiKey: apiKey,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// IsConfigured returns true if the API key is configured
func (s *PornDBService) IsConfigured() bool {
	return s.apiKey != ""
}

// get sends a request to the API.
func (s *PornDBService) get(path string) (*http.Response, error) {
	req, err := http.NewRequest("GET", pornDBBaseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	return resp, nil
}

// searchPornDB reads the entries (T) of a search answer. failure is logged when the API
// refuses the request.
func searchPornDB[T any](s *PornDBService, path string, params url.Values, failure string) ([]T, error) {
	resp, err := s.get(path + "?" + params.Encode())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body) // only logged
		s.logger.Warn(failure, zap.Int("status", resp.StatusCode), zap.String("body", string(body)))
		return nil, fmt.Errorf("PornDB API returned status %d", resp.StatusCode)
	}

	var result struct {
		Data []T `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	return result.Data, nil
}

// getPornDB reads the entry (T) named id of a collection. failure is logged when the API
// refuses the request.
func getPornDB[T any](s *PornDBService, collection, id, failure string) (T, error) {
	var result struct {
		Data T `json:"data"`
	}
	resp, err := s.get(collection + "/" + id)
	if err != nil {
		return result.Data, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return result.Data, fmt.Errorf("failed to read response body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		s.logger.Warn(failure, zap.String("id", id), zap.Int("status", resp.StatusCode), zap.String("body", string(body)))
		return result.Data, fmt.Errorf("PornDB API returned status %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return result.Data, fmt.Errorf("failed to decode response: %w", err)
	}
	return result.Data, nil
}

// SearchPerformers searches for performers by name, querying both /performers and /performer-sites endpoints
func (s *PornDBService) SearchPerformers(query string) ([]PornDBPerformer, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("PornDB API key is not configured")
	}

	// Search the /performers endpoint
	performers, err := s.searchPerformersEndpoint(query)
	if err != nil {
		return nil, err
	}

	// Search the /performer-sites endpoint
	sitePerformers, err := s.searchPerformerSites(query)
	if err != nil {
		// Log warning but continue with performers results
		s.logger.Warn("failed to search performer-sites, continuing with performers only",
			zap.String("query", query),
			zap.Error(err),
		)
		return performers, nil
	}

	// Merge and deduplicate results
	return mergePerformers(performers, sitePerformers), nil
}

// searchPerformersEndpoint searches the /performers API endpoint
func (s *PornDBService) searchPerformersEndpoint(query string) ([]PornDBPerformer, error) {
	return searchPornDB[PornDBPerformer](s, "/performers", url.Values{"q": {query}}, "PornDB performers search failed")
}

// searchPerformerSites searches the /performer-sites API endpoint
func (s *PornDBService) searchPerformerSites(query string) ([]PornDBPerformer, error) {
	sites, err := searchPornDB[pornDBPerformerSiteRaw](s, "/performer-sites", url.Values{"q": {query}}, "PornDB performer-sites search failed")
	if err != nil {
		return nil, err
	}

	// Convert performer-sites results to PornDBPerformer format
	performers := make([]PornDBPerformer, 0, len(sites))
	for _, raw := range sites {
		image := raw.Image
		if image == "" && raw.Thumbnail != "" {
			image = raw.Thumbnail
		}
		performers = append(performers, PornDBPerformer{
			ID:    raw.ID,
			Name:  raw.Name,
			Image: image,
			Bio:   raw.Bio,
		})
	}

	return performers, nil
}

// mergePerformers combines two slices of performers, deduplicating by ID
// Primary results take precedence over secondary results
func mergePerformers(primary, secondary []PornDBPerformer) []PornDBPerformer {
	seen := make(map[string]bool)
	result := make([]PornDBPerformer, 0, len(primary)+len(secondary))

	for _, p := range primary {
		if !seen[p.ID] {
			seen[p.ID] = true
			result = append(result, p)
		}
	}
	for _, p := range secondary {
		if !seen[p.ID] {
			seen[p.ID] = true
			result = append(result, p)
		}
	}
	return result
}

var firstNumber = regexp.MustCompile(`\d+`)

// parseNumericValue extracts a number from a string like "160cm" or "50kg"
func parseNumericValue(s string) *int {
	if s == "" {
		return nil
	}
	val, err := strconv.Atoi(firstNumber.FindString(s))
	if err != nil {
		return nil
	}
	return &val
}

// GetPerformerDetails fetches detailed information about a performer
func (s *PornDBService) GetPerformerDetails(id string) (*PornDBPerformerDetails, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("PornDB API key is not configured")
	}

	raw, err := getPornDB[pornDBPerformerRaw](s, "/performers", id, "PornDB get performer failed")
	if err != nil {
		return nil, err
	}

	// Flatten the response for the frontend
	details := &PornDBPerformerDetails{
		ID:      raw.ID,
		Slug:    raw.Slug,
		Name:    raw.Name,
		Image:   raw.Image,
		Bio:     raw.Bio,
		Aliases: raw.Aliases,
	}

	// Copy fields from extras if present
	if raw.Extras != nil {
		extras := raw.Extras
		details.Gender = extras.Gender
		details.Birthday = extras.Birthday
		details.Deathday = extras.Deathday
		details.Birthplace = extras.Birthplace
		details.Astrology = extras.Astrology
		details.Ethnicity = extras.Ethnicity
		details.Nationality = extras.Nationality
		details.HairColour = extras.HairColour
		details.EyeColour = extras.EyeColour
		details.Measurements = extras.Measurements
		details.Cupsize = extras.Cupsize
		details.Tattoos = extras.Tattoos
		details.Piercings = extras.Piercings
		details.CareerStartYear = extras.CareerStartYear
		details.CareerEndYear = extras.CareerEndYear
		details.FakeBoobs = extras.FakeBoobs
		details.SameSexOnly = extras.SameSexOnly

		// Parse height and weight from strings like "160cm" and "50kg"
		details.Height = parseNumericValue(extras.Height)
		details.Weight = parseNumericValue(extras.Weight)
	}

	return details, nil
}

// GetPerformerSiteDetails fetches detailed information about a performer from the performer-sites endpoint
// This is needed because IDs from /performer-sites search cannot be used with /performers endpoint
func (s *PornDBService) GetPerformerSiteDetails(id string) (*PornDBPerformerDetails, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("PornDB API key is not configured")
	}

	raw, err := getPornDB[pornDBPerformerSiteDetailRaw](s, "/performer-sites", id, "PornDB get performer-site failed")
	if err != nil {
		return nil, err
	}

	// Convert to the same PornDBPerformerDetails format for consistency
	image := raw.Image
	if image == "" && raw.Thumbnail != "" {
		image = raw.Thumbnail
	}

	details := &PornDBPerformerDetails{
		ID:      raw.ID,
		Name:    raw.Name,
		Image:   image,
		Bio:     raw.Bio,
		Aliases: raw.Aliases,
	}

	// Copy fields from extra if present (note: field names differ from /performers endpoint)
	if raw.Extra != nil {
		extra := raw.Extra
		details.Gender = extra.Gender
		details.Birthday = extra.Birthday
		details.Birthplace = extra.Birthplace
		details.Astrology = extra.Astrology
		details.Ethnicity = extra.Ethnicity
		details.Nationality = extra.Nationality
		details.HairColour = extra.HairColor // Map haircolor -> HairColour
		details.EyeColour = extra.EyeColour
		details.Measurements = extra.Measurements
		details.Cupsize = extra.Cupsize
		details.Tattoos = extra.Tattoos
		details.Piercings = extra.Piercings
		details.FakeBoobs = extra.FakeBoobs

		// Parse height and weight from strings like "160cm" and "50kg"
		details.Height = parseNumericValue(extra.Height)
		details.Weight = parseNumericValue(extra.Weight)
	}

	return details, nil
}

// convertRawSceneToScene converts a raw scene response to a PornDBScene
func convertRawSceneToScene(raw pornDBSceneRaw) PornDBScene {
	image := raw.Image
	if raw.Background != nil && raw.Background.Large != "" {
		image = raw.Background.Large
	}

	scene := PornDBScene{
		ID:          raw.ID,
		Title:       raw.Title,
		Description: raw.Description,
		Date:        raw.Date,
		Duration:    raw.Duration,
		Image:       image,
		Poster:      raw.Poster,
	}

	if raw.Site != nil {
		scene.Site = &PornDBSite{
			Name: raw.Site.Name,
			URL:  raw.Site.URL,
		}
	}

	for _, p := range raw.Performers {
		scene.Performers = append(scene.Performers, PornDBScenePerformer{
			ID:    p.ID,
			Name:  p.Name,
			Image: p.Image,
		})
	}

	for _, t := range raw.Tags {
		scene.Tags = append(scene.Tags, PornDBTag{
			ID:   t.ID,
			Name: t.Name,
		})
	}

	for _, m := range raw.Markers {
		scene.Markers = append(scene.Markers, PornDBMarker{
			ID:        m.ID,
			Title:     m.Title,
			StartTime: m.StartTime,
			EndTime:   m.EndTime,
			CreatedAt: m.CreatedAt,
		})
	}

	return scene
}

// SceneSearchOptions contains optional search parameters for scene search
type SceneSearchOptions struct {
	Title string // Scene title (sent as "parse" to PornDB API)
}

// IsEmpty returns true if no search parameters are set
func (o SceneSearchOptions) IsEmpty() bool {
	return o.Title == ""
}

// SearchScenes searches for scenes with optional filters
func (s *PornDBService) SearchScenes(opts SceneSearchOptions) ([]PornDBScene, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("PornDB API key is not configured")
	}

	params := url.Values{}
	if opts.Title != "" {
		params.Set("parse", opts.Title)
	}
	raws, err := searchPornDB[pornDBSceneRaw](s, "/scenes", params, "PornDB scene search failed")
	if err != nil {
		return nil, err
	}

	scenes := make([]PornDBScene, 0, len(raws))
	for _, raw := range raws {
		scenes = append(scenes, convertRawSceneToScene(raw))
	}

	return scenes, nil
}

// GetSceneDetails fetches detailed information about a scene
func (s *PornDBService) GetSceneDetails(id string) (*PornDBScene, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("PornDB API key is not configured")
	}

	raw, err := getPornDB[pornDBSceneRaw](s, "/scenes", id, "PornDB get scene failed")
	if err != nil {
		return nil, err
	}

	scene := convertRawSceneToScene(raw)
	return &scene, nil
}

// pornDBSiteRaw is the raw API response structure for a site
type pornDBSiteRaw struct {
	ID        json.Number `json:"id"`
	UUID      string      `json:"uuid,omitempty"`
	Slug      string      `json:"slug,omitempty"`
	Name      string      `json:"name"`
	ShortName string      `json:"short_name,omitempty"`
	URL       string      `json:"url,omitempty"`
	Bio       string      `json:"bio,omitempty"`
	Rating    json.Number `json:"rating,omitempty"`
	Logo      string      `json:"logo,omitempty"`
	Favicon   string      `json:"favicon,omitempty"`
	Poster    string      `json:"poster,omitempty"`
	Network   *struct {
		ID   json.Number `json:"id"`
		Name string      `json:"name"`
	} `json:"network,omitempty"`
	Parent *struct {
		ID   json.Number `json:"id"`
		Name string      `json:"name"`
	} `json:"parent,omitempty"`
}

func convertRawSiteToSiteDetails(raw pornDBSiteRaw) PornDBSiteDetails {
	site := PornDBSiteDetails{
		ID:          string(raw.ID),
		UUID:        raw.UUID,
		Slug:        raw.Slug,
		Name:        raw.Name,
		ShortName:   raw.ShortName,
		URL:         raw.URL,
		Description: raw.Bio,
		Logo:        raw.Logo,
		Favicon:     raw.Favicon,
		Poster:      raw.Poster,
	}

	if raw.Rating != "" {
		if rating, err := raw.Rating.Float64(); err == nil {
			site.Rating = &rating
		}
	}

	if raw.Network != nil {
		site.Network = raw.Network.Name
		site.NetworkID = string(raw.Network.ID)
	}

	if raw.Parent != nil {
		site.Parent = raw.Parent.Name
		site.ParentID = string(raw.Parent.ID)
	}

	return site
}

// SearchSites searches for sites/studios by name
func (s *PornDBService) SearchSites(query string) ([]PornDBSiteDetails, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("PornDB API key is not configured")
	}

	raws, err := searchPornDB[pornDBSiteRaw](s, "/sites", url.Values{"q": {query}}, "PornDB site search failed")
	if err != nil {
		return nil, err
	}

	sites := make([]PornDBSiteDetails, 0, len(raws))
	for _, raw := range raws {
		sites = append(sites, convertRawSiteToSiteDetails(raw))
	}

	return sites, nil
}

// GetSiteDetails fetches detailed information about a site
func (s *PornDBService) GetSiteDetails(id string) (*PornDBSiteDetails, error) {
	if !s.IsConfigured() {
		return nil, fmt.Errorf("PornDB API key is not configured")
	}

	raw, err := getPornDB[pornDBSiteRaw](s, "/sites", id, "PornDB get site failed")
	if err != nil {
		return nil, err
	}

	site := convertRawSiteToSiteDetails(raw)
	return &site, nil
}
