// Package opencloudtest is a fake OpenCloud for tests: LibreGraph lists each account's spaces with
// the etag of their root, each space's files are a real WebDAV tree in memory whose files and
// folders carry etags that every write moves up to the root, and the WebDAV search-files REPORT
// answers like OpenCloud's own search with content extraction on. LibreGraph lists folders and
// looks items up by their path, and its follow and unfollow mark favorites, which the search finds
// by is:favorite. A DELETE keeps what it removes in the space's trash and a PUT keeps what it
// replaces as a version, both as WebDAV serves them. LibreGraph knows the accounts and groups, and
// shares files, folders and spaces with them or by links, tags them, which the accounts it reaches accept,
// decline and hide in their Shares space and are told of. Writes and shares are activities. The
// app provider has one office app. An account signs in with its app token by basic auth, or with a bearer token the
// trusted issuer made out for this cloud.
package opencloudtest

import (
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/webdav"
)

// Cloud is one OpenCloud of a few accounts.
type Cloud struct {
	mu       sync.Mutex
	tokens   map[string]string
	first    string
	spaces   []*space
	bearer   func(token string) (user string, ok bool)
	searches []string
	listed   map[string]int
	// favorites by the id of the file or folder
	favorites map[string]bool
	// versions by the id of the file, oldest first
	versions map[string][]version
	// keys counts the keys of trashed items, versions, shares and links
	keys   int
	grants []*grant
	// groups by their names, with the accounts in them
	groups map[string][]string
	// tags by the id of the file or folder
	tags map[string][]string
	// activities by the id of the item, oldest first
	activities map[string][]activity
	notices    []notice
	// processing are the ids of the files whose postprocessing runs, which OpenCloud gives out
	// only afterwards
	processing map[string]bool

	// Wrong counts the requests signed in otherwise or not at all.
	Wrong atomic.Int64
	// NoGraphSearch makes the fake an OpenCloud like 9.2.0, which has no LibreGraph search route.
	NoGraphSearch atomic.Bool
}

type space struct {
	owner, id, name, kind string
	fs                    webdav.FileSystem
	dav                   *webdav.Handler
	// etags of files and folders by their path, "/" being the root; a path not in here has 1
	etags map[string]int64
	trash []*deleted

	description   string
	quota         int64
	disabled      bool
	vault         bool
	readme, image string

	// a mountpoint, a folder others share with the user: base is the space the folder is in, dir
	// its path there, share the id a search's hit in it is under
	base       *space
	dir, share string
}

// New is a cloud of no spaces with the account user and its app token.
func New(user, token string) *Cloud {
	return &Cloud{tokens: map[string]string{user: token}, first: user, listed: map[string]int{}, favorites: map[string]bool{}, versions: map[string][]version{}, groups: map[string][]string{}, tags: map[string][]string{}, activities: map[string][]activity{}, processing: map[string]bool{}}
}

// Account adds the account user with its app token.
func (c *Cloud) Account(user, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.tokens[user] = token
}

// Revoke takes the app token of user away, as deleting it in OpenCloud does: a 401 from then on.
func (c *Cloud) Revoke(user string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.tokens, user)
}

// TrustBearer takes a bearer token when accept names its user.
func (c *Cloud) TrustBearer(accept func(token string) (user string, ok bool)) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.bearer = accept
}

// Space adds a space of the first account, see SpaceOf.
func (c *Cloud) Space(id, name, kind string, files map[string]string) error {
	return c.SpaceOf(c.first, id, name, kind, files)
}

// SpaceOf adds the space name of the drive type kind under id, which only owner sees, holding
// files by their paths.
func (c *Cloud) SpaceOf(owner, id, name, kind string, files map[string]string) error {
	mem := webdav.NewMemFS()
	for p, text := range files {
		if err := put(mem, p, text); err != nil {
			return err
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.spaces = append(c.spaces, &space{owner: owner, id: id, name: name, kind: kind, fs: mem, etags: map[string]int64{}, dav: &webdav.Handler{
		Prefix: "/dav/spaces/" + url.PathEscape(id), FileSystem: mem, LockSystem: webdav.NewMemLS(),
	}})

	return nil
}

// Vault makes the space id a vault, a project space the web app encrypts end to end.
func (c *Cloud) Vault(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, s := range c.spaces {
		if s.id == id {
			s.vault = true

			return nil
		}
	}

	return fmt.Errorf("no space %s", id)
}

// Put writes the file p into the space id as someone else would, moving the etags up to its root.
func (c *Cloud) Put(id, p, text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, s := range c.spaces {
		if s.id == id {
			s.moved(p)

			return put(s.fs, p, text)
		}
	}

	return fmt.Errorf("no space %s", id)
}

// Processing sets whether the postprocessing of the file p of the space id runs, as after an
// upload: a GET or HEAD of it is a 425 until it ends.
func (c *Cloud) Processing(id, p string, on bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.processing[fileID(id, path.Clean("/"+p))] = on
}

// Searches are the patterns of every search so far, in order.
func (c *Cloud) Searches() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]string(nil), c.searches...)
}

// Favorite reports whether the file or folder p of the space id is a favorite.
func (c *Cloud) Favorite(id, p string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.favorites[fileID(id, path.Clean("/"+p))]
}

// Listed is how often the folder p of the space id was listed by LibreGraph's children.
func (c *Cloud) Listed(id, p string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.listed[id+":"+path.Clean("/"+p)]
}

func (c *Cloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, ok := c.signedIn(r)
	if !ok {
		c.Wrong.Add(1)
		w.Header().Set("WWW-Authenticate", `Basic realm="opencloud"`)
		w.WriteHeader(http.StatusUnauthorized)

		return
	}

	mine, bases := c.spacesOf(user)
	reach := append(slices.Clone(mine), bases...)

	if c.people(w, r, user) || c.sharing(w, r, user) || c.tagging(w, r, reach) || c.noticed(w, r, user, bases) || c.apps(w, r, reach) || c.permissions(w, r, user, reach) || c.drive(w, r, user, mine) {
		return
	}

	if r.URL.Path == "/graph/v1.0/me/drives" {
		c.drives(w, mine)

		return
	}

	if rest, ok := strings.CutPrefix(r.URL.EscapedPath(), "/graph/v1.0/drives/"); ok && r.Method == http.MethodGet {
		// a declined share is no drive, but what is in it is still found by its id
		declined, of := c.declined(user)
		c.lookup(w, r, append(mine, declined...), append(reach, of...), rest)

		return
	}

	if id, ok := strings.CutPrefix(r.URL.Path, "/graph/v1.0/me/drive/items/"); ok && r.Method == http.MethodPost {
		c.follow(w, r, reach, strings.TrimSuffix(id, "/follow"), true)

		return
	}

	if id, ok := strings.CutPrefix(r.URL.Path, "/graph/v1.0/me/drive/following/"); ok && r.Method == http.MethodDelete {
		c.follow(w, r, reach, id, false)

		return
	}

	if rest, ok := strings.CutPrefix(r.URL.Path, "/dav/spaces/trash-bin/"); ok {
		c.trashBin(w, r, mine, strings.TrimSuffix(rest, "/"))

		return
	}

	if rest, ok := strings.CutPrefix(r.URL.Path, "/dav/meta/"); ok {
		// a share, one to edit too, lets see no versions in OpenCloud 9.2.0
		if _, _, ok := byID(bases, strings.SplitN(rest, "/", 2)[0]); ok {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		c.meta(w, r, mine, rest)

		return
	}

	if c.searched(w, r, mine) {
		return
	}

	for _, s := range mine {
		if r.URL.Path != s.dav.Prefix && !strings.HasPrefix(r.URL.Path, s.dav.Prefix+"/") {
			continue
		}

		p := path.Clean("/" + strings.TrimPrefix(r.URL.Path, s.dav.Prefix))

		switch r.Method {
		case "REPORT":
			// OpenCloud 9.2.0 finds nothing below a mountpoint's id
			if s.base != nil {
				c.search(w, r, nil)
			} else {
				c.search(w, r, []*space{s})
			}
		case methodPropfind:
			c.propfind(w, r, s, p)
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.get(w, r, s, p)
		case methodCopy:
			// golang.org/x/net/webdav copies within its own prefix only
			if to, q, ok := elsewhere(mine, s, r.Header.Get("Destination")); ok {
				c.copyAcross(w, r, s, p, to, q)
			} else {
				c.change(w, r, s, p)
			}
		case http.MethodDelete:
			o, q := s.origin(p)
			c.trash(r, o, q)
			c.change(w, r, s, p)
		case http.MethodPut:
			o, q := s.origin(p)
			c.keep(r, o, q)

			c.mu.Lock()
			c.record(o, q, "{user} added {resource} to {folder}", map[string]map[string]string{
				keyUser: {keyDisplayName: displayName(user)}, "resource": {keyName: path.Base(p)}, "folder": {keyName: s.name},
			})
			c.mu.Unlock()

			c.change(w, r, s, p)
		default:
			c.change(w, r, s, p)
		}

		return
	}

	w.WriteHeader(http.StatusNotFound)
}

// get answers a GET, HEAD or OPTIONS of p: its preview, a 425 while its postprocessing runs, or
// the space's WebDAV.
func (c *Cloud) get(w http.ResponseWriter, r *http.Request, s *space, p string) {
	c.mu.Lock()
	busy := c.processing[fileID(s.id, p)]
	c.mu.Unlock()

	switch {
	case r.URL.Query().Get("preview") == "1":
		c.preview(w, r, s, p)
	case busy && r.Method != http.MethodOptions:
		w.WriteHeader(http.StatusTooEarly)
	default:
		s.dav.ServeHTTP(w, r)
	}
}

// change lets the space's WebDAV change p, moving the etags of p and of a destination; a
// destination in another space is a 502, as OpenCloud answers a move across spaces.
func (c *Cloud) change(w http.ResponseWriter, r *http.Request, s *space, p string) {
	// golang.org/x/net/webdav answers a missing source of a move with 403, OpenCloud with 404
	if (r.Method == methodMove || r.Method == methodCopy) && !statOK(r.Context(), s.fs, p) {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	c.mu.Lock()
	s.moved(p)

	if dest, err := url.Parse(r.Header.Get("Destination")); err == nil && dest.Path != "" {
		s.moved(strings.TrimPrefix(dest.Path, s.dav.Prefix))
	}
	c.mu.Unlock()

	s.dav.ServeHTTP(w, r)
}

// elsewhere is the space other than s and the path there that a Destination names.
func elsewhere(spaces []*space, s *space, destination string) (*space, string, bool) {
	dest, err := url.Parse(destination)
	if err != nil {
		return nil, "", false
	}

	for _, to := range spaces {
		if q, ok := strings.CutPrefix(dest.Path, to.dav.Prefix+"/"); ok && to != s {
			return to, path.Clean("/" + q), true
		}
	}

	return nil, "", false
}

// copyAcross copies p of the space from to q of the space to, as a WebDAV COPY answers.
func (c *Cloud) copyAcross(w http.ResponseWriter, r *http.Request, from *space, p string, to *space, q string) {
	ctx := r.Context()

	_, err := to.fs.Stat(ctx, q)
	exists := err == nil

	switch {
	case !statOK(ctx, from.fs, p):
		w.WriteHeader(http.StatusNotFound)

		return
	case !statOK(ctx, to.fs, path.Dir(q)):
		w.WriteHeader(http.StatusConflict)

		return
	case exists && r.Header.Get("Overwrite") == "F":
		w.WriteHeader(http.StatusPreconditionFailed)

		return
	case exists:
		if err := to.fs.RemoveAll(ctx, q); err != nil {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}
	}

	if err := copyTree(ctx, from.fs, p, to.fs, q); err != nil {
		w.WriteHeader(http.StatusInternalServerError)

		return
	}

	c.mu.Lock()
	to.moved(q)
	c.mu.Unlock()

	if exists {
		w.WriteHeader(http.StatusNoContent)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
}

func statOK(ctx context.Context, mem webdav.FileSystem, p string) bool {
	_, err := mem.Stat(ctx, p)

	return err == nil
}

// copyTree copies the file or folder p of from to q of to.
func copyTree(ctx context.Context, from webdav.FileSystem, p string, to webdav.FileSystem, q string) error {
	info, err := from.Stat(ctx, p)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		text, err := readAll(ctx, from, p)
		if err != nil {
			return err
		}

		return put(to, q, text)
	}

	if err := to.Mkdir(ctx, q, 0o755); err != nil {
		return err
	}

	return walkFS(ctx, from, p, func(child string, info fs.FileInfo, err error) error {
		if err != nil || path.Dir(child) != p {
			return err
		}

		return copyTree(ctx, from, child, to, path.Join(q, info.Name()))
	})
}

// preview answers GET ?preview=1 of a PNG with a blank PNG that fits the box x by y as OpenCloud's
// fit processor makes it, never larger than the image; anything else has no preview, a 404.
func (c *Cloud) preview(w http.ResponseWriter, r *http.Request, s *space, p string) {
	text, err := readAll(r.Context(), s.fs, p)
	if err != nil || path.Ext(p) != ".png" {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	cfg, err := png.DecodeConfig(strings.NewReader(text))
	if err != nil {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	x, _ := strconv.Atoi(r.URL.Query().Get("x"))
	y, _ := strconv.Atoi(r.URL.Query().Get("y"))
	scale := min(float64(x)/float64(cfg.Width), float64(y)/float64(cfg.Height), 1)

	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, int(float64(cfg.Width)*scale), int(float64(cfg.Height)*scale)))); err != nil {
		w.WriteHeader(http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "image/png")
	// a broken write shows in the test as an image it did not get
	_, _ = w.Write(out.Bytes())
}

func (c *Cloud) signedIn(r *http.Request) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if user, pass, ok := r.BasicAuth(); ok {
		return user, c.tokens[user] != "" && c.tokens[user] == pass
	}

	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || c.bearer == nil {
		return "", false
	}

	return c.bearer(token)
}

// moved moves the etags of p and every folder above it; the caller holds c.mu.
func (s *space) moved(p string) {
	if s.base != nil {
		s.base.moved(path.Join(s.dir, p))

		return
	}

	for p = path.Clean("/" + p); ; p = path.Dir(p) {
		s.etags[p] = s.etag(p) + 1

		if p == "/" {
			return
		}
	}
}

func (s *space) etag(p string) int64 {
	if s.base != nil {
		return s.base.etag(path.Join(s.dir, p))
	}

	if n, ok := s.etags[p]; ok {
		return n
	}

	return 1
}

func (c *Cloud) drives(w http.ResponseWriter, spaces []*space) {
	c.mu.Lock()

	drives := make([]map[string]any, 0, len(spaces))
	for _, s := range spaces {
		if s.base != nil {
			drives = append(drives, s.mountpointJSON())
		} else {
			drives = append(drives, s.driveJSON())
		}
	}

	c.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{keyValue: drives})
}

// follow marks the item id of the spaces as a favorite, or unmarks it, as OpenCloud 9.0.0 does: an
// unfollow of what is no favorite fails with 500.
func (c *Cloud) follow(w http.ResponseWriter, r *http.Request, spaces []*space, id string, on bool) {
	known := false

	for _, s := range spaces {
		sid, h, ok := strings.Cut(id, "!")
		if p := unhex(h); ok && sid == s.id && p != "" {
			if _, err := s.fs.Stat(r.Context(), p); err == nil {
				known = true
			}
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	switch {
	case !known:
		w.WriteHeader(http.StatusBadRequest)
	case on:
		c.favorites[id] = true

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		// a broken write shows in the test as an answer it did not get
		_, _ = io.WriteString(w, `{"@libre.graph.me.following":true}`)
	case !c.favorites[id]:
		w.WriteHeader(http.StatusInternalServerError)
	default:
		delete(c.favorites, id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// lookup answers LibreGraph's GET of an item, by its path or id, and of the children of a folder;
// rest is the escaped path below /drives/. The children of a file are a 500, as in OpenCloud
// 9.0.0. What mine does not reach of the spaces reach is not found.
func (c *Cloud) lookup(w http.ResponseWriter, r *http.Request, mine, reach []*space, rest string) {
	s, p, children, ok := located(reach, rest)
	if !ok || !reaches(mine, s, p) {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	info, err := s.fs.Stat(r.Context(), p)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	var answer any

	switch {
	case !children:
		answer = c.item(s, p, info, strings.Contains(r.URL.Query().Get("$select"), "allowedValues"))
	case !info.IsDir():
		w.WriteHeader(http.StatusInternalServerError)

		return
	default:
		f, err := s.fs.OpenFile(r.Context(), p, os.O_RDONLY, 0)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}

		infos, err := f.Readdir(-1)
		if cerr := f.Close(); err == nil {
			err = cerr
		}

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}

		c.mu.Lock()
		c.listed[s.id+":"+p]++
		c.mu.Unlock()

		items := make([]map[string]any, 0, len(infos))
		for _, child := range infos {
			items = append(items, c.item(s, path.Join(p, child.Name()), child, false))
		}

		answer = map[string]any{keyValue: items}
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(answer); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// types are the MIME types OpenCloud gives the files of the tests, the same on every machine
var types = map[string]string{".md": "text/markdown", ".txt": "text/plain", ".png": "image/png", ".pdf": "application/pdf"}

// located is the space and path an escaped drive path of LibreGraph names, {id}/root:/<path>[:]
// or {id}/items/{item id}[:/<path>[:]], and whether it asks for the children with :/children or
// /children. A mountpoint's items are those of the shared folder's space, and as in OpenCloud
// 9.2.0 only the mountpoint's own id is an item of it, no path below its root.
func located(spaces []*space, rest string) (*space, string, bool, bool) {
	var (
		drive, owner, p string
		children        bool
	)

	if d, at, ok := strings.Cut(rest, "/root:"); ok {
		at, children = strings.CutSuffix(at, ":/children")
		at = strings.TrimSuffix(at, ":")

		// as in OpenCloud, a colon left in the path starts a suffix this does not know
		unescaped, err := url.PathUnescape(at)
		if err != nil || strings.Contains(at, ":") {
			return nil, "", false, false
		}

		drive, p = d, unescaped
	} else if d, escaped, ok := strings.Cut(rest, "/items/"); ok {
		escaped, children = strings.CutSuffix(escaped, "/children")
		escaped = strings.TrimSuffix(strings.TrimSuffix(escaped, ":/"), ":")
		escaped, below, _ := strings.Cut(escaped, ":/")

		item, err := url.PathUnescape(escaped)
		if err != nil {
			return nil, "", false, false
		}

		under, err := url.PathUnescape(below)
		if err != nil {
			return nil, "", false, false
		}

		if i := slices.IndexFunc(spaces, func(s *space) bool { return s.base != nil && s.id == item }); i >= 0 {
			m := spaces[i]

			id, err := url.PathUnescape(d)

			return m.base, path.Join(m.dir, under), children, err == nil && id == m.id
		}

		// an item id without a node is the top of its space
		var node string
		owner, node, _ = strings.Cut(item, "!")
		drive, p = d, "/"

		if node != "" {
			p = path.Join(unhex(node), under)
		}
	} else {
		return nil, "", false, false
	}

	id, err := url.PathUnescape(drive)
	i := slices.IndexFunc(spaces, func(s *space) bool { return s.id == id })

	if err != nil || i < 0 || p == "" || (owner != "" && owner != id) || spaces[i].base != nil {
		return nil, "", false, false
	}

	return spaces[i], path.Clean("/" + p), children, true
}

// item is the file or folder p of the space as LibreGraph writes it, with the user's permissions
// when they are asked for.
func (c *Cloud) item(s *space, p string, info fs.FileInfo, permissions bool) map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()

	it := map[string]any{
		"id": fileID(s.id, p), keyName: info.Name(), keyETag: fmt.Sprintf(`"%d"`, s.etag(p)),
		"lastModifiedDateTime": info.ModTime().UTC().Format(time.RFC3339Nano), keySize: info.Size(),
		keyWebURL: "https://cloud.example.com/f/" + url.PathEscape(fileID(s.id, p)),
	}

	switch {
	case p == "/":
		it["root"], it[keyName] = map[string]any{}, "."
	case info.IsDir():
		it["folder"] = map[string]any{}
	default:
		it["file"] = map[string]any{keyMIMEType: cmp.Or(types[path.Ext(p)], "application/octet-stream")}
	}

	if p != "/" {
		it[keyParent] = map[string]any{keyDriveID: s.id, keyDriveType: s.kind, keyPath: path.Dir(p)}
	}

	if permissions {
		it["@libre.graph.permissions.actions.allowedValues"] = []string{"libre.graph/driveItem/content/read", "libre.graph/driveItem/standard/delete", "libre.graph/driveItem/deleted/delete"}
	}

	if c.favorites[fileID(s.id, p)] {
		it["@libre.graph.me.following"] = true
	}

	if tags := c.tags[fileID(s.id, p)]; len(tags) > 0 {
		it["@libre.graph.tags"] = tags
	}

	return it
}

// fileID is the id of the file or folder p of the space id: the space's id and the path in hex.
func fileID(id, p string) string { return fmt.Sprintf("%s!%x", id, p) }

func unhex(h string) string {
	// a broken id is the empty path, which follow refuses
	p, _ := hex.DecodeString(h)

	return string(p)
}

// propfind answers a PROPFIND of depth 0, as gowebdav sends it before a write, with the properties
// it reads.
func (c *Cloud) propfind(w http.ResponseWriter, r *http.Request, s *space, p string) {
	info, err := s.fs.Stat(r.Context(), p)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	href := (&url.URL{Path: s.dav.Prefix + p}).EscapedPath()
	kind, size := "", fmt.Sprintf("<d:getcontentlength>%d</d:getcontentlength>", info.Size())

	if info.IsDir() {
		href, kind, size = strings.TrimSuffix(href, "/")+"/", "<d:collection/>", ""
	}

	c.mu.Lock()
	etag := s.etag(p)
	c.mu.Unlock()

	var out strings.Builder

	fmt.Fprintf(&out, `<?xml version="1.0" encoding="UTF-8"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>%s</d:href><d:propstat><d:prop>`+
		`<d:resourcetype>%s</d:resourcetype>%s<d:getlastmodified>%s</d:getlastmodified><d:getetag>"%d"</d:getetag></d:prop>`+
		`<d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`,
		escape(href), kind, size, info.ModTime().UTC().Format(http.TimeFormat), etag)

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	// a broken write shows in the test as an answer it did not get
	_, _ = io.WriteString(w, out.String())
}

var (
	namePattern    = regexp.MustCompile(`name:"\*([^"]*)\*"`)
	contentPattern = regexp.MustCompile(`content:"([^"]*)"`)
	// a word of the search tool, by name or text; every one must match
	wordPattern = regexp.MustCompile(`\(name:"\*([^"]*)\*" OR content:"([^"]*)"\)`)
)

// search answers a search-files REPORT in the spaces: a file matches when its name holds the name
// term or its text the content term, in any case; with is:favorite only a favorite does, and every
// favorite when there is no other term. A query that ends on an operator or leaves a
// parenthesis open is refused, in OpenCloud's words.
func (c *Cloud) search(w http.ResponseWriter, r *http.Request, spaces []*space) {
	var rep struct {
		Search struct {
			Pattern string `xml:"pattern"`
			Limit   int    `xml:"limit"`
		} `xml:"search"`
	}

	if err := xml.NewDecoder(r.Body).Decode(&rep); err != nil || rep.Search.Pattern == "" {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	rep.Search.Pattern, spaces = within(rep.Search.Pattern, spaces)
	rep.Search.Pattern, spaces = without(rep.Search.Pattern, spaces)

	c.mu.Lock()
	c.searches = append(c.searches, rep.Search.Pattern)
	c.mu.Unlock()

	if q := strings.TrimSpace(rep.Search.Pattern); strings.HasSuffix(q, " AND") || strings.Count(q, "(") != strings.Count(q, ")") {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		// as OpenCloud answers it, a broken write shows in the test as an answer it did not get
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><d:error xmlns:d="DAV:" xmlns:s="http://sabredav.org/ns">`+
			`<s:exception>Sabre\DAV\Exception\BadRequest</s:exception><s:message>error: bad request: invalid query syntax at 1:20</s:message></d:error>`)

		return
	}

	c.mu.Lock()
	m := matcher{limit: rep.Search.Limit, favorites: map[string]bool{}}
	for id := range c.favorites {
		m.favorites[id] = true
	}
	c.mu.Unlock()

	m.terms(rep.Search.Pattern)

	m.out.WriteString(`<?xml version="1.0" encoding="UTF-8"?><d:multistatus xmlns:d="DAV:" xmlns:oc="http://owncloud.org/ns">`)

	for _, s := range spaces {
		walk := func(p string, info fs.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}

			return m.match(r.Context(), s, p, info)
		}

		if err := walkFS(r.Context(), s.fs, "/", walk); err != nil {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}
	}

	m.out.WriteString(`</d:multistatus>`)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	// a broken write shows in the test as results it did not get
	_, _ = io.WriteString(w, m.out.String())
}

// word is a term of the search, found in a name or a text.
type word struct{ name, content string }

// matcher writes the search's results as it walks the spaces, and keeps them for the Graph
// search, which answers them as JSON.
type matcher struct {
	words         []word
	onlyFavorites bool
	// every file matches, as mediatype:file does
	every        bool
	favorites    map[string]bool
	limit, found int
	out          strings.Builder
	hits         []result
}

// result is one file a search matched.
type result struct {
	space      *space
	path       string
	size       int64
	favorite   bool
	highlights string
}

// terms takes the words and is:favorite of the pattern.
func (m *matcher) terms(pattern string) {
	m.onlyFavorites = strings.Contains(pattern, "is:favorite")

	for _, g := range wordPattern.FindAllStringSubmatch(pattern, -1) {
		m.words = append(m.words, word{strings.ToLower(g[1]), strings.ToLower(g[2])})
	}

	if len(m.words) > 0 {
		return
	}

	var w word

	if g := namePattern.FindStringSubmatch(pattern); g != nil {
		w.name = strings.ToLower(g[1])
	}

	if g := contentPattern.FindStringSubmatch(pattern); g != nil {
		w.content = strings.ToLower(g[1])
	}

	if w != (word{}) {
		m.words = []word{w}
	}
}

func (m *matcher) match(ctx context.Context, s *space, p string, info fs.FileInfo) error {
	if m.limit > 0 && m.found >= m.limit {
		return nil
	}

	text, err := readAll(ctx, s.fs, p)
	if err != nil {
		return err
	}

	o, q := s.origin(p)
	favorite := m.favorites[fileID(o.id, q)]
	name, text := strings.ToLower(info.Name()), strings.ToLower(text)
	// OpenCloud marks every word it finds in the text
	var marks []string

	for _, w := range m.words {
		byName := w.name != "" && strings.Contains(name, w.name)
		byText := w.content != "" && strings.Contains(text, w.content)

		if !byName && !byText {
			return nil
		}

		if byText {
			marks = append(marks, "<mark>"+w.content+"</mark>")
		}
	}

	highlights := strings.Join(marks, " ")

	if (len(m.words) == 0 && !m.onlyFavorites && !m.every) || (m.onlyFavorites && !favorite) {
		return nil
	}

	m.found++
	href := (&url.URL{Path: "/dav/spaces/" + cmp.Or(s.share, s.id) + p}).EscapedPath()
	m.hits = append(m.hits, result{space: s, path: p, size: info.Size(), favorite: favorite, highlights: highlights})

	fmt.Fprintf(&m.out, `<d:response><d:href>%s</d:href><d:propstat><d:prop><oc:name>%s</oc:name><d:getcontentlength>%d</d:getcontentlength>`+
		`<d:resourcetype></d:resourcetype><oc:fileid>%s</oc:fileid><oc:favorite>%s</oc:favorite><oc:score>1</oc:score><oc:highlights>%s</oc:highlights>`+
		`</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`,
		escape(href), escape(info.Name()), info.Size(), escape(fileID(o.id, q)), flag(favorite), escape(highlights))

	return nil
}

// searched answers a search over every space, LibreGraph's or the WebDAV REPORT.
func (c *Cloud) searched(w http.ResponseWriter, r *http.Request, mine []*space) bool {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/graph/v1beta1/search/query":
		if c.NoGraphSearch.Load() {
			http.NotFound(w, r)

			return true
		}

		c.graphSearch(w, r, mine)
	case r.Method == "REPORT" && r.URL.Path == "/dav/spaces/":
		c.search(w, r, mine)
	default:
		return false
	}

	return true
}

var (
	scopePattern   = regexp.MustCompile(`^scope:"([^"]+)" AND \((.*)\)$`)
	withinPattern  = regexp.MustCompile(`^rootid:"([^"]+)" AND path:"\./([^"]+)/\*" AND \((.*)\)$`)
	withoutPattern = regexp.MustCompile(`^\((.*)\)((?: AND NOT rootid:"[^"]+")+)$`)
)

// within is the pattern behind its rootid and path terms, and the mountpoints of the folder they name.
func within(pattern string, spaces []*space) (string, []*space) {
	g := withinPattern.FindStringSubmatch(pattern)
	if g == nil {
		return pattern, spaces
	}

	return g[3], slices.DeleteFunc(slices.Clone(spaces), func(s *space) bool {
		// OpenCloud takes the wildcard ? in a path too
		same, err := path.Match("/"+g[2], s.dir)

		return err != nil || !same || s.base == nil || s.base.id != g[1]
	})
}

// without is the pattern before its NOT rootid terms, and the spaces they leave.
func without(pattern string, spaces []*space) (string, []*space) {
	g := withoutPattern.FindStringSubmatch(pattern)
	if g == nil {
		return pattern, spaces
	}

	kept := make([]*space, 0, len(spaces))

	for _, s := range spaces {
		if !strings.Contains(g[2], `"`+s.id+`"`) {
			kept = append(kept, s)
		}
	}

	return g[1], kept
}

// graphSearch answers LibreGraph's POST /v1beta1/search/query like search does the REPORT: the
// scope term names the space, the rest is the pattern. The aggregations it serves are what the
// tests ask for: buckets of "name" by file, with "size" summed below them, and "size" as a metric.
func (c *Cloud) graphSearch(w http.ResponseWriter, r *http.Request, spaces []*space) {
	var body struct {
		Requests []struct {
			Query struct {
				QueryString string `json:"queryString"`
			} `json:"query"`
			From int `json:"from"`
			Size int `json:"size"`
			Sort []struct {
				Name       string `json:"name"`
				Descending bool   `json:"isDescending"`
			} `json:"sortProperties"`
			Aggregations []aggregation `json:"aggregations"`
		} `json:"requests"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Requests) != 1 {
		graphError(w, http.StatusBadRequest, "invalid body schema definition")

		return
	}

	req := body.Requests[0]
	pattern := strings.TrimSpace(req.Query.QueryString)

	if g := scopePattern.FindStringSubmatch(pattern); g != nil {
		pattern = g[2]
		// a mountpoint is a scope since the OpenCloud after 9.3.0
		spaces = slices.DeleteFunc(slices.Clone(spaces), func(s *space) bool { return s.id != g[1] })
	}

	pattern, spaces = without(pattern, spaces)

	if pattern == "" {
		graphError(w, http.StatusBadRequest, "the query is empty")

		return
	}

	if why := refused(req.Aggregations); why != "" {
		graphError(w, http.StatusBadRequest, why)

		return
	}

	c.mu.Lock()
	c.searches = append(c.searches, pattern)
	c.mu.Unlock()

	if strings.HasSuffix(pattern, " AND") || strings.Count(pattern, "(") != strings.Count(pattern, ")") {
		graphError(w, http.StatusBadRequest, "error: bad request: invalid query syntax at 1:20")

		return
	}

	c.mu.Lock()
	m := matcher{favorites: map[string]bool{}, every: pattern == "mediatype:file"}
	for id := range c.favorites {
		m.favorites[id] = true
	}
	c.mu.Unlock()

	m.terms(pattern)

	for _, s := range spaces {
		walk := func(p string, info fs.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}

			return m.match(r.Context(), s, p, info)
		}

		if err := walkFS(r.Context(), s.fs, "/", walk); err != nil {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}
	}

	for _, by := range req.Sort {
		var less func(a, b result) int

		switch by.Name {
		case keyName:
			less = func(a, b result) int { return strings.Compare(path.Base(a.path), path.Base(b.path)) }
		case keySize:
			less = func(a, b result) int { return cmp.Compare(a.size, b.size) }
		default:
			// a facet's field orders nothing here, the fake's files have none
			if strings.Contains(by.Name, ".") {
				continue
			}

			graphError(w, http.StatusBadRequest, fmt.Sprintf("field %q is not sortable; sortable are scalar hit fields such as name, size, lastModifiedDateTime, mimeType or photo.takenDateTime", by.Name))

			return
		}

		slices.SortStableFunc(m.hits, func(a, b result) int {
			if by.Descending {
				return less(b, a)
			}

			return less(a, b)
		})
	}

	hits := make([]map[string]any, 0, len(m.hits))

	for i, h := range m.hits {
		if i < req.From || len(hits) >= req.Size {
			continue
		}

		// a hit in a mountpoint has the id it has in its owner's space
		o, q := h.space.origin(h.path)
		id := fileID(o.id, q)

		resource := map[string]any{
			"id": id, keyName: path.Base(h.path), keySize: h.size,
			"file":            map[string]any{keyMIMEType: "text/plain"},
			"parentReference": map[string]any{"driveId": h.space.id, "path": path.Dir(h.path)},
		}

		if h.favorite {
			resource["@libre.graph.me.following"] = true
		}

		c.mu.Lock()
		if tags := c.tags[id]; len(tags) > 0 {
			resource["@libre.graph.tags"] = slices.Clone(tags)
		}
		c.mu.Unlock()

		hits = append(hits, map[string]any{"hitId": id, "rank": i + 1, "summary": h.highlights, "resource": resource})
	}

	container := map[string]any{"total": len(m.hits), "moreResultsAvailable": req.From+len(hits) < len(m.hits), "hits": hits}
	if len(req.Aggregations) > 0 {
		container["aggregations"] = aggregate(req.Aggregations, m.hits)
	}

	writeJSON(w, http.StatusOK, map[string]any{"value": []any{map[string]any{"hitsContainers": []any{container}}}})
}

// aggregation is a LibreGraph aggregationOption as the fake reads it.
type aggregation struct {
	Field  string `json:"field"`
	Metric *struct {
		Kind string `json:"kind"`
	} `json:"@libre.graph.metricDefinition"`
	Buckets *struct {
		Ranges []json.RawMessage `json:"ranges"`
	} `json:"bucketDefinition"`
	Sub []aggregation `json:"@libre.graph.subAggregations"`
}

// refused is why Graph refuses the aggregations, empty when it takes them: a field is spelled like
// the driveItem's property or is a facet's, and a date field is aggregated by ranges only.
func refused(aggs []aggregation) string {
	for _, a := range aggs {
		switch a.Field {
		case keyName, keySize, keyMIMEType, "@libre.graph.tags":
		case "lastModifiedDateTime", "photo.takenDateTime":
			if a.Metric == nil && (a.Buckets == nil || len(a.Buckets.Ranges) == 0) {
				return fmt.Sprintf("terms aggregation is not supported on date field %q; use bucketDefinition.ranges", a.Field)
			}
		default:
			if !strings.Contains(a.Field, ".") {
				return fmt.Sprintf("unknown aggregation field %q", a.Field)
			}
		}

		if why := refused(a.Sub); why != "" {
			return why
		}
	}

	return ""
}

// aggregate answers the aggregations over the hits: "name" buckets by file name, "size" sums the
// sizes; any other field answers no buckets.
func aggregate(aggs []aggregation, hits []result) []map[string]any {
	out := make([]map[string]any, 0, len(aggs))

	for _, a := range aggs {
		if a.Metric != nil {
			var sum float64
			for _, h := range hits {
				sum += float64(h.size)
			}

			out = append(out, map[string]any{"field": a.Field, "@libre.graph.metric": map[string]any{"kind": a.Metric.Kind, "value": sum}})

			continue
		}

		buckets := []map[string]any{}

		if a.Field == keyName {
			for _, h := range hits {
				b := map[string]any{"key": path.Base(h.path), "count": 1}
				if len(a.Sub) > 0 {
					b["@libre.graph.subAggregations"] = aggregate(a.Sub, []result{h})
				}

				buckets = append(buckets, b)
			}
		}

		out = append(out, map[string]any{"field": a.Field, "buckets": buckets})
	}

	return out
}

// put writes text to p in mem, creating its folders.
func put(mem webdav.FileSystem, p, text string) error {
	ctx := context.Background()
	dir := "/"

	for part := range strings.SplitSeq(strings.Trim(path.Dir(p), "/"), "/") {
		if part == "" || part == "." {
			continue
		}

		dir = path.Join(dir, part)
		if err := mem.Mkdir(ctx, dir, 0o755); err != nil && !os.IsExist(err) {
			return err
		}
	}

	f, err := mem.OpenFile(ctx, p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	if _, err := io.WriteString(f, text); err != nil {
		_ = f.Close() // the write's error is the one that counts

		return err
	}

	return f.Close()
}

// walkFS calls fn for every file and folder under dir.
func walkFS(ctx context.Context, mem webdav.FileSystem, dir string, fn func(string, fs.FileInfo, error) error) error {
	f, err := mem.OpenFile(ctx, dir, os.O_RDONLY, 0)
	if err != nil {
		return err
	}

	infos, err := f.Readdir(-1)
	if cerr := f.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		return err
	}

	for _, info := range infos {
		p := path.Join(dir, info.Name())
		if err := fn(p, info, nil); err != nil {
			return err
		}

		if info.IsDir() {
			if err := walkFS(ctx, mem, p, fn); err != nil {
				return err
			}
		}
	}

	return nil
}

func readAll(ctx context.Context, mem webdav.FileSystem, p string) (string, error) {
	f, err := mem.OpenFile(ctx, p, os.O_RDONLY, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()

	b, err := io.ReadAll(f)

	return string(b), err
}

func flag(on bool) string {
	if on {
		return "1"
	}

	return "0"
}

func escape(s string) string {
	var b strings.Builder
	// escaping into a strings.Builder does not fail
	_ = xml.EscapeText(&b, []byte(s))

	return b.String()
}
