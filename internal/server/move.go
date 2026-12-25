package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bxker/vesta/internal/account"
	"github.com/bxker/vesta/internal/household"
	"github.com/bxker/vesta/internal/statefile"
	"github.com/bxker/vesta/internal/store"
)

/* Moving a readable household to encryption, and back (docs/encryption.md, "Moving").

The server can't seal anything, so a device does the work, and the server keeps it safe:
a backup first, then no writes until the move is done or cancelled, then a sealed copy kept
apart (Staging) while the device checks every document and photo in it against the
original, then one switch. For 14 days a device can go back the same way, with readable
copies of everything as it is by then. */

const backFor = 14 * 24 * time.Hour

const (
	copying = "copying"
	back    = "back"
)

// paused says whether a route is held while the household moves.
func paused(m household.Move, route string) bool {
	switch m.Phase {
	case copying:
		return route == "doc" || route == "assets"
	case back:
		return route == "sealed" || route == "assets" || route == "notify"
	}
	return false
}

// photoIDs lists the photos kept with one of these extensions.
func photoIDs(hm *household.Home, exts ...string) []string {
	out := []string{}
	entries, _ := os.ReadDir(hm.Assets)
	for _, e := range entries {
		id, ext, _ := strings.Cut(e.Name(), ".")
		if blobID.MatchString(id) && slices.Contains(exts, "."+ext) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func readableExts() []string {
	var out []string
	for _, ext := range imageExt {
		out = append(out, ext)
	}
	return out
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func (s *Server) moving(w http.ResponseWriter, r *http.Request, me account.Session, h account.Household, hm *household.Home, route string) {
	m := hm.Move()
	if route == "" && r.Method == http.MethodGet {
		out := map[string]any{"phase": m.Phase, "started": m.Started, "switched": m.Switched, "docs": hm.Count(), "staged": hm.Staging.Count(),
			"photos": photoIDs(hm, readableExts()...), "sealedPhotos": photoIDs(hm, sealedExt), "backups": s.Backups != nil}
		if h.Encrypted && m.Switched > 0 {
			out["backUntil"] = time.UnixMilli(m.Switched).Add(backFor).UnixMilli()
		}
		sendJSON(w, 200, out)
		return
	}
	if !s.accounts.IsOwner(me.Account, h.ID) {
		refuse(w, 403, "permission_denied", "Only an owner of the household can move it.")
		return
	}
	now := time.Now()
	wrong := func(why string) { refuse(w, 409, "move", why) }
	switch {
	case route == "start" && r.Method == http.MethodPost:
		switch {
		case h.Encrypted:
			wrong("This household is encrypted already.")
		case m.Phase != "":
			wrong("A move has started already: continue it, or cancel it.")
		case s.Backups == nil:
			wrong("Backups aren't set up on this server (VESTA_BACKUP_DIR), so nothing could be put back.")
		default:
			if err := s.Backups.Now("before-encryption", now); err != nil {
				log.Println("move: backup failed:", err)
				refuse(w, 500, "unavailable", "The backup didn't work, so nothing was moved.")
				return
			}
			hm.Staging.Replace(nil)
			removePhotos(hm, photoIDs(hm, sealedExt), sealedExt) // from a move that was cancelled
			s.setMove(w, hm, household.Move{Phase: copying, Started: now.UnixMilli(), By: me.Account})
		}
	case route == "back/start" && r.Method == http.MethodPost:
		switch {
		case !h.Encrypted || m.Switched == 0:
			wrong("This household didn't move to encryption here.")
		case m.Phase != "":
			wrong("A move has started already: continue it, or cancel it.")
		case now.Sub(time.UnixMilli(m.Switched)) > backFor:
			wrong("It's more than 14 days since this household moved to encryption.")
		default:
			hm.Staging.Replace(nil)
			s.setMove(w, hm, household.Move{Phase: back, Started: now.UnixMilli(), By: me.Account, Switched: m.Switched})
		}
	case route == "cancel" && r.Method == http.MethodPost:
		if m.Phase == "" {
			wrong("Nothing is moving.")
			return
		}
		hm.Staging.Replace(nil)
		if m.Phase == copying {
			removePhotos(hm, photoIDs(hm, sealedExt), sealedExt)
		}
		s.setMove(w, hm, household.Move{Switched: m.Switched})
	case route == "all" && r.Method == http.MethodGet:
		sendJSON(w, 200, map[string]any{"docs": hm.Staging.All()})
	case route == "doc" && r.Method == http.MethodPut && m.Phase == copying:
		// A sealed copy, under its name, at version 1.
		name := r.URL.Query().Get("name")
		raw, ok := jsonBody(w, r, sealedMost+1024)
		if !ok {
			return
		}
		var in struct{ Text string }
		if !sealedName.MatchString(name) || json.Unmarshal(raw, &in) != nil || len(in.Text) > sealedMost || !sealedText.MatchString(in.Text) {
			refuse(w, 400, "invalid_argument", "not a sealed document")
			return
		}
		data, _ := json.Marshal(struct {
			V    int    `json:"v"`
			Text string `json:"text"`
		}{1, in.Text})
		s.stage(w, hm, "sealed/"+name, data)
	case route == "doc" && r.Method == http.MethodPut && m.Phase == back:
		// A readable copy, under its path.
		dp := r.URL.Query().Get("path")
		raw, ok := jsonBody(w, r, store.MaxDoc+1024)
		if !ok {
			return
		}
		data, err := store.Object(raw)
		if !store.ValidPath(dp) || err != nil || len(data) > store.MaxDoc {
			refuse(w, 400, "invalid_argument", "not a document")
			return
		}
		s.stage(w, hm, dp, data)
	case route == "photo" && r.Method == http.MethodGet && m.Phase != "":
		// The copy, for the device to check: sealed (to encryption) or readable (back).
		id, exts := r.URL.Query().Get("id"), map[string]string{"application/octet-stream": sealedExt}
		if m.Phase == back {
			exts = imageExt
		}
		for ct, ext := range exts {
			if b, err := os.ReadFile(filepath.Join(hm.Assets, id+ext)); blobID.MatchString(id) && err == nil {
				w.Header().Set("Content-Type", ct)
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Write(b)
				return
			}
		}
		text(w, 404, "Not found")
	case route == "photo" && r.Method == http.MethodPost && m.Phase != "":
		s.stagePhoto(w, r, hm, m.Phase)
	case route == "switch" && r.Method == http.MethodPost && m.Phase == copying:
		var in struct{ Names, Photos []string }
		if !read(w, r, &in) {
			return
		}
		var staged []string
		for k := range hm.Staging.All() {
			staged = append(staged, strings.TrimPrefix(k, "sealed/"))
		}
		readable := photoIDs(hm, readableExts()...)
		switch {
		case !sameSet(in.Names, staged) || len(staged) != hm.Count():
			wrong("The sealed copy doesn't hold every document yet.")
		case !sameSet(in.Photos, readable) || len(intersect(readable, photoIDs(hm, sealedExt))) != len(readable):
			wrong("The sealed copy doesn't hold every photo yet.")
		default:
			s.switchTo(w, h, hm, true, "readable-before-encryption.json", household.Move{Switched: now.UnixMilli()})
		}
	case route == "back/switch" && r.Method == http.MethodPost && m.Phase == back:
		var in struct{ Paths, Photos []string }
		if !read(w, r, &in) {
			return
		}
		var staged []string
		for k := range hm.Staging.All() {
			staged = append(staged, k)
		}
		have := photoIDs(hm, readableExts()...)
		switch {
		case !sameSet(in.Paths, staged):
			wrong("The readable copy doesn't hold every document yet.")
		case len(intersect(in.Photos, have)) != len(in.Photos):
			wrong("The readable copy doesn't hold every photo yet.")
		default:
			s.switchTo(w, h, hm, false, "sealed-before-going-back.json", household.Move{})
		}
	default:
		refuse(w, 404, "not_found", "no such route, or not at this point of the move")
	}
}

func intersect(a, b []string) []string {
	var out []string
	for _, x := range a {
		if slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}

func (s *Server) setMove(w http.ResponseWriter, hm *household.Home, m household.Move) {
	if err := hm.SetMove(m); err != nil {
		log.Println("move:", err)
		refuse(w, 500, "unavailable", "couldn't save where the move is")
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "phase": m.Phase})
}

func (s *Server) stage(w http.ResponseWriter, hm *household.Home, path string, data json.RawMessage) {
	if _, _, err := hm.Staging.Put(path, data); err != nil {
		refuse(w, 507, "quota_exceeded", err.Error())
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

// stagePhoto keeps a sealed copy of a photo (to encryption) or a readable one (back), under
// the photo's own id, next to the original.
func (s *Server) stagePhoto(w http.ResponseWriter, r *http.Request, hm *household.Home, phase string) {
	id, ct := r.URL.Query().Get("id"), contentType(r)
	ext := sealedExt
	if phase == back {
		ext = imageExt[ct]
	} else if ct != "application/octet-stream" {
		ext = ""
	}
	if !blobID.MatchString(id) || ext == "" {
		refuse(w, 400, "invalid_argument", "bad photo id or type")
		return
	}
	if phase == back && len(intersect([]string{id}, photoIDs(hm, readableExts()...))) > 0 || phase == copying && len(intersect([]string{id}, photoIDs(hm, sealedExt))) > 0 {
		refuse(w, 409, "exists", "that photo is copied already")
		return
	}
	b, ok := body(w, r, maxAsset)
	if !ok {
		return
	}
	if len(b) == 0 {
		refuse(w, 400, "invalid_request", "empty")
		return
	}
	err := os.MkdirAll(hm.Assets, 0o755)
	if err == nil {
		err = statefile.WriteAtomic(filepath.Join(hm.Assets, id+ext), b, 0o644)
	}
	if err != nil {
		log.Println("move: photo not saved:", err)
		refuse(w, 500, "unavailable", "could not save the photo")
		return
	}
	sendJSON(w, 200, map[string]bool{"ok": true})
}

func removePhotos(hm *household.Home, ids []string, ext string) {
	for _, id := range ids {
		if err := os.Remove(filepath.Join(hm.Assets, id+ext)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Println("move:", err)
		}
	}
}

// switchTo puts the checked copy in place, keeps what was there in a file of its own, and
// marks the household. Open browsers are dropped, so they load again as it now is.
func (s *Server) switchTo(w http.ResponseWriter, h account.Household, hm *household.Home, encrypted bool, keep string, after household.Move) {
	was, err := statefile.Marshal(map[string]any{"v": 1, "docs": hm.All()})
	if err == nil {
		err = statefile.WriteAtomic(filepath.Join(hm.Dir, keep), was, 0o600)
	}
	if err != nil {
		log.Println("move: couldn't keep the old copy:", err)
		refuse(w, 500, "unavailable", "couldn't keep a copy of the household as it is, so nothing was switched")
		return
	}
	if err := s.accounts.SetEncrypted(h.ID, encrypted); err != nil {
		fail(w, err)
		return
	}
	hm.Replace(hm.Staging.All())
	hm.Staging.Replace(nil)
	s.setMove(w, hm, after)
	log.Printf("move: household %s is now encrypted: %v", h.ID, encrypted)
}
