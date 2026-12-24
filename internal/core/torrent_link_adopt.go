package core

// Adoption ("Seed what I already have"): make qBittorrent seed files that already exist in
// the library instead of downloading them again, WITHOUT moving, renaming or writing any
// media file. Why it is safe (docs/TORRENTS.md, "Adoption"):
//
//   - The torrent's save path is chosen (new torrent) so that every adopted library file lies
//     under it; qBittorrent's renameFile is then called on the torrent's OWN entries only,
//     while no data exists for them (a new torrent added stopped, or an entry of a stopped
//     torrent whose file is missing on disk): libtorrent renames on disk only when the source
//     file exists, so the call only changes the entry name. GoonHub checks right before each
//     rename that nothing exists at the entry's current location, and refuses otherwise (a
//     rename onto an existing library file would replace it).
//   - The torrent never uses a separate download path (the "keep incomplete torrents in"
//     folder would make qBittorrent move the files on completion), and adoption is refused
//     while qBittorrent appends ".!qB" to incomplete files (it would rename the library file).
//   - Only the adopted files are wanted (priority > 0). qBittorrent then rechecks: it READS
//     the files and hashes the pieces. GoonHub starts the torrent only when the recheck found
//     100% of the wanted data: libtorrent then has nothing to download and only reads (seeds).
//     A boundary piece shared with a file that is not available fails the check, so the file
//     sharing it is not 100%: with "deselect failed" (default) such files are deselected and
//     the torrent seeds the rest; otherwise it stays stopped, and starting it would download
//     the missing pieces (writing into the existing files): GoonHub never does that itself.

import (
	"context"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
)

// TorrentAddModeSeedExisting is the id of the "Seed what I already have" start mode.
const TorrentAddModeSeedExisting = "seed_existing"

// TorrentAdoptionFile is one file the adoption points at a library file.
type TorrentAdoptionFile struct {
	Index      int     `json:"index"`
	Path       string  `json:"path"`
	SceneID    uint    `json:"scene_id"`
	SceneTitle *string `json:"scene_title,omitempty"`
	// Target is the library file (files:view_paths)
	Target *string `json:"target,omitempty"`
	// Rename: the torrent entry is renamed inside qBittorrent to point at the target
	Rename bool    `json:"rename"`
	Method string  `json:"method"`
	Level  *string `json:"level"`
}

// TorrentAdoptionSkip is a file the adoption leaves alone, and why.
type TorrentAdoptionSkip struct {
	Index  int    `json:"index"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// TorrentAdoptionPlan is the answer of POST /torrents/:id/adopt.
type TorrentAdoptionPlan struct {
	OK       bool                  `json:"ok"`
	Applied  bool                  `json:"applied"`
	Refusals []string              `json:"refusals"`
	Warnings []string              `json:"warnings"`
	SavePath *string               `json:"save_path,omitempty"`
	Files    []TorrentAdoptionFile `json:"files"`
	Skipped  []TorrentAdoptionSkip `json:"skipped"`
}

// States of a TorrentAdoptionStatus: checking while qBittorrent rechecks the files, then the result.
const (
	adoptionStateChecking = "checking"
	adoptionStateSeeding  = "seeding"
	adoptionStateStopped  = "stopped"
	adoptionStateFailed   = "failed"
)

// TorrentAdoptionStatus is the state of the last adoption of a torrent (Library tab).
type TorrentAdoptionStatus struct {
	State     string    `json:"state"` // checking, seeding, stopped, failed
	Message   string    `json:"message"`
	Adopted   []int     `json:"adopted"`
	Failed    []int     `json:"failed"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TorrentAdoptRequest is the body of POST /torrents/:id/adopt.
type TorrentAdoptRequest struct {
	DryRun bool `json:"dry_run"`
	// Start the torrent when the recheck finds 100% of the wanted data (default true)
	Start *bool `json:"start"`
	// DeselectFailed deselects the adopted files the recheck did not find complete (default true)
	DeselectFailed *bool `json:"deselect_failed"`
	// DeselectMissing deselects the missing files that cannot be adopted (default true)
	DeselectMissing *bool `json:"deselect_missing"`
}

// adoptionRename renames one torrent entry (paths relative to the save path).
type adoptionRename struct {
	Index    int
	From, To string
}

// adoptionEntry is a file of the torrent as the plan sees it.
type adoptionEntry struct {
	Index int
	// Path is the current name of the entry (relative to the save path)
	Path string
	Size int64
}

// adoptionInput is what planTorrentAdoption works on.
type adoptionInput struct {
	Entries []adoptionEntry
	Matches map[int]libraryMatch
	Mapper  *TorrentPathMapper
	// FixedSavePath is the save path of a torrent already in qBittorrent ("" = choose one)
	FixedSavePath string
	// Missing marks the entries without data at their location (existing torrent; nil for a
	// new torrent: every entry is without data)
	Missing map[int]bool
	// Exists tells whether a GoonHub path exists on disk
	Exists func(local string) bool
}

// adoptionPlanInternal is a computed adoption.
type adoptionPlanInternal struct {
	savePath      string
	storagePathID uint
	renames       []adoptionRename
	adopted       []int
	matches       map[int]libraryMatch
	files         []TorrentAdoptionFile
	skipped       []TorrentAdoptionSkip
	refusals      []string
	warnings      []string
}

func (p *adoptionPlanInternal) refuse(format string, args ...any) {
	p.refusals = append(p.refusals, fmt.Sprintf(format, args...))
}

// commonDir returns the deepest directory containing every path ("" when none: different
// roots).
func commonDir(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	common := strings.Split(path.Dir(paths[0]), "/")
	for _, p := range paths[1:] {
		parts := strings.Split(path.Dir(p), "/")
		n := 0
		for n < len(common) && n < len(parts) && common[n] == parts[n] {
			n++
		}
		common = common[:n]
	}
	dir := strings.Join(common, "/")
	if dir == "" && len(common) > 0 {
		return "/"
	}
	return dir
}

// relUnder returns p relative to root ("" when p is not strictly under root).
func relUnder(p, root string) string {
	if root == "/" {
		return strings.TrimPrefix(p, "/")
	}
	if !strings.HasPrefix(p, root+"/") {
		return ""
	}
	return strings.TrimPrefix(p, root+"/")
}

// validRelPath tells whether a relative entry path is safe for renameFile.
func validRelPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// planTorrentAdoption computes the save path and renames that point the torrent's entries at
// the library files, or the reasons it is not possible (pure but for Exists).
func planTorrentAdoption(in adoptionInput) *adoptionPlanInternal {
	p := &adoptionPlanInternal{matches: map[int]libraryMatch{}}
	entries := append([]adoptionEntry(nil), in.Entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Index < entries[j].Index })
	type cand struct {
		e    adoptionEntry
		m    libraryMatch
		qbit string
	}
	var cands []cand
	for _, e := range entries {
		m, ok := in.Matches[e.Index]
		if !ok {
			continue
		}
		if in.Missing != nil && !in.Missing[e.Index] {
			continue // the torrent has its data at its own location
		}
		skip := func(reason string) {
			p.skipped = append(p.skipped, TorrentAdoptionSkip{Index: e.Index, Path: e.Path, Reason: reason})
		}
		if m.Method != data.TorrentLinkPath && m.Level == "" {
			skip("not verified by its pieces (verify it first)")
			continue
		}
		if !in.Exists(m.Path) {
			skip("the library file is missing")
			continue
		}
		q, ok := in.Mapper.ToQbit(m.Path)
		if !ok {
			skip("the library file is not under a path mapped to qBittorrent")
			continue
		}
		cands = append(cands, cand{e: e, m: m, qbit: cleanSlashPath(q)})
	}
	if len(cands) == 0 {
		p.refuse("No file of this torrent can be seeded from the library")
		return p
	}

	save := ""
	if in.FixedSavePath != "" {
		save = cleanSlashPath(in.FixedSavePath)
		kept := cands[:0]
		for _, c := range cands {
			if relUnder(c.qbit, save) == "" {
				p.skipped = append(p.skipped, TorrentAdoptionSkip{Index: c.e.Index, Path: c.e.Path,
					Reason: "the library file is outside the torrent's save path (GoonHub never moves a torrent)"})
				continue
			}
			kept = append(kept, c)
		}
		cands = kept
		if len(cands) == 0 {
			p.refuse("The library files are outside the save path of this torrent: a single save path cannot cover them without moving the torrent")
			return p
		}
	} else {
		// the natural root: every file is where the torrent would put it under one root
		natural, consistent := "", true
		for _, c := range cands {
			if !strings.HasSuffix(c.qbit, "/"+c.e.Path) {
				consistent = false
				break
			}
			r := strings.TrimSuffix(c.qbit, "/"+c.e.Path)
			if r == "" {
				r = "/"
			}
			if natural == "" {
				natural = r
			} else if natural != r {
				consistent = false
				break
			}
		}
		if consistent && natural != "" {
			save = natural
		} else {
			qs := make([]string, len(cands))
			for i, c := range cands {
				qs[i] = c.qbit
			}
			save = commonDir(qs)
		}
		spIDs := map[uint]bool{}
		for _, c := range cands {
			if _, sp, ok := in.Mapper.ToLocal(c.qbit); ok {
				spIDs[sp] = true
			}
		}
		if len(spIDs) > 1 {
			p.refuse("The library files are under different storage paths: a single save path cannot cover them")
			return p
		}
	}
	_, spID, ok := in.Mapper.ToLocal(save)
	if save == "" || !ok {
		p.refuse("The library files are under different roots: no save path mapped to qBittorrent covers them all")
		return p
	}
	p.savePath, p.storagePathID = save, spID

	final := map[string]int{}
	adopted := map[int]bool{}
	for _, c := range cands {
		rel := relUnder(c.qbit, save)
		if !validRelPath(rel) {
			p.refuse("The library file of %q cannot be reached from the save path", c.e.Path)
			continue
		}
		if prev, dup := final[rel]; dup {
			p.refuse("Files %d and %d of the torrent would point at the same library file", prev, c.e.Index)
			continue
		}
		final[rel] = c.e.Index
		adopted[c.e.Index] = true
		if rel != c.e.Path {
			from, _, okFrom := in.Mapper.ToLocal(joinUnder(save, c.e.Path))
			if !okFrom {
				p.refuse("The current location of %q is not under a mapped path", c.e.Path)
				continue
			}
			if from != c.m.Path && in.Exists(from) {
				p.refuse("A file already exists at %q under the save path: renaming the entry would move it onto the library file", c.e.Path)
				continue
			}
			p.renames = append(p.renames, adoptionRename{Index: c.e.Index, From: c.e.Path, To: rel})
		}
		p.adopted = append(p.adopted, c.e.Index)
		p.matches[c.e.Index] = c.m
		level := (*string)(nil)
		if c.m.Level != "" {
			l := c.m.Level
			level = &l
		}
		target := c.m.Path
		p.files = append(p.files, TorrentAdoptionFile{Index: c.e.Index, Path: c.e.Path, SceneID: c.m.SceneID, Target: &target,
			Rename: rel != c.e.Path, Method: c.m.Method, Level: level})
	}
	// the other entries keep their place: they must not collide with an adopted target
	for _, e := range entries {
		if adopted[e.Index] {
			continue
		}
		if other, dup := final[e.Path]; dup {
			p.refuse("File %d of the torrent would point at the library file of file %d", e.Index, other)
			continue
		}
		final[e.Path] = e.Index
		if in.Missing == nil {
			if local, _, ok := in.Mapper.ToLocal(joinUnder(save, e.Path)); ok && in.Exists(local) {
				p.warnings = append(p.warnings, fmt.Sprintf("%q already exists under the save path and is not adopted: it stays deselected", e.Path))
			}
		}
	}
	if len(p.adopted) == 0 && len(p.refusals) == 0 {
		p.refuse("No file of this torrent can be seeded from the library")
	}
	return p
}

// view turns a plan into the API answer.
func (p *adoptionPlanInternal) view(access *UserAccess, titles map[uint]string) *TorrentAdoptionPlan {
	out := &TorrentAdoptionPlan{OK: len(p.refusals) == 0, Refusals: append([]string{}, p.refusals...), Warnings: append([]string{}, p.warnings...),
		Files: []TorrentAdoptionFile{}, Skipped: append([]TorrentAdoptionSkip{}, p.skipped...)}
	seePaths, seeScenes := access.Has(PermFilesViewPaths), access.Has(PermScenesView)
	if seePaths && p.savePath != "" {
		sp := p.savePath
		out.SavePath = &sp
	}
	for _, f := range p.files {
		if !seePaths {
			f.Target = nil
		}
		if seeScenes {
			if t, ok := titles[f.SceneID]; ok {
				title := t
				f.SceneTitle = &title
			}
		}
		out.Files = append(out.Files, f)
	}
	return out
}

func fileExists(local string) bool {
	_, err := os.Lstat(local)
	return err == nil
}

// checkAdoptionPrefs refuses an adoption while qBittorrent appends ".!qB" to incomplete files
// (it would rename the library files).
func checkAdoptionPrefs(ctx context.Context, client qbittorrent.Client) error {
	prefs, err := client.Preferences(ctx)
	if err != nil {
		return mapClientError(err)
	}
	if raw, ok := prefs["incomplete_files_ext"]; ok && strings.TrimSpace(string(raw)) == "true" {
		return apperrors.NewConflictError("torrent", "qBittorrent appends .!qB to incomplete files (Downloads > \"Append .!qB extension to incomplete files\"): it would rename the library files, turn it off to adopt files")
	}
	return nil
}

// seedExistingMode is the start mode "Seed what I already have" of the Add dialog.
func (s *TorrentLinkService) seedExistingMode() TorrentAddMode {
	return TorrentAddMode{
		ID:    TorrentAddModeSeedExisting,
		Label: "Seed what I already have",
		Description: "Select exactly the files already in the library and seed them from where they are: nothing is downloaded, " +
			"moved or renamed on disk. The torrent is checked first and started only if every selected file is complete.",
		Permission: PermTorrentsLink,
		Apply:      s.applySeedExisting,
		AfterAdd:   s.afterSeedExisting,
	}
}

// applySeedExisting plans the adoption of a torrent being added (before anything is sent).
func (s *TorrentLinkService) applySeedExisting(ctx context.Context, plan *TorrentAddPlan) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	if err := checkAdoptionPrefs(ctx, client); err != nil {
		return err
	}
	matches, ok := s.takeInspectMatches(plan.UserID, plan.TorrentID)
	if !ok {
		if matches, err = s.matchMetaToLibrary(ctx, plan.Meta, plan.SavePath, time.Minute); err != nil {
			return apperrors.NewInternalError("failed to look the files up in the library", err)
		}
	}
	entries := make([]adoptionEntry, len(plan.Meta.Files))
	for i, f := range plan.Meta.Files {
		entries[i] = adoptionEntry{Index: f.Index, Path: f.Path, Size: f.Size}
	}
	p := planTorrentAdoption(adoptionInput{Entries: entries, Matches: matches, Mapper: s.integration.Mapper(), Exists: fileExists})
	if len(p.refusals) > 0 {
		return apperrors.NewValidationError("Seed what I already have is not possible: " + strings.Join(p.refusals, "; "))
	}
	no := false
	plan.SavePath, plan.StoragePathID, plan.UseDownloadPath, plan.Start = p.savePath, p.storagePathID, &no, false
	for idx := range plan.Priorities {
		plan.Priorities[idx] = qbittorrent.PriorityDoNotDownload
	}
	for _, idx := range p.adopted {
		plan.Priorities[idx] = qbittorrent.PriorityNormal
	}
	s.mu.Lock()
	s.pendingAdopts[plan.TorrentID] = p
	s.mu.Unlock()
	return nil
}

// afterSeedExisting renames the entries (no data exists yet: the torrent was added stopped)
// and starts the recheck.
func (s *TorrentLinkService) afterSeedExisting(ctx context.Context, client qbittorrent.Client, plan *TorrentAddPlan) error {
	s.mu.Lock()
	p := s.pendingAdopts[plan.TorrentID]
	delete(s.pendingAdopts, plan.TorrentID)
	s.mu.Unlock()
	if p == nil {
		return fmt.Errorf("the adoption plan was lost: the torrent stays stopped")
	}
	dbID := uint(0)
	if row, err := s.torrents.GetByTorrentID(plan.TorrentID); err == nil && row != nil {
		dbID = row.ID
	}
	return s.renameAndRecheck(ctx, client, plan.TorrentID, dbID, p, true, true)
}

// renameAndRecheck applies the renames of a plan (checking right before each one that the
// entry has no file at its location), then asks qBittorrent to recheck and watches the end of
// the check.
func (s *TorrentLinkService) renameAndRecheck(ctx context.Context, client qbittorrent.Client, hash string, dbID uint, p *adoptionPlanInternal, start, deselectFailed bool) error {
	mapper := s.integration.Mapper()
	for _, r := range p.renames {
		from, _, ok := mapper.ToLocal(joinUnder(p.savePath, r.From))
		if !ok {
			return fmt.Errorf("the location of %q is not mapped: adoption stopped, the torrent stays stopped", r.From)
		}
		if m := p.matches[r.Index]; from != m.Path && fileExists(from) {
			return fmt.Errorf("a file appeared at %q: adoption stopped (nothing renamed), the torrent stays stopped", r.From)
		}
		if err := client.RenameFile(ctx, hash, r.From, r.To); err != nil {
			return fmt.Errorf("qBittorrent refused to rename %q: %w (the torrent stays stopped)", r.From, mapClientError(err))
		}
	}
	if err := client.Recheck(ctx, []string{hash}); err != nil {
		return fmt.Errorf("the recheck could not be started: %w", mapClientError(err))
	}
	s.mu.Lock()
	s.adoptions[hash] = &adoptionWatch{hash: hash, dbID: dbID, adopted: append([]int(nil), p.adopted...), matches: p.matches,
		start: start, deselectFailed: deselectFailed, requestedAt: s.now()}
	if dbID != 0 {
		s.adoptStatus[dbID] = &TorrentAdoptionStatus{State: adoptionStateChecking, Message: "qBittorrent is checking the library files",
			Adopted: append([]int{}, p.adopted...), Failed: []int{}, UpdatedAt: s.now()}
	}
	s.mu.Unlock()
	s.logger.Info("Torrent adoption: entries pointed at library files, recheck started", zap.String("torrent_id", hash),
		zap.Int("adopted", len(p.adopted)), zap.Int("renamed", len(p.renames)))
	s.integration.RequestSync()
	return nil
}

// adoptionWatch follows the recheck of an adopted torrent.
type adoptionWatch struct {
	hash           string
	dbID           uint
	adopted        []int
	matches        map[int]libraryMatch
	start          bool
	deselectFailed bool
	requestedAt    time.Time
	sawChecking    bool
	finalizing     bool
}

func isCheckingState(state string) bool {
	return strings.HasPrefix(state, "checking") || state == "moving" || state == "allocating"
}

// onStateChanged notes the checking states of the adopted torrents (a short check can start
// and end between two polls).
func (s *TorrentLinkService) onStateChanged(_ context.Context, lt *LiveTorrent, oldState string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, ok := s.adoptions[lt.ID()]; ok && (isCheckingState(oldState) || isCheckingState(lt.Info.State)) {
		w.sawChecking = true
	}
}

// checkAdoptions queues the finalization of the adoptions whose recheck ended.
func (s *TorrentLinkService) checkAdoptions(snap *TorrentSnapshot) {
	now := s.now()
	var ready []string
	s.mu.Lock()
	for hash, w := range s.adoptions {
		if w.finalizing {
			continue
		}
		lt, ok := snap.Torrent(hash)
		if !ok {
			if now.Sub(w.requestedAt) > time.Hour {
				delete(s.adoptions, hash)
			}
			continue
		}
		if w.dbID == 0 && lt.DBID != 0 {
			w.dbID = lt.DBID
			if _, has := s.adoptStatus[w.dbID]; !has {
				s.adoptStatus[w.dbID] = &TorrentAdoptionStatus{State: adoptionStateChecking, Message: "qBittorrent is checking the library files", Adopted: append([]int{}, w.adopted...), Failed: []int{}, UpdatedAt: now}
			}
		}
		if isCheckingState(lt.Info.State) {
			w.sawChecking = true
			continue
		}
		elapsed := now.Sub(w.requestedAt)
		if (w.sawChecking && elapsed > 2*time.Second) || elapsed > s.adoptSettle {
			w.finalizing = true
			ready = append(ready, hash)
		}
	}
	s.mu.Unlock()
	for _, hash := range ready {
		if !s.enqueue(linkJob{kind: linkJobFinalize, hash: hash}) {
			s.mu.Lock()
			if w, ok := s.adoptions[hash]; ok {
				w.finalizing = false
			}
			s.mu.Unlock()
		}
	}
}

// finalizeAdoption reads the result of the recheck: deselects the adopted files that are not
// complete (when asked), starts the torrent only when every wanted file is complete (nothing
// to download: libtorrent only reads), and records the verification of the adopted links.
func (s *TorrentLinkService) finalizeAdoption(ctx context.Context, hash string) {
	s.mu.Lock()
	w, ok := s.adoptions[hash]
	if ok {
		delete(s.adoptions, hash)
	}
	s.mu.Unlock()
	if !ok {
		return
	}
	status := &TorrentAdoptionStatus{Adopted: append([]int{}, w.adopted...), Failed: []int{}, UpdatedAt: s.now()}
	defer func() {
		if w.dbID != 0 {
			s.mu.Lock()
			s.adoptStatus[w.dbID] = status
			s.mu.Unlock()
		}
		s.logger.Info("Torrent adoption finished", zap.String("torrent_id", hash), zap.String("state", status.State), zap.String("message", status.Message))
	}()
	client := s.clientOrNil()
	if client == nil {
		status.State, status.Message = adoptionStateFailed, "the integration was disabled before the end of the check"
		return
	}
	files, err := client.Files(ctx, hash)
	if err != nil {
		status.State, status.Message = adoptionStateFailed, "could not read the result of the check: "+mapClientError(err).Error()
		return
	}
	progress := map[int]qbittorrent.TorrentFile{}
	for _, f := range files {
		progress[f.Index] = f
	}
	adopted := map[int]bool{}
	for _, idx := range w.adopted {
		adopted[idx] = true
		if progress[idx].Progress < 1 {
			status.Failed = append(status.Failed, idx)
		}
	}
	if len(status.Failed) > 0 && w.deselectFailed {
		if err := setPrioritiesChunked(ctx, client, hash, status.Failed, qbittorrent.PriorityDoNotDownload); err != nil {
			status.State, status.Message = adoptionStateFailed, "could not deselect the files that failed the check: "+mapClientError(err).Error()
			return
		}
		for _, idx := range status.Failed {
			f := progress[idx]
			f.Priority = qbittorrent.PriorityDoNotDownload
			progress[idx] = f
		}
	}
	wanted, complete := 0, true
	for _, f := range progress {
		if f.Priority == qbittorrent.PriorityDoNotDownload {
			continue
		}
		wanted++
		if f.Progress < 1 {
			complete = false
		}
	}
	s.recordAdoptedLinks(w, progress)
	switch {
	case wanted == 0:
		status.State, status.Message = adoptionStateStopped, "no adopted file passed the check: the torrent stays stopped"
	case !complete:
		status.State = adoptionStateStopped
		status.Message = "some wanted data is missing after the check: the torrent stays stopped (starting it would download the missing pieces into the existing files)"
	case !w.start:
		status.State, status.Message = adoptionStateStopped, "every wanted file is complete; start the torrent to seed it"
	default:
		if err := client.Start(ctx, []string{hash}); err != nil {
			status.State, status.Message = adoptionStateFailed, "every wanted file is complete but the torrent could not be started: "+mapClientError(err).Error()
			return
		}
		status.State, status.Message = adoptionStateSeeding, fmt.Sprintf("%d files verified by qBittorrent, seeding from the library", len(w.adopted)-len(status.Failed))
	}
	if len(status.Failed) > 0 {
		status.Message += fmt.Sprintf(" (%d adopted files failed the check", len(status.Failed))
		if w.deselectFailed {
			status.Message += " and were deselected"
		}
		status.Message += ")"
	}
	s.integration.RefreshFiles(hash)
	s.integration.RequestSync()
}

// recordAdoptedLinks links the adopted files that passed qBittorrent's check, at level full
// (qBittorrent hashed every piece of them).
func (s *TorrentLinkService) recordAdoptedLinks(w *adoptionWatch, progress map[int]qbittorrent.TorrentFile) {
	dbID := w.dbID
	if dbID == 0 {
		if row, err := s.torrents.GetByTorrentID(w.hash); err == nil && row != nil {
			dbID = row.ID
		}
	}
	if dbID == 0 {
		return
	}
	rows, err := s.repo.ListLinkFiles(dbID)
	if err != nil {
		return
	}
	full := data.TorrentLinkLevelFull
	var links []data.TorrentFileLink
	for _, r := range rows {
		m, ok := w.matches[r.FileIndex]
		if !ok || progress[r.FileIndex].Progress < 1 {
			continue
		}
		method := m.Method
		if method == "" {
			method = data.TorrentLinkPieces
		}
		links = append(links, data.TorrentFileLink{FileID: r.ID, SceneID: m.SceneID, Method: method, Level: &full, LinkedPath: m.Path})
	}
	if err := s.repo.SetLinks(links); err != nil {
		s.logger.Warn("Failed to record the adopted links", zap.Error(err))
	}
}

// adoptionStatus returns the state of the last adoption of a torrent.
func (s *TorrentLinkService) adoptionStatus(dbID uint) *TorrentAdoptionStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.adoptStatus[dbID]
	if !ok {
		return nil
	}
	out := *st
	return &out
}

// Adopt points the missing files of a torrent already in qBittorrent at the library files
// holding the same data (dry run: only the plan). The torrent must be stopped (or in error);
// its save path is never changed: the library files must lie under it.
func (s *TorrentLinkService) Adopt(ctx context.Context, access *UserAccess, id uint, req TorrentAdoptRequest) (*TorrentAdoptionPlan, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	row, err := s.resolveTorrent(id)
	if err != nil {
		return nil, err
	}
	lt, ok := s.integration.Snapshot().Torrent(row.TorrentID)
	if !ok {
		return nil, apperrors.NewConflictError("torrent", "this torrent is not in qBittorrent")
	}
	refused := func(reason string) *TorrentAdoptionPlan {
		return &TorrentAdoptionPlan{Refusals: []string{reason}, Warnings: []string{}, Files: []TorrentAdoptionFile{}, Skipped: []TorrentAdoptionSkip{}}
	}
	if !lt.Stopped() && !IsErrorState(lt.Info.State) {
		return refused("Stop the torrent first: entries are only pointed at library files while the torrent is stopped"), nil
	}
	if lt.Info.AutoTMM {
		return refused("This torrent is in automatic management mode: qBittorrent could move its files"), nil
	}
	if lt.Info.DownloadPath != "" && cleanSlashPath(lt.Info.DownloadPath) != cleanSlashPath(lt.Info.SavePath) {
		return refused("This torrent uses a separate download path for incomplete data: qBittorrent would move the files on completion"), nil
	}
	if err := checkAdoptionPrefs(ctx, client); err != nil {
		return refused(err.Error()), nil
	}
	if _, _, ok := s.integration.Mapper().ToLocal(lt.Info.SavePath); !ok {
		return refused("The save path of this torrent is not mapped to a storage path"), nil
	}
	files, err := client.Files(ctx, lt.ID())
	if err != nil {
		return nil, mapClientError(err)
	}
	links, err := s.repo.ListLinkFiles(row.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the torrent files", err)
	}
	linkByIndex := map[int]data.TorrentLinkFile{}
	for _, l := range links {
		linkByIndex[l.FileIndex] = l
	}
	mapper := s.integration.Mapper()
	missing := map[int]bool{}
	entries := make([]adoptionEntry, 0, len(files))
	matches := map[int]libraryMatch{}
	var toMatch []adoptionEntry
	for _, f := range files {
		e := adoptionEntry{Index: f.Index, Path: f.Name, Size: f.Size}
		entries = append(entries, e)
		local, _, ok := mapper.LocalFilePath(lt.Info.SavePath, f.Name)
		if !ok || fileExists(local) {
			continue
		}
		missing[f.Index] = true
		if l, ok := linkByIndex[f.Index]; ok && l.SceneID != nil && l.LinkedPath != nil && *l.LinkedPath != local {
			m := libraryMatch{Index: f.Index, SceneID: *l.SceneID, Path: *l.LinkedPath}
			if l.LinkMethod != nil {
				m.Method = *l.LinkMethod
			}
			if l.LinkLevel != nil {
				m.Level = *l.LinkLevel
			}
			if m.Method == data.TorrentLinkPath {
				m.Method = data.TorrentLinkManual // a path link elsewhere is not a proof of content
			}
			matches[f.Index] = m
			if m.Level != "" {
				continue
			}
		}
		toMatch = append(toMatch, e)
	}
	if len(missing) == 0 {
		return refused("No file of this torrent is missing: there is nothing to adopt"), nil
	}
	if len(toMatch) > 0 {
		meta, _ := s.loadMeta(row.ID)
		if meta != nil {
			s.matchMissing(ctx, meta, toMatch, matches)
		}
	}
	p := planTorrentAdoption(adoptionInput{Entries: entries, Matches: matches, Mapper: mapper, FixedSavePath: lt.Info.SavePath, Missing: missing, Exists: fileExists})
	var deselect []int
	if req.DeselectMissing == nil || *req.DeselectMissing {
		adoptedSet := map[int]bool{}
		for _, i := range p.adopted {
			adoptedSet[i] = true
		}
		for _, f := range files {
			if missing[f.Index] && !adoptedSet[f.Index] && f.Priority != qbittorrent.PriorityDoNotDownload {
				deselect = append(deselect, f.Index)
			}
		}
		if len(deselect) > 0 {
			p.warnings = append(p.warnings, fmt.Sprintf("%d missing files without a library copy will be deselected", len(deselect)))
		}
	}
	titles := s.planTitles(p)
	view := p.view(access, titles)
	if req.DryRun || !view.OK {
		return view, nil
	}
	var reselect []int
	for _, f := range files {
		for _, idx := range p.adopted {
			if f.Index == idx && f.Priority == qbittorrent.PriorityDoNotDownload {
				reselect = append(reselect, idx)
			}
		}
	}
	if len(reselect) > 0 {
		if err := setPrioritiesChunked(ctx, client, lt.ID(), reselect, qbittorrent.PriorityNormal); err != nil {
			return nil, mapClientError(err)
		}
	}
	if len(deselect) > 0 {
		if err := setPrioritiesChunked(ctx, client, lt.ID(), deselect, qbittorrent.PriorityDoNotDownload); err != nil {
			return nil, mapClientError(err)
		}
	}
	start := req.Start == nil || *req.Start
	deselectFailed := req.DeselectFailed == nil || *req.DeselectFailed
	if err := s.renameAndRecheck(ctx, client, lt.ID(), row.ID, p, start, deselectFailed); err != nil {
		return nil, apperrors.NewConflictError("torrent", err.Error())
	}
	view.Applied = true
	return view, nil
}

// matchMissing looks for library files (same size, sampled pieces) for missing entries.
func (s *TorrentLinkService) matchMissing(ctx context.Context, meta *torrentmeta.Torrent, entries []adoptionEntry, matches map[int]libraryMatch) {
	sizes := make([]int64, 0, len(entries))
	for _, e := range entries {
		sizes = append(sizes, e.Size)
	}
	candidates, err := s.repo.FindLibraryBySizes(sizes)
	if err != nil {
		return
	}
	bySize := map[int64][]data.LibraryFile{}
	for _, c := range candidates {
		bySize[c.Size] = append(bySize[c.Size], c)
	}
	vctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for _, e := range entries {
		mf, ok := metaFile(meta, e.Index)
		if !ok {
			continue
		}
		for i, c := range bySize[e.Size] {
			if i >= torrentLinkMaxCandidates || vctx.Err() != nil {
				break
			}
			res, err := s.verify(vctx, meta, mf, c.Path, false, nil)
			if err == nil && res.Match {
				matches[e.Index] = libraryMatch{Index: e.Index, SceneID: c.SceneID, Title: c.Title, Path: c.Path, Method: res.Method, Level: res.Level, IsCopy: c.IsCopy}
				break
			}
		}
	}
}

func (s *TorrentLinkService) planTitles(p *adoptionPlanInternal) map[uint]string {
	ids := make([]uint, 0, len(p.files))
	for _, f := range p.files {
		ids = append(ids, f.SceneID)
	}
	titles, err := s.repo.SceneTitles(ids)
	if err != nil {
		return map[uint]string{}
	}
	return titles
}
