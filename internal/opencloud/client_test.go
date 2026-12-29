package opencloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud/opencloudtest"
)

const (
	token   = "app-token-4711"
	driveID = "1284d238-aa92-42ce-bdc4-0b0000009157$a6f3-11ef-c42"
)

// cloud is a fake OpenCloud of the user alice with her personal space and the project space Docs.
func cloud(t *testing.T) (*opencloudtest.Cloud, string) {
	t.Helper()

	c := opencloudtest.New("alice", token)
	if err := c.Space("personal", "Alice", "personal", map[string]string{"/mine.md": "Alice's own note."}); err != nil {
		t.Fatal(err)
	}

	if err := c.Space(driveID, "Docs", "project", map[string]string{
		"/restore.md":        "# Restore\n\nRun lark restore --snapshot ID.",
		"/guides/install.md": "Install with apt install larkspur-agent.",
	}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)

	return c, srv.URL
}

func client(t *testing.T, url, tok string) *Client {
	t.Helper()

	cloud, err := New(Config{URL: url})
	if err != nil {
		t.Fatal(err)
	}

	c, err := cloud.AppToken("alice", Secret(tok))
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestASpaceIsFoundByNameOrID(t *testing.T) {
	_, url := cloud(t)
	c := client(t, url, token)

	for _, ref := range []string{"Docs", "docs", driveID} {
		if sp, err := c.Space(t.Context(), ref); err != nil || sp.ID != driveID || sp.Type != "project" {
			t.Errorf("%s: %+v %v", ref, sp, err)
		}
	}

	if _, err := c.Space(t.Context(), "Nope"); !errors.Is(err, ErrSpaceNotFound) || !strings.Contains(err.Error(), `no space named "Nope"`) {
		t.Errorf("a missing space: %v", err)
	}
}

func TestTwoSpacesOfOneNameAreToldApartByID(t *testing.T) {
	fake := opencloudtest.New("alice", token)
	for _, id := range []string{"a$1", "b$2"} {
		if err := fake.Space(id, "Docs", "project", nil); err != nil {
			t.Fatal(err)
		}
	}

	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	c := client(t, srv.URL, token)
	if _, err := c.Space(t.Context(), "Docs"); !errors.Is(err, ErrSpaceNotFound) || !strings.Contains(err.Error(), "a$1, b$2") {
		t.Errorf("an ambiguous name: %v", err)
	}

	if sp, err := c.Space(t.Context(), "b$2"); err != nil || sp.ID != "b$2" {
		t.Errorf("by id: %+v %v", sp, err)
	}
}

func TestARefusedTokenIsSaid(t *testing.T) {
	_, url := cloud(t)
	c := client(t, url, "wrong")

	if _, err := c.Spaces(t.Context()); !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "refused the app token of alice") {
		t.Errorf("spaces: %v", err)
	}

	sp := Space{ID: driveID, Name: "Docs"}
	if _, err := c.List(t.Context(), sp, ""); !errors.Is(err, ErrRefused) {
		t.Errorf("list: %v", err)
	}

	if _, err := c.Read(t.Context(), sp, "restore.md"); !errors.Is(err, ErrRefused) {
		t.Errorf("read: %v", err)
	}

	if _, err := c.Search(t.Context(), &sp, Query{KQL: `name:"*restore*"`, Size: 5}); !errors.Is(err, ErrRefused) {
		t.Errorf("search: %v", err)
	}
}

func TestAPathOutsideTheSpaceIsRefused(t *testing.T) {
	for p, want := range map[string]string{"": "", "/": "", "guides/": "guides", "/a/./b/../c.md": "a/c.md", "a/../b": "b"} {
		if got, err := Clean(p); err != nil || got != want {
			t.Errorf("%q: %q %v", p, got, err)
		}
	}

	for _, p := range []string{"..", "../secret.md", "/../../etc/passwd", "a/../../b", "a\x00b"} {
		if got, err := Clean(p); !errors.Is(err, ErrOutsideSpace) {
			t.Errorf("%q: %q %v", p, got, err)
		}
	}

	_, url := cloud(t)
	c := client(t, url, token)
	sp := Space{ID: driveID, Name: "Docs"}

	if _, err := c.Read(t.Context(), sp, "../personal/mine.md"); !errors.Is(err, ErrOutsideSpace) {
		t.Errorf("read: %v", err)
	}

	if err := c.Write(t.Context(), sp, "../x.md", []byte("x")); !errors.Is(err, ErrOutsideSpace) {
		t.Errorf("write: %v", err)
	}

	if _, err := c.Read(t.Context(), sp, "nope.md"); !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), `"nope.md" is not in the space Docs`) {
		t.Errorf("a missing file: %v", err)
	}
}

func TestAFileIsWrittenListedReadAndFound(t *testing.T) {
	fake, url := cloud(t)
	c := client(t, url, token)
	sp := Space{ID: driveID, Name: "Docs"}

	if err := c.Write(t.Context(), sp, "notes/2026/case-17.md", []byte("Restore failed at step two.")); err != nil {
		t.Fatal(err)
	}

	entries, err := c.List(t.Context(), sp, "notes/2026")
	if err != nil || len(entries) != 1 || entries[0].Path != "notes/2026/case-17.md" || entries[0].Size != 27 {
		t.Fatalf("list %+v %v", entries, err)
	}

	if _, err := c.List(t.Context(), sp, "notes/2026/case-17.md"); !errors.Is(err, ErrNotAFolder) || !strings.Contains(err.Error(), "is a file in the space Docs") {
		t.Errorf("a file listed %v", err)
	}

	if _, err := c.List(t.Context(), sp, "notes/nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing folder listed %v", err)
	}

	if b, err := c.Read(t.Context(), sp, "/notes/2026/case-17.md"); err != nil || string(b) != "Restore failed at step two." {
		t.Errorf("read %q %v", b, err)
	}

	res, err := c.Search(t.Context(), &sp, Query{KQL: `(name:"*restore*" OR content:"restore")`, Size: 10})
	hits := res.Hits
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}
	for _, h := range hits {
		got[h.Path] = true
	}

	if len(hits) != 2 || !got["restore.md"] || !got["notes/2026/case-17.md"] || hits[0].Space != driveID || hits[0].SpaceName != "Docs" {
		t.Errorf("hits %+v", hits)
	}

	if s := fake.Searches(); len(s) != 1 || s[0] != `(name:"*restore*" OR content:"restore")` {
		t.Errorf("patterns %q", s)
	}
}

func TestASearchWithoutASpaceLooksInAllOfThem(t *testing.T) {
	_, url := cloud(t)
	c := client(t, url, token)

	res, err := c.Search(t.Context(), nil, Query{KQL: `(name:"*o*" OR content:"own note")`, Size: 10})
	hits := res.Hits
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, h := range hits {
		got[h.SpaceName+":"+h.Path] = h.Space
	}

	if len(got) != 2 || got["Alice:mine.md"] != "personal" || got["Docs:restore.md"] != driveID {
		t.Errorf("hits %+v", hits)
	}
}

func TestAHitCarriesItsTags(t *testing.T) {
	_, url := cloud(t)
	c := client(t, url, token)
	sp := Space{ID: driveID, Name: "Docs"}

	if _, err := c.Tag(t.Context(), sp, "restore.md", []string{"howto"}); err != nil {
		t.Fatal(err)
	}

	res, err := c.Search(t.Context(), &sp, Query{KQL: `name:"*restore*"`, Size: 5})
	if err != nil || len(res.Hits) != 1 || !slices.Equal(res.Hits[0].Tags, []string{"howto"}) {
		t.Errorf("hits %+v %v", res.Hits, err)
	}
}

func TestTheWebDAVSearchFindsInOneSpaceOrAll(t *testing.T) {
	_, url := cloud(t)
	c := client(t, url, token)
	sp := Space{ID: driveID, Name: "Docs"}

	hits, err := c.SearchDAV(t.Context(), &sp, `(name:"*restore*" OR content:"restore")`, 10)
	if err != nil || len(hits) != 1 || hits[0].Path != "restore.md" || hits[0].Space != driveID {
		t.Errorf("in the space %+v %v", hits, err)
	}

	hits, err = c.SearchDAV(t.Context(), nil, `(name:"*o*" OR content:"own note")`, 10)
	if err != nil || len(hits) != 2 {
		t.Errorf("in every space %+v %v", hits, err)
	}

	_, err = c.SearchDAV(t.Context(), &sp, `(mediatype:document`, 10)
	if !errors.Is(err, ErrBadQuery) {
		t.Errorf("refused: %v", err)
	}
}

func TestAHitLinksToTheWebAddressOfItsSpace(t *testing.T) {
	// the fake's web address is https://cloud.example.com, its own a loopback one
	_, url := cloud(t)
	c := client(t, url, token)

	sp, err := c.Space(t.Context(), "Docs")
	if err != nil {
		t.Fatal(err)
	}

	for _, in := range []*Space{nil, &sp} {
		found, err := c.Search(t.Context(), in, Query{KQL: `(name:"*restore*" OR content:"restore")`, Size: 10})
		if err != nil {
			t.Fatal(err)
		}

		dav, err := c.SearchDAV(t.Context(), in, `(name:"*restore*" OR content:"restore")`, 10)
		if err != nil {
			t.Fatal(err)
		}

		for _, hits := range [][]Hit{found.Hits, dav} {
			if len(hits) != 1 || !strings.HasPrefix(hits[0].Link, "https://cloud.example.com/f/") {
				t.Errorf("in %v: %+v", in, hits)
			}
		}
	}
}

func TestAnOpenCloudWithoutGraphSearchIsSaid(t *testing.T) {
	fake, url := cloud(t)
	fake.NoGraphSearch.Store(true)
	c := client(t, url, token)

	if _, err := c.Search(t.Context(), nil, Query{KQL: "a", Size: 1}); !errors.Is(err, ErrNoGraphSearch) {
		t.Errorf("search: %v", err)
	}

	if hits, err := c.SearchDAV(t.Context(), nil, `name:"*restore*"`, 10); err != nil || len(hits) != 1 {
		t.Errorf("the WebDAV search %+v %v", hits, err)
	}
}

func TestASearchResultOfAnotherSpaceIsDropped(t *testing.T) {
	for href, want := range map[string]string{
		"/dav/spaces/" + driveID + "/guides/install.md":                    "guides/install.md",
		"/remote.php/dav/spaces/" + driveID + "/a%20b.md":                  "a b.md",
		"/dav/spaces/" + strings.ReplaceAll(driveID, "$", "%24") + "/x.md": "x.md",
		"/dav/spaces/" + driveID + "!node/y.md":                            "y.md",
		// the space itself
		"/dav/spaces/" + driveID: "",
	} {
		if got, ok := inSpace(href, Space{ID: driveID}); got != want || !ok {
			t.Errorf("%s: %q %v", href, got, ok)
		}
	}

	for _, href := range []string{
		"/dav/spaces/other$space/z.md",
		"/dav/spaces/other$space",
		"/dav/spaces/" + driveID + "!node",
		"/dav/spaces/" + driveID + "/../other/z.md",
	} {
		if got, ok := inSpace(href, Space{ID: driveID}); ok {
			t.Errorf("%s: %q", href, got)
		}
	}
}

func TestAFolderSharedWithAnotherIsWorkedIn(t *testing.T) {
	fake := opencloudtest.New("alice", token)
	fake.Account("bob", "bob-"+token)

	// ItemByID takes an id of OpenCloud's, <storage>$<space>!<node>
	if err := fake.Space("alice$personal", "Alice", "personal", nil); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	url := srv.URL

	cloud, err := New(Config{URL: url})
	if err != nil {
		t.Fatal(err)
	}

	bob, err := cloud.AppToken("bob", Secret("bob-"+token))
	if err != nil {
		t.Fatal(err)
	}

	sharedFolderIsWorkedIn(t, client(t, url, token), bob, true)
}

// OpenCloud names a hit in a folder shared with the user <storage>!<share>, without the space of
// the mountpoint's id <storage>$<space>!<share>.
func TestASearchResultInASharedFolderIsTheMountpoints(t *testing.T) {
	mount := Space{ID: "a0ca$a0ca!f394:eaaa:3d40", Type: "mountpoint", shared: &sharedFolder{drive: "f394$eaaa", id: "f394$eaaa!fa48", path: "trip"}}

	for href, want := range map[string]string{
		"/dav/spaces/a0ca%21f394:eaaa:3d40/plan.md":   "plan.md",
		"/dav/spaces/a0ca!f394:eaaa:3d40/sub/note.md": "sub/note.md",
		// the shared folder itself
		"/dav/spaces/a0ca%21f394:eaaa:3d40": "",
	} {
		if got, ok := inSpace(href, mount); got != want || !ok {
			t.Errorf("%s: %q %v", href, got, ok)
		}
	}

	for _, href := range []string{
		"/dav/spaces/a0ca!f394:eaaa:9999/plan.md",
		"/dav/spaces/a0ca!f394:eaaa:9999",
		"/dav/spaces/a0ca$a0ca!f394:eaaa:3d40/plan.md",
		"/dav/spaces/f394$eaaa/trip/plan.md",
	} {
		if got, ok := inSpace(href, mount); ok {
			t.Errorf("%s: %q", href, got)
		}
	}
}

// What is found elsewhere takes no place in the limit of a WebDAV search in a shared folder.
func TestASearchInASharedFolderCountsOnlyItsHits(t *testing.T) {
	fake, url := cloud(t)
	fake.Account("bob", "bob-"+token)

	c := client(t, url, token)
	sp := Space{ID: driveID, Name: "Docs"}

	server, err := New(Config{URL: url})
	if err != nil {
		t.Fatal(err)
	}

	bob, err := server.AppToken("bob", Secret("bob-"+token))
	if err != nil {
		t.Fatal(err)
	}

	them, err := bob.Me(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// the fake walks the mountpoints in their order, so the hits of the first come first
	for _, dir := range []string{"first", `the "second" (2)`} {
		if err := c.Write(t.Context(), sp, dir+"/plan.md", []byte("x")); err != nil {
			t.Fatal(err)
		}

		if _, err := c.Share(t.Context(), sp, dir, []Person{them.Person}, "can edit", time.Time{}); err != nil {
			t.Fatal(err)
		}
	}

	mount, err := bob.Space(t.Context(), `the "second" (2)`)
	if err != nil {
		t.Fatal(err)
	}

	hits, err := bob.SearchDAV(t.Context(), &mount, `name:"*plan*"`, 1)
	if err != nil || len(hits) != 1 || hits[0].Space != mount.ID || hits[0].Path != "plan.md" {
		t.Errorf("found %+v, %v", hits, err)
	}
}

// An item of a shared folder is placed in the mountpoint that shows it, with the path below the folder.
func TestAnItemOfASharedFolderIsPlacedInTheMountpoint(t *testing.T) {
	mount := Space{ID: "a0ca$a0ca!f394:eaaa:3d40", Name: "trip", Type: "mountpoint", shared: &sharedFolder{drive: "f394$eaaa", id: "f394$eaaa!fa48", path: "trip"}}
	spaces := []Space{{ID: driveID, Name: "Docs"}, mount}
	_, node, _ := strings.Cut(driveID, "$")

	for _, c := range []struct {
		drive, p, id, space, want string
		ok                        bool
	}{
		{driveID, "a.md", "x", driveID, "a.md", true},
		// a search names a space itself by its name in the space
		{driveID, "Docs", driveID + "!" + node, driveID, "", true},
		{"f394$eaaa", "trip/sub/note.md", "y", mount.ID, "sub/note.md", true},
		{"f394$eaaa", "trip", "f394$eaaa!fa48", mount.ID, "", true},
		{"a0ca$a0ca", "", mount.ID, mount.ID, "", true},
		// a search names the shared folder itself by its name in the mountpoint
		{mount.ID, "trip", "f394$eaaa!fa48", mount.ID, "", true},
		{mount.ID, "sub/note.md", "y", mount.ID, "sub/note.md", true},
		{"f394$eaaa", "trips/plan.md", "z", "", "", false},
		{"f394$eaaa", "other/plan.md", "z", "", "", false},
	} {
		sp, p, ok := placed(spaces, c.drive, c.p, c.id)
		if ok != c.ok || sp.ID != c.space || p != c.want {
			t.Errorf("%s %s: %s %q %v", c.drive, c.p, sp.ID, p, ok)
		}
	}
}

func TestARefusedQueryIsSaidWithOpenCloudsReason(t *testing.T) {
	_, url := cloud(t)
	c := client(t, url, token)
	sp := Space{ID: driveID, Name: "Docs"}

	_, err := c.Search(t.Context(), &sp, Query{KQL: `(mediatype:document`, Size: 10})
	if !errors.Is(err, ErrBadQuery) || err.Error() != "OpenCloud refused the query (mediatype:document: invalid query syntax at 1:20" {
		t.Errorf("refused: %v", err)
	}

	if _, err := c.Search(t.Context(), nil, Query{KQL: " ", Size: 10}); !errors.Is(err, ErrBadQuery) {
		t.Errorf("empty: %v", err)
	}
}

// The fake answers a second unfollow with 500 as OpenCloud 9.0.0 does, so removing twice proves the
// favorite is looked up first.
func TestAFavoriteIsMarkedFoundAndUnmarkedTwiceOver(t *testing.T) {
	fake, url := cloud(t)
	c := client(t, url, token)
	sp := Space{ID: driveID, Name: "Docs"}

	for range 2 {
		if err := c.Favorite(t.Context(), sp, "guides/install.md", true); err != nil {
			t.Fatal(err)
		}
	}

	res, err := c.Search(t.Context(), nil, Query{KQL: "is:favorite", Size: 10})
	hits := res.Hits
	if err != nil || len(hits) != 1 || hits[0].Path != "guides/install.md" || !hits[0].Favorite || !fake.Favorite(driveID, "guides/install.md") {
		t.Errorf("the favorites %+v %v", hits, err)
	}

	// the flag is the hit's own, whatever the query asks for
	res, err = c.Search(t.Context(), &sp, Query{KQL: "mediatype:file", Size: 50})
	if err != nil || len(res.Hits) < 2 {
		t.Fatalf("every file %+v %v", res.Hits, err)
	}

	for _, h := range res.Hits {
		if h.Favorite != (h.Path == "guides/install.md") {
			t.Errorf("%s a favorite: %v", h.Path, h.Favorite)
		}
	}

	for range 2 {
		if err := c.Favorite(t.Context(), sp, "/guides/install.md", false); err != nil {
			t.Fatal(err)
		}
	}

	if fake.Favorite(driveID, "guides/install.md") {
		t.Error("still a favorite")
	}

	// a colon in a name would end the path of LibreGraph's lookup unescaped
	if err := fake.Put(driveID, "/notes/a b:c.md", "x"); err != nil {
		t.Fatal(err)
	}

	if err := c.Favorite(t.Context(), sp, "notes/a b:c.md", true); err != nil || !fake.Favorite(driveID, "notes/a b:c.md") {
		t.Errorf("a name with a colon: %v", err)
	}

	if err := c.Favorite(t.Context(), sp, "guides/missing.md", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing file: %v", err)
	}

	if err := c.Favorite(t.Context(), sp, "../x", true); !errors.Is(err, ErrOutsideSpace) {
		t.Errorf("outside: %v", err)
	}
}

func TestNoRequestLeavesTheConfiguredOpenCloud(t *testing.T) {
	var elsewhere atomic.Int64

	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		elsewhere.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(other.Close)

	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(redirecting.Close)

	c := client(t, redirecting.URL, token)
	sp := Space{ID: driveID, Name: "Docs"}

	if _, err := c.Spaces(t.Context()); !errors.Is(err, ErrForeignOrigin) {
		t.Errorf("spaces: %v", err)
	}

	if _, err := c.Read(t.Context(), sp, "a.md"); !errors.Is(err, ErrForeignOrigin) {
		t.Errorf("read: %v", err)
	}

	if _, err := c.Search(t.Context(), &sp, Query{KQL: "a", Size: 1}); !errors.Is(err, ErrForeignOrigin) {
		t.Errorf("search: %v", err)
	}

	if n := elsewhere.Load(); n != 0 {
		t.Errorf("%d requests reached another host", n)
	}
}

func TestNoAppsAndNoTagsAreEmptyLists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)

	c := client(t, srv.URL, token)

	if apps, err := c.Apps(t.Context()); err != nil || apps == nil {
		t.Errorf("apps %#v: %v", apps, err)
	}

	if tags, err := c.Tags(t.Context()); err != nil || tags == nil {
		t.Errorf("tags %#v: %v", tags, err)
	}
}

func TestAnAppIsNamedByTheStartOnlyItHas(t *testing.T) {
	fake, _ := cloud(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/list" {
			fake.ServeHTTP(w, r)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"mime-types": [{"ext": "md", "app_providers": [{"name": "Collabora"}, {"name": "CollaboraOnline"}, {"name": "OnlyOffice"}]}]}`))
	}))
	t.Cleanup(srv.Close)

	c := client(t, srv.URL, token)
	sp := Space{ID: driveID, Name: "Docs"}

	for app, want := range map[string]string{"only": "app=OnlyOffice", "collabora": "app=Collabora&"} {
		if link, err := c.OpenInApp(t.Context(), sp, "restore.md", app); err != nil || !strings.Contains(link, want) {
			t.Errorf("%s opens at %q: %v", app, link, err)
		}
	}

	if _, err := c.OpenInApp(t.Context(), sp, "restore.md", "coll"); !errors.Is(err, ErrNotFound) ||
		!strings.Contains(err.Error(), `"coll" could be Collabora or CollaboraOnline`) {
		t.Errorf("a start two apps have: %v", err)
	}
}

func TestTheTokenNeverPrints(t *testing.T) {
	c := client(t, "https://cloud.example.com", token)
	secret := Secret(token)

	b, err := json.Marshal(struct{ Token Secret }{secret})
	if err != nil {
		t.Fatal(err)
	}

	var logged strings.Builder
	slog.New(slog.NewTextHandler(&logged, nil)).Info("client", "client", c, "token", secret)

	for _, s := range []string{fmt.Sprintf("%+v %#v %s %v", c, c, secret, secret), fmt.Sprintf("%#v", secret), string(b), logged.String()} {
		if strings.Contains(s, token) {
			t.Errorf("the token printed: %s", s)
		}
	}
}

func TestTheETagsMoveWithAWriteUpToTheRootOfItsSpaceOnly(t *testing.T) {
	_, url := cloud(t)
	c := client(t, url, token)
	docs := Space{ID: driveID, Name: "Docs"}

	roots := func() map[string]string {
		t.Helper()

		spaces, err := c.Spaces(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		out := map[string]string{}
		for _, s := range spaces {
			out[s.ID] = s.ETag
		}

		return out
	}

	folders := func() map[string]string {
		t.Helper()

		entries, err := c.List(t.Context(), docs, "")
		if err != nil {
			t.Fatal(err)
		}

		out := map[string]string{}
		for _, e := range entries {
			out[e.Path] = e.ETag
		}

		return out
	}

	before, top := roots(), folders()
	if before[driveID] == "" || top["guides"] == "" || top["restore.md"] == "" {
		t.Fatalf("no etags: %v %v", before, top)
	}

	if err := c.Write(t.Context(), docs, "guides/new.md", []byte("new")); err != nil {
		t.Fatal(err)
	}

	after, moved := roots(), folders()
	if after[driveID] == before[driveID] || after["personal"] != before["personal"] {
		t.Errorf("root etags before %v, after the write %v", before, after)
	}

	if moved["guides"] == top["guides"] || moved["restore.md"] != top["restore.md"] {
		t.Errorf("etags before %v, after the write %v", top, moved)
	}
}

func TestTheHeadOfAFileIsRead(t *testing.T) {
	_, url := cloud(t)
	c := client(t, url, token)
	docs := Space{ID: driveID, Name: "Docs"}

	if b, err := c.Head(t.Context(), docs, "restore.md", 9); err != nil || string(b) != "# Restore" {
		t.Errorf("head %q %v", b, err)
	}

	if b, err := c.Head(t.Context(), docs, "restore.md", 1<<10); err != nil || !strings.HasSuffix(string(b), "--snapshot ID.") {
		t.Errorf("a head past the end %q %v", b, err)
	}
}

func TestAFileStillProcessedIsSaid(t *testing.T) {
	fake, url := cloud(t)
	c := client(t, url, token)
	docs := Space{ID: driveID, Name: "Docs"}

	fake.Processing(driveID, "restore.md", true)

	if _, err := c.Read(t.Context(), docs, "restore.md"); !errors.Is(err, ErrProcessing) || !strings.Contains(err.Error(), "still processing \"restore.md\" in the space Docs") {
		t.Errorf("read: %v", err)
	}

	if _, err := c.Head(t.Context(), docs, "restore.md", 9); !errors.Is(err, ErrProcessing) {
		t.Errorf("head: %v", err)
	}

	fake.Processing(driveID, "restore.md", false)

	if b, err := c.Read(t.Context(), docs, "restore.md"); err != nil || !strings.HasPrefix(string(b), "# Restore") {
		t.Errorf("read once processed %q %v", b, err)
	}
}

func TestABearerTokenSignsIn(t *testing.T) {
	fake, url := cloud(t)
	fake.TrustBearer(func(tok string) (string, bool) { return "alice", tok == "for-opencloud" })

	cl, err := New(Config{URL: url})
	if err != nil {
		t.Fatal(err)
	}

	if spaces, err := cl.Bearer("alice", "for-opencloud").Spaces(t.Context()); err != nil || len(spaces) != 2 {
		t.Errorf("spaces %+v %v", spaces, err)
	}

	if _, err := cl.Bearer("alice", "for-someone-else").Spaces(t.Context()); !errors.Is(err, ErrRefused) ||
		!strings.Contains(err.Error(), "OpenCloud refused the sign-in of alice") {
		t.Errorf("a token OpenCloud does not take: %v", err)
	}
}

func TestTheFileOperations(t *testing.T) {
	fake, url := cloud(t)
	c := client(t, url, token)
	docs, mine := Space{ID: driveID, Name: "Docs"}, Space{ID: "personal", Name: "Alice"}

	for range 2 {
		if err := c.MakeFolder(t.Context(), docs, "a/b"); err != nil {
			t.Fatal(err)
		}
	}

	if err := c.MakeFolder(t.Context(), docs, "restore.md"); !errors.Is(err, ErrNotAFolder) {
		t.Errorf("a folder over a file: %v", err)
	}

	if err := c.Copy(t.Context(), docs, "restore.md", docs, "c/d/copy.md", false); err != nil {
		t.Fatal(err)
	}

	if err := c.Copy(t.Context(), docs, "restore.md", docs, "c/d/copy.md", false); !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), "overwrite replaces it") {
		t.Errorf("a copy onto a file: %v", err)
	}

	if err := c.Copy(t.Context(), docs, "guides", mine, "imported/guides", false); err != nil {
		t.Fatal(err)
	}

	if b, err := c.Read(t.Context(), mine, "imported/guides/install.md"); err != nil || !strings.HasPrefix(string(b), "Install with apt") {
		t.Errorf("the copy in the other space %q %v", b, err)
	}

	if err := c.Move(t.Context(), docs, "c/d/copy.md", "moved/renamed.md", false); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Read(t.Context(), docs, "c/d/copy.md"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the moved file is still there: %v", err)
	}

	if err := c.Move(t.Context(), docs, "nope.md", "x.md", false); !errors.Is(err, ErrNotFound) {
		t.Errorf("moving a missing file: %v", err)
	}

	if err := c.Move(t.Context(), docs, "restore.md", "../x.md", false); !errors.Is(err, ErrOutsideSpace) {
		t.Errorf("moving outside: %v", err)
	}

	it, err := c.Item(t.Context(), docs, "moved/renamed.md")
	if err != nil || it.Path != "moved/renamed.md" || it.Space != driveID || it.SpaceName != "Docs" || it.MIMEType != "text/markdown" ||
		it.Size != 42 || it.Link == "" || !slices.Contains(it.Permissions, "standard/delete") {
		t.Errorf("the item %+v %v", it, err)
	}

	if byID, err := c.ItemByID(t.Context(), it.ID); err != nil || byID.Path != it.Path || byID.SpaceName != "Docs" {
		t.Errorf("by id %+v %v", byID, err)
	}

	if _, err := c.ItemByID(t.Context(), "no id"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a broken id: %v", err)
	}

	if top, err := c.Item(t.Context(), docs, ""); err != nil || !top.Folder || top.Space != driveID || top.Path != "" {
		t.Errorf("the top %+v %v", top, err)
	}

	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 400, 200))); err != nil {
		t.Fatal(err)
	}

	if err := fake.Put(driveID, "/pic.png", pic.String()); err != nil {
		t.Fatal(err)
	}

	b, kind, err := c.Preview(t.Context(), docs, "pic.png", 128)
	if err != nil || kind != "image/png" {
		t.Fatalf("the preview %s %v", kind, err)
	}

	if cfg, err := png.DecodeConfig(bytes.NewReader(b)); err != nil || cfg.Width != 128 || cfg.Height != 64 {
		t.Errorf("the preview is %dx%d %v", cfg.Width, cfg.Height, err)
	}

	if _, _, err := c.Preview(t.Context(), docs, "restore.md", 128); !errors.Is(err, ErrNoPreview) || !strings.Contains(err.Error(), "text/markdown") {
		t.Errorf("a markdown preview: %v", err)
	}

	if _, _, err := c.Preview(t.Context(), docs, "nope.png", 128); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing preview: %v", err)
	}

	if err := c.Delete(t.Context(), docs, "moved"); err != nil {
		t.Fatal(err)
	}

	if err := c.Delete(t.Context(), docs, "moved"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: %v", err)
	}

	if err := c.Delete(t.Context(), docs, "/"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting the top: %v", err)
	}
}

func TestAVaultIsKnownAndItsFilesAreKeptOut(t *testing.T) {
	fake, url := cloud(t)
	if err := fake.Space("storage$vault", "Vault", "project", map[string]string{"/secret.md": "encrypted own note"}); err != nil {
		t.Fatal(err)
	}

	if err := fake.Vault("storage$vault"); err != nil {
		t.Fatal(err)
	}

	c := client(t, url, token)

	sp, err := c.Space(t.Context(), "vault")
	if err != nil || !sp.Vault || !errors.Is(sp.Readable(), ErrVault) {
		t.Fatalf("space %+v, %v", sp, err)
	}

	if docs, err := c.Space(t.Context(), "Docs"); err != nil || docs.Vault || docs.Readable() != nil {
		t.Errorf("docs %+v, %v", docs, err)
	}

	res, err := c.Search(t.Context(), nil, Query{KQL: `content:"own note"`, Size: 10})
	if err != nil || res.Total != 1 || len(res.Hits) != 1 || res.Hits[0].Space != "personal" {
		t.Errorf("hits %+v, %v", res, err)
	}

	if _, err := c.Search(t.Context(), &sp, Query{KQL: "name:secret", Size: 10}); !errors.Is(err, ErrVault) {
		t.Errorf("searching the vault %v", err)
	}

	if _, err := c.SearchDAV(t.Context(), &sp, "name:secret", 10); !errors.Is(err, ErrVault) {
		t.Errorf("searching the vault by WebDAV %v", err)
	}

	it, err := c.Item(t.Context(), sp, "secret.md")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := c.ItemByID(t.Context(), it.ID); !errors.Is(err, ErrVault) {
		t.Errorf("by id %v", err)
	}
}

func TestTheHitsOfAVaultTakeNoPlaceInTheLimit(t *testing.T) {
	fake, url := cloud(t)
	if err := fake.Space("storage$vault", "Vault", "project", map[string]string{"/plan-a.md": "x", "/plan-b.md": "x"}); err != nil {
		t.Fatal(err)
	}

	if err := fake.Vault("storage$vault"); err != nil {
		t.Fatal(err)
	}

	// the fake walks the spaces in their order, so the vault's hits come first
	if err := fake.Space("storage$later", "Later", "project", map[string]string{"/plan.md": "x"}); err != nil {
		t.Fatal(err)
	}

	c := client(t, url, token)

	res, err := c.Search(t.Context(), nil, Query{KQL: `name:"*plan*"`, Size: 1})
	if err != nil || res.Total != 1 || res.More || len(res.Hits) != 1 || res.Hits[0].Space != "storage$later" {
		t.Errorf("found %+v, %v", res, err)
	}

	hits, err := c.SearchDAV(t.Context(), nil, `name:"*plan*"`, 1)
	if err != nil || len(hits) != 1 || hits[0].Space != "storage$later" {
		t.Errorf("by WebDAV %+v, %v", hits, err)
	}
}

func TestWhatIsSharedOfAVaultIsLeftOut(t *testing.T) {
	fake, url := cloud(t)
	if err := fake.Space("storage$vault", "Vault", "project", map[string]string{"/secret.md": "encrypted"}); err != nil {
		t.Fatal(err)
	}

	c := client(t, url, token)

	for space, p := range map[string]string{"Vault": "secret.md", "Docs": "restore.md"} {
		sp, err := c.Space(t.Context(), space)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := c.CreateLink(t.Context(), sp, p, "view", "Demo-Pass-2026!", "", time.Time{}); err != nil {
			t.Fatal(err)
		}
	}

	if err := fake.Vault("storage$vault"); err != nil {
		t.Fatal(err)
	}

	if out, err := c.SharedByMe(t.Context()); err != nil || len(out) != 1 || out[0].SpaceName != "Docs" {
		t.Errorf("shared by me %+v, %v", out, err)
	}
}

func TestWhatIsReceivedOfAVaultIsKnownByItsName(t *testing.T) {
	const (
		folder = "n37q0p64n20e0pm73ivhp2q0tg"
		note   = "dbse5bjp50gf1b1io0qc4pfjjc"
	)

	fake, url := cloud(t)
	fake.Account("bob", token)

	files := map[string]string{"/" + folder + "/" + folder + "/" + note: "encrypted", "/" + note: "encrypted", "/plans/plan.md": "plain"}
	for id, kind := range map[string]string{"storage$vault": "project", "storage$bob": "personal"} {
		if err := fake.SpaceOf("bob", id, id, kind, files); err != nil {
			t.Fatal(err)
		}
	}

	if err := fake.Vault("storage$vault"); err != nil {
		t.Fatal(err)
	}

	c := client(t, url, token)

	instance, err := New(Config{URL: url})
	if err != nil {
		t.Fatal(err)
	}

	bob, err := instance.AppToken("bob", token)
	if err != nil {
		t.Fatal(err)
	}

	alice, err := c.Me(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		space, path string
		want        error
	}{
		{"storage$vault", folder, ErrVault},
		{"storage$vault", folder + "/" + folder, ErrVault},
		{"storage$vault", note, ErrVault},
		{"storage$vault", folder + "/" + folder + "/" + note, ErrVault},
		// a folder with a name of its own is none of a vault, neither is what a personal space holds
		{"storage$vault", "plans", nil},
		{"storage$bob", folder, nil},
	} {
		sp, err := bob.Space(t.Context(), tc.space)
		if err != nil {
			t.Fatal(err)
		}

		it, err := bob.Item(t.Context(), sp, tc.path)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := bob.Share(t.Context(), sp, tc.path, []Person{alice.Person}, "Can view", time.Time{}); err != nil {
			t.Fatal(err)
		}

		if _, err := c.ItemByID(t.Context(), it.ID); !errors.Is(err, tc.want) {
			t.Errorf("%s of %s by id: %v, want %v", tc.path, tc.space, err, tc.want)
		}
	}

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}

	for _, sp := range spaces {
		if sp.Type == "mountpoint" {
			got[sp.Name] = sp.Vault
		}
	}

	// the last is of the personal space
	want := map[string]bool{folder: true, folder + " (1)": true, note: true, note + " (1)": true, "plans": false, folder + " (2)": false}
	if !maps.Equal(got, want) {
		t.Errorf("the drives of the shares %v, want %v", got, want)
	}
}

// what no listed space holds may be of a vault, whatever its name
func TestAnItemOfADeclinedShareIsRefused(t *testing.T) {
	fake, url := cloud(t)
	fake.Account("bob", token)

	if err := fake.SpaceOf("bob", "storage$plans", "Plans", "project", map[string]string{"/trip/plan.md": "plain"}); err != nil {
		t.Fatal(err)
	}

	c := client(t, url, token)

	instance, err := New(Config{URL: url})
	if err != nil {
		t.Fatal(err)
	}

	bob, err := instance.AppToken("bob", token)
	if err != nil {
		t.Fatal(err)
	}

	alice, err := c.Me(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	sp, err := bob.Space(t.Context(), "Plans")
	if err != nil {
		t.Fatal(err)
	}

	it, err := bob.Item(t.Context(), sp, "trip/plan.md")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := bob.Share(t.Context(), sp, "trip", []Person{alice.Person}, "Can view", time.Time{}); err != nil {
		t.Fatal(err)
	}

	if got, err := c.ItemByID(t.Context(), it.ID); err != nil || got.SpaceName != "trip" || got.Path != "plan.md" {
		t.Errorf("of the accepted share %+v %v", got, err)
	}

	if _, err := c.Decline(t.Context(), "trip"); err != nil {
		t.Fatal(err)
	}

	if got, err := c.ItemByID(t.Context(), it.ID); !errors.Is(err, ErrDenied) || !strings.Contains(err.Error(), "once the share is accepted") {
		t.Errorf("of the declined share %+v %v", got, err)
	}
}

func TestTheNamesOfAVaultHaveTheirShape(t *testing.T) {
	for name, want := range map[string]bool{
		"dbse5bjp50gf1b1io0qc4pfjjc":                             true,
		vaultNames.EncodeToString(bytes.Repeat([]byte("a"), 32)): true,
		"": false, "report.md": false, "n37q0p64": false,
		// upper case, a letter past v, bits no encoder sets, a hash in hex
		"DBSE5BJP50GF1B1IO0QC4PFJJC":       false,
		"zbse5bjp50gf1b1io0qc4pfjjc":       false,
		"dbse5bjp50gf1b1io0qc4pfjjd":       false,
		"d41d8cd98f00b204e9800998ecf8427e": false,
	} {
		if got := encrypted(name); got != want {
			t.Errorf("%q: %v, want %v", name, got, want)
		}
	}
}

func TestTheReadmeAndImageOfAVaultAreKeptOut(t *testing.T) {
	fake, url := cloud(t)
	if err := fake.Space("storage$vault", "Vault", "project", map[string]string{"/secret.md": "encrypted"}); err != nil {
		t.Fatal(err)
	}

	c := client(t, url, token)

	sp, err := c.Space(t.Context(), "Vault")
	if err != nil {
		t.Fatal(err)
	}

	secret, name := "secret.md", "Safe"

	if got, err := c.UpdateSpace(t.Context(), sp, SpaceChange{Readme: &secret, Image: &secret}); err != nil || got.Readme != secret || got.Image != secret {
		t.Fatalf("before it is a vault %+v, %v", got, err)
	}

	if err := fake.Vault("storage$vault"); err != nil {
		t.Fatal(err)
	}

	if sp, err = c.Space(t.Context(), "Vault"); err != nil {
		t.Fatal(err)
	}

	if got, err := c.SpaceInfo(t.Context(), sp); err != nil || !got.Vault || got.Readme != "" || got.Image != "" {
		t.Errorf("its info %+v, %v", got, err)
	}

	for _, ch := range []SpaceChange{{Readme: &secret}, {Image: &secret}} {
		if _, err := c.UpdateSpace(t.Context(), sp, ch); !errors.Is(err, ErrVault) {
			t.Errorf("changing it %v", err)
		}
	}

	if got, err := c.UpdateSpace(t.Context(), sp, SpaceChange{Name: &name}); err != nil || got.Name != name || !got.Vault {
		t.Errorf("renamed %+v, %v", got, err)
	}
}
