package opencloud

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/opencloud-eu/opencloud-mcp/internal/kql"
)

// live is a client of a local OpenCloud, as OPENCLOUD_URL (the demo's http://cloud.localhost when unset),
// OPENCLOUD_USER and OPENCLOUD_APP_TOKEN name it, and the user; the test skips when there is none.
func live(t *testing.T) (*Client, *Cloud, string) {
	t.Helper()

	addr := os.Getenv("OPENCLOUD_URL")
	if addr == "" {
		addr = "http://cloud.localhost"
	}

	// the tests write and delete; anything but a local instance needs OPENCLOUD_LIVE_ANY_HOST, as
	// the OpenCloud service of CI does
	anyHost, _ := strconv.ParseBool(os.Getenv("OPENCLOUD_LIVE_ANY_HOST"))

	u, err := url.Parse(addr)
	if err != nil || !anyHost && !local(u.Hostname()) {
		t.Skipf("needs: opencloud on this machine, not %q", addr)
	}

	insecure, _ := strconv.ParseBool(os.Getenv("OPENCLOUD_INSECURE_TLS"))
	probe := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure}, //nolint:gosec // a local instance's own certificate
	}}

	resp, err := probe.Get(strings.TrimRight(addr, "/") + "/status.php")
	if err != nil {
		t.Skipf("needs: opencloud at %s (%v)", addr, err)
	}

	_ = resp.Body.Close() // only whether it answers matters

	user, token := os.Getenv("OPENCLOUD_USER"), os.Getenv("OPENCLOUD_APP_TOKEN")
	if user == "" || token == "" {
		t.Skipf("needs: opencloud at %s with OPENCLOUD_USER and OPENCLOUD_APP_TOKEN set", addr)
	}

	cloud, err := New(Config{URL: addr, InsecureTLS: insecure})
	if err != nil {
		t.Fatal(err)
	}

	c, err := cloud.AppToken(user, Secret(token))
	if err != nil {
		t.Fatal(err)
	}

	return c, cloud, user
}

// hasGraphSearch reports whether the OpenCloud of c has LibreGraph's search, which came with 9.3.0.
func hasGraphSearch(t *testing.T, c *Client) bool {
	t.Helper()

	_, err := c.Search(t.Context(), nil, Query{KQL: "mediatype:file", Size: 1})
	if errors.Is(err, ErrNoGraphSearch) {
		return false
	}

	if err != nil {
		t.Fatalf("asking for LibreGraph's search: %v", err)
	}

	return true
}

// local reports whether host is this machine or a local development name.
func local(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}

	return host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".test")
}

func TestLiveAFileIsWrittenReadAndSearchedInThePersonalSpace(t *testing.T) {
	c, cloud, user := live(t)

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	var personal Space

	for _, s := range spaces {
		if s.Type == "personal" {
			personal = s
		}
	}

	if personal.ID == "" {
		t.Fatalf("no personal space among %+v", spaces)
	}

	if sp, err := c.Space(t.Context(), personal.ID); err != nil || sp.Name != personal.Name {
		t.Fatalf("by id %+v %v", sp, err)
	}

	dir := fmt.Sprintf("opencloud-mcp-live-%d", time.Now().UnixNano())
	p := dir + "/notes/check.md"
	text := "# Check\n\nWritten by the live test of opencloud-mcp."

	t.Cleanup(func() {
		if err := c.dav(personal).RemoveAll("/" + dir); err != nil {
			t.Errorf("removing %s: %v", dir, err)
		}
	})

	if err := c.Write(t.Context(), personal, p, []byte(text)); err != nil {
		t.Fatal(err)
	}

	// OpenCloud gives a file out only once its postprocessing after the upload ends
	b, err := c.Read(t.Context(), personal, p)
	for deadline := time.Now().Add(30 * time.Second); errors.Is(err, ErrProcessing) && time.Now().Before(deadline); {
		time.Sleep(time.Second)
		b, err = c.Read(t.Context(), personal, p)
	}

	if err != nil || string(b) != text {
		t.Errorf("read %q %v", b, err)
	}

	if entries, err := c.List(t.Context(), personal, dir+"/notes"); err != nil || len(entries) != 1 || entries[0].Path != p {
		t.Errorf("list %+v %v", entries, err)
	}

	if _, err := c.List(t.Context(), personal, p); !errors.Is(err, ErrNotAFolder) {
		t.Errorf("a file listed %v", err)
	}

	if _, err := c.List(t.Context(), personal, dir+"/nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing folder listed %v", err)
	}

	if top, err := c.List(t.Context(), personal, ""); err != nil || !slices.ContainsFunc(top, func(e Entry) bool { return e.Path == dir && e.Folder && e.ETag != "" }) {
		t.Errorf("the top %+v %v", top, err)
	}

	if _, err := c.Read(t.Context(), personal, dir+"/nope.md"); err == nil {
		t.Error("a missing file was read")
	}

	// the index is filled in the background, so only the search's answer is checked, not its hits
	if _, err := c.SearchDAV(t.Context(), &personal, `name:"*opencloud-mcp*"`, 5); err != nil {
		t.Errorf("search: %v", err)
	}

	wrong, err := cloud.AppToken(user, "not-the-token")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := wrong.Spaces(t.Context()); !errors.Is(err, ErrRefused) {
		t.Errorf("a wrong token: %v", err)
	}
}

// The project space of the compose seed lists from its top down, as a personal space does.
func TestLiveAProjectSpaceIsListed(t *testing.T) {
	c, _, _ := live(t)

	sp, err := c.Space(t.Context(), "Handbook")
	if errors.Is(err, ErrSpaceNotFound) {
		t.Skip("needs: the project space Handbook of the compose seed")
	} else if err != nil {
		t.Fatal(err)
	}

	if sp.Type != "project" {
		t.Errorf("Handbook is a %s space", sp.Type)
	}

	top, err := c.List(t.Context(), sp, "")
	if err != nil || !slices.ContainsFunc(top, func(e Entry) bool { return e.Path == "guides" && e.Folder && e.ETag != "" }) {
		t.Errorf("the top %+v %v", top, err)
	}

	guides, err := c.List(t.Context(), sp, "guides")
	if err != nil || !slices.ContainsFunc(guides, func(e Entry) bool { return e.Path == "guides/onboarding.md" && e.Size > 0 }) {
		t.Errorf("guides %+v %v", guides, err)
	}
}

// GET /me/drives gives each space with its quota and link, which list_spaces shows in its tiles.
func TestLiveTheSpacesComeWithTheirQuotaAndLink(t *testing.T) {
	c, _, _ := live(t)

	infos, err := c.SpaceInfos(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(infos, func(s SpaceInfo) bool { return s.Type == "personal" })
	if i < 0 || infos[i].Quota == nil || infos[i].Link == "" {
		t.Fatalf("no personal space with quota and link among %+v", infos)
	}

	// the seed's Handbook has a readme and an image
	if j := slices.IndexFunc(infos, func(s SpaceInfo) bool { return s.Name == "Handbook" }); j >= 0 &&
		(infos[j].Readme != ".space/readme.md" || infos[j].Image != ".space/image.png") {
		t.Errorf("Handbook %+v", infos[j])
	}
}

// A search finds a space by its name too, as the top of that space.
func TestLiveAProjectSpaceIsFoundByItsName(t *testing.T) {
	c, _, _ := live(t)

	sp, err := c.Space(t.Context(), "Handbook")
	if errors.Is(err, ErrSpaceNotFound) {
		t.Skip("needs: the project space Handbook of the compose seed")
	} else if err != nil {
		t.Fatal(err)
	}

	itself := func(h Hit) bool { return h.Space == sp.ID && h.Path == "" && h.Folder }
	query := `name:"Handbook"`

	if hits, err := c.SearchDAV(t.Context(), nil, query, 50); err != nil || !slices.ContainsFunc(hits, itself) {
		t.Errorf("by WebDAV %+v %v", hits, err)
	}

	if !hasGraphSearch(t, c) {
		return
	}

	if res, err := c.Search(t.Context(), nil, Query{KQL: query, Size: 50}); err != nil || !slices.ContainsFunc(res.Hits, itself) {
		t.Errorf("found %+v %v", res.Hits, err)
	}
}

// The filters of a search find over WebDAV what OpenCloud's parity report says they find.
func TestLiveTheFiltersFindWhatTheyName(t *testing.T) {
	c, _, _ := live(t)

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })
	if i < 0 {
		t.Fatalf("no personal space among %+v", spaces)
	}

	personal := spaces[i]
	dir := fmt.Sprintf("opencloud-mcp-kql-%d", time.Now().UnixNano())

	t.Cleanup(func() {
		if err := c.dav(personal).RemoveAll("/" + dir); err != nil {
			t.Errorf("removing %s: %v", dir, err)
		}
	})

	for p, text := range map[string]string{
		dir + "/plan.md":         "# Plan",
		dir + "/budget.txt":      strings.Repeat("budget ", 100),
		dir + "/archive/old.txt": "old",
	} {
		if err := c.Write(t.Context(), personal, p, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}

	// the search the instance has: LibreGraph's, else WebDAV's, which a release answers
	graph := hasGraphSearch(t, c)
	search := func(q string) ([]Hit, error) {
		if !graph {
			return c.SearchDAV(t.Context(), &personal, q, 50)
		}

		res, err := c.Search(t.Context(), &personal, Query{KQL: q, Size: 50})

		return res.Hits, err
	}

	in := func(f kql.Filter) []string {
		t.Helper()

		f.Folder = dir

		q, err := f.KQL()
		if err != nil {
			t.Fatal(err)
		}

		hits, err := search(q)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}

		// path: finds the folder itself too, as PATH-01 of the parity report says
		var got []string
		for _, h := range hits {
			got = append(got, strings.TrimPrefix(strings.TrimPrefix(h.Path, dir), "/"))
		}

		slices.Sort(got)

		return got
	}

	// the index is filled in the background
	deadline := time.Now().Add(30 * time.Second)
	for len(in(kql.Filter{Type: "file"})) < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Second)
	}

	tag := fmt.Sprintf("kql-live-%d", time.Now().UnixNano())
	budget := in(kql.Filter{Words: "budget"})

	if len(budget) != 1 {
		t.Fatalf("budget.txt is not found: %v", budget)
	}

	budgetItem, err := c.item(t.Context(), personal, dir+"/budget.txt", "")
	if err != nil {
		t.Fatal(err)
	}

	tagged, err := http.NewRequestWithContext(t.Context(), http.MethodPut, c.base+"/graph/v1.0/extensions/org.libregraph/tags",
		strings.NewReader(fmt.Sprintf(`{"resourceId":%q,"tags":[%q]}`, budgetItem.GetId(), tag)))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := c.http.Do(tagged)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("tagging %v %v", resp, err)
	}

	_ = resp.Body.Close() // only the status matters

	for time.Now().Before(deadline) && len(in(kql.Filter{Tags: []string{tag}})) == 0 {
		time.Sleep(time.Second)
	}

	if hits, err := search(fmt.Sprintf(`path:"./%s/budget.txt"`, dir)); err != nil || len(hits) != 1 || hits[0].ID != budgetItem.GetId() || hits[0].Link != budgetItem.GetWebUrl() {
		t.Errorf("budget.txt's id %q and link %q, the search's %+v %v", budgetItem.GetId(), budgetItem.GetWebUrl(), hits, err)
	}

	for range 2 {
		if err := c.Favorite(t.Context(), personal, dir+"/plan.md", true); err != nil {
			t.Fatal(err)
		}
	}

	for time.Now().Before(deadline) && len(in(kql.Filter{Favorites: true})) == 0 {
		time.Sleep(time.Second)
	}

	if got := in(kql.Filter{Favorites: true}); !slices.Equal(got, []string{"plan.md"}) {
		t.Errorf("the favorites %q", got)
	}

	// a hit says itself whether it is a favorite, whatever the query asks for; a query asked before
	// is answered as it was then for some seconds, hence the terms no other search here has
	for _, q := range []string{"size>0 AND mediatype:file", "NOT is:favorite", "size>0 AND is:favorite"} {
		hits, err := search(fmt.Sprintf(`path:"./%s" AND %s`, dir, q))
		if err != nil || len(hits) == 0 {
			t.Fatalf("%s: %+v %v", q, hits, err)
		}

		for _, h := range hits {
			if h.Favorite != strings.HasSuffix(h.Path, "/plan.md") {
				t.Errorf("%s: %s a favorite: %v", q, h.Path, h.Favorite)
			}
		}
	}

	for range 2 {
		if err := c.Favorite(t.Context(), personal, dir+"/plan.md", false); err != nil {
			t.Fatal(err)
		}
	}

	for time.Now().Before(deadline) && len(in(kql.Filter{Favorites: true})) > 0 {
		time.Sleep(time.Second)
	}

	if got := in(kql.Filter{Favorites: true}); len(got) > 0 {
		t.Errorf("the favorites after removing %q", got)
	}

	if err := c.Favorite(t.Context(), personal, dir+"/missing.md", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing file's favorite: %v", err)
	}

	for _, c := range []struct {
		filter kql.Filter
		want   []string
	}{
		{kql.Filter{Type: "file"}, []string{"archive/old.txt", "budget.txt", "plan.md"}},
		{kql.Filter{Type: "folder"}, []string{"", "archive"}},
		{kql.Filter{Type: "text/markdown"}, []string{"plan.md"}},
		{kql.Filter{Type: "document"}, []string{"archive/old.txt", "budget.txt", "plan.md"}},
		{kql.Filter{Words: "PLAN"}, []string{"plan.md"}},
		// each word on its own, in any order: as one phrase it finds nothing
		{kql.Filter{Words: "txt budget"}, []string{"budget.txt"}},
		{kql.Filter{Tags: []string{tag}}, []string{"budget.txt"}},
		// a folder's size is that of all in it
		{kql.Filter{Larger: 100}, []string{"", "budget.txt"}},
		{kql.Filter{Type: "file", Smaller: 100}, []string{"archive/old.txt", "plan.md"}},
		{kql.Filter{After: time.Now().Add(-time.Hour), Type: "file"}, []string{"archive/old.txt", "budget.txt", "plan.md"}},
		{kql.Filter{Before: time.Now().Add(-time.Hour)}, nil},
		{kql.Filter{Query: `name:"*old*" OR name:"*plan*"`}, []string{"archive/old.txt", "plan.md"}},
		{kql.Filter{Query: "NOT mediatype:file"}, []string{"", "archive"}},
	} {
		if got := in(c.filter); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.filter, got, c.want)
		}
	}

	if !graph {
		return
	}

	if _, err := c.Search(t.Context(), &personal, Query{KQL: "(mediatype:document", Size: 1}); !errors.Is(err, ErrBadQuery) || !strings.Contains(err.Error(), "invalid query syntax") {
		t.Errorf("a broken query: %v", err)
	}

	files := fmt.Sprintf(`path:"./%s" AND mediatype:file`, dir)

	res, err := c.Search(t.Context(), &personal, Query{KQL: files, Aggregations: []Aggregation{
		{Field: "mimeType", SortBy: "keyAsString"},
		{Field: "size", Metric: "sum"},
		{Field: "lastModifiedDateTime", Ranges: []Range{{From: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}, {To: "2000-01-01T00:00:00Z"}}},
		{Field: "@libre.graph.tags"},
	}})
	if err != nil || res.Total != 3 || len(res.Hits) != 0 || len(res.Aggregations) != 4 {
		t.Fatalf("the aggregations %+v %v", res, err)
	}

	types := map[string]int64{}
	for _, b := range res.Aggregations[0].Buckets {
		types[b.Key] = b.Count
	}

	if types["text/plain"] != 2 || types["text/markdown"] != 1 || len(types) != 2 {
		t.Errorf("the types %v", types)
	}

	if sum := res.Aggregations[1]; sum.Metric != "sum" || sum.Value == nil || *sum.Value != 709 {
		t.Errorf("the sum of the sizes %+v", sum)
	}

	if b := res.Aggregations[2].Buckets; len(b) != 2 || b[0].Count+b[1].Count != 3 || b[0].Count*b[1].Count != 0 {
		t.Errorf("the ranges %+v", b)
	}

	if b := res.Aggregations[3].Buckets; len(b) != 1 || b[0].Key != tag || b[0].Count != 1 {
		t.Errorf("the tags %+v", b)
	}

	for _, a := range []Aggregation{{Field: "mediatype"}, {Field: "mtime"}, {Field: "lastModifiedDateTime"}, {Field: "photo.takenDateTime"}, {Field: "audio.mood"}, {Field: "name", Metric: "sum"}, {Field: "photo.takenDateTime", Metric: "max"}} {
		if _, err := c.Search(t.Context(), &personal, Query{KQL: files, Aggregations: []Aggregation{a}}); !errors.Is(err, ErrBadSearch) || !strings.Contains(err.Error(), a.Field) {
			t.Errorf("the aggregation %+v: %v", a, err)
		}
	}

	// a metric adds no level to the three of the buckets
	nested := Aggregation{Field: "mimeType", SortBy: "keyAsString", Sub: []Aggregation{{Field: "name", SortBy: "keyAsString", Sub: []Aggregation{{Field: "size", Sub: []Aggregation{{Field: "size", Metric: "sum"}}}}}}}

	res, err = c.Search(t.Context(), &personal, Query{KQL: files, Aggregations: []Aggregation{nested}})
	if err != nil || len(res.Aggregations) != 1 || len(res.Aggregations[0].Buckets) != 2 {
		t.Fatalf("the nested aggregations %+v %v", res, err)
	}

	var sums []string
	for _, kind := range res.Aggregations[0].Buckets {
		for _, name := range kind.Aggregations[0].Buckets {
			for _, size := range name.Aggregations[0].Buckets {
				sums = append(sums, fmt.Sprintf("%s %s %s %v", kind.Key, name.Key, size.Key, *size.Aggregations[0].Value))
			}
		}
	}

	if want := []string{"text/markdown plan.md 6 6", "text/plain budget.txt 700 700", "text/plain old.txt 3 3"}; !slices.Equal(sums, want) {
		t.Errorf("the nested sums %q, want %q", sums, want)
	}

	total := Aggregation{Field: "size", Metric: "sum"}
	for why, aggs := range map[string][]Aggregation{
		"at most 16 aggregations": slices.Repeat([]Aggregation{total}, 17),
		"at most 3 levels deep":   {{Field: "name", Sub: []Aggregation{nested}}},
		"no buckets to nest":      {{Field: "size", Metric: "sum", Sub: []Aggregation{total}}},
	} {
		if _, err := c.Search(t.Context(), &personal, Query{KQL: files, Aggregations: aggs}); !errors.Is(err, ErrBadSearch) || !strings.Contains(err.Error(), why) {
			t.Errorf("aggregations beyond the limits: %v, want %q", err, why)
		}
	}

	order := func(by Sort) []string {
		res, err := c.Search(t.Context(), &personal, Query{KQL: files, Size: 50, Sort: []Sort{by}})
		if err != nil {
			t.Fatalf("ordered by %+v: %v", by, err)
		}

		var got []string
		for _, h := range res.Hits {
			got = append(got, path.Base(h.Path))
		}

		return got
	}

	// an OpenCloud before opencloud-eu/opencloud#3298 orders no hits
	if _, err := c.Search(t.Context(), &personal, Query{KQL: files, Size: 1, Sort: []Sort{{Field: "size"}}}); err != nil && strings.Contains(err.Error(), "sortProperties is not supported yet") {
		if !errors.Is(err, ErrBadSearch) {
			t.Errorf("an order where there is none: %v", err)
		}
	} else {
		if got := order(Sort{Field: "size", Descending: true}); !slices.Equal(got, []string{"budget.txt", "plan.md", "old.txt"}) {
			t.Errorf("the largest first %q", got)
		}

		if got := order(Sort{Field: "name"}); !slices.Equal(got, []string{"budget.txt", "old.txt", "plan.md"}) {
			t.Errorf("by name %q", got)
		}

		for _, field := range []string{"mtime", "audio.mood"} {
			if _, err := c.Search(t.Context(), &personal, Query{KQL: files, Size: 1, Sort: []Sort{{Field: field}}}); !errors.Is(err, ErrBadSearch) || !strings.Contains(err.Error(), "not sortable") {
				t.Errorf("ordered by %s: %v", field, err)
			}
		}

		// a page past the end has no hits, and the total of all
		for from, want := range map[int][]string{0: {"budget.txt", "old.txt"}, 2: {"plan.md"}, 9: nil} {
			res, err := c.Search(t.Context(), &personal, Query{KQL: files, From: from, Size: 2, Sort: []Sort{{Field: "name"}}})

			var got []string
			for _, h := range res.Hits {
				got = append(got, path.Base(h.Path))
			}

			if err != nil || !slices.Equal(got, want) || res.Total != 3 || res.More != (from == 0) {
				t.Errorf("the page from %d: %q of %d, more %v, %v", from, got, res.Total, res.More, err)
			}
		}
	}

	res, err = c.Search(t.Context(), nil, Query{KQL: fmt.Sprintf(`tag:("%s")`, tag), Size: 5})
	everywhere := res.Hits
	if err != nil || len(everywhere) != 1 || everywhere[0].Space != personal.ID || !slices.Contains(everywhere[0].Tags, tag) {
		t.Errorf("in every space %+v %v", everywhere, err)
	}
}

// A file is made, copied into the project space, moved, previewed, described and deleted.
func TestLiveTheFileOperations(t *testing.T) {
	c, _, _ := live(t)

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })
	if i < 0 {
		t.Fatalf("no personal space among %+v", spaces)
	}

	personal := spaces[i]
	dir := fmt.Sprintf("opencloud-mcp-ops-%d", time.Now().UnixNano())

	t.Cleanup(func() {
		if err := c.dav(personal).RemoveAll("/" + dir); err != nil {
			t.Errorf("removing %s: %v", dir, err)
		}
	})

	for range 2 {
		if err := c.MakeFolder(t.Context(), personal, dir+"/a/b"); err != nil {
			t.Fatal(err)
		}
	}

	if err := c.Write(t.Context(), personal, dir+"/a/note.md", []byte("# Note")); err != nil {
		t.Fatal(err)
	}

	if err := c.MakeFolder(t.Context(), personal, dir+"/a/note.md"); !errors.Is(err, ErrNotAFolder) {
		t.Errorf("a folder over a file: %v", err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	var pic bytes.Buffer

	if err := png.Encode(&pic, img); err != nil {
		t.Fatal(err)
	}

	if err := c.Write(t.Context(), personal, dir+"/pic.png", pic.Bytes()); err != nil {
		t.Fatal(err)
	}

	if err := c.Copy(t.Context(), personal, dir+"/a/note.md", personal, dir+"/c/d/copy.md", false); err != nil {
		t.Fatal(err)
	}

	if err := c.Copy(t.Context(), personal, dir+"/a/note.md", personal, dir+"/c/d/copy.md", false); !errors.Is(err, ErrExists) {
		t.Errorf("a copy onto a file: %v", err)
	}

	if err := c.Copy(t.Context(), personal, dir+"/a/note.md", personal, dir+"/c/d/copy.md", true); err != nil {
		t.Errorf("a copy that overwrites: %v", err)
	}

	if err := c.Move(t.Context(), personal, dir+"/c/d/copy.md", dir+"/moved/renamed.md", false); err != nil {
		t.Fatal(err)
	}

	if err := c.Move(t.Context(), personal, dir+"/a", dir+"/a/b/inside", false); err == nil || !strings.Contains(err.Error(), "into one of its children") {
		t.Errorf("a folder into itself: %v", err)
	}

	it, err := c.Item(t.Context(), personal, dir+"/moved/renamed.md")
	if err != nil || it.Path != dir+"/moved/renamed.md" || it.Space != personal.ID || it.SpaceName != personal.Name ||
		it.MIMEType != "text/markdown" || it.Size != 6 || it.Link == "" || !slices.Contains(it.Permissions, "standard/delete") {
		t.Errorf("the item %+v %v", it, err)
	}

	if byID, err := c.ItemByID(t.Context(), it.ID); err != nil || byID.Path != it.Path || byID.SpaceName != personal.Name {
		t.Errorf("by id %+v %v", byID, err)
	}

	if top, err := c.Item(t.Context(), personal, ""); err != nil || !top.Folder || top.Space != personal.ID || top.Path != "" {
		t.Errorf("the top %+v %v", top, err)
	}

	b, kind, err := c.Preview(t.Context(), personal, dir+"/pic.png", 128)
	if err != nil || kind != "image/png" {
		t.Fatalf("the preview %s %v", kind, err)
	}

	if cfg, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil || cfg.Width != 128 || cfg.Height != 64 {
		t.Errorf("the preview is %dx%d %v, want 128x64", cfg.Width, cfg.Height, err)
	}

	if _, _, err := c.Preview(t.Context(), personal, dir+"/a/note.md", 128); !errors.Is(err, ErrNoPreview) {
		t.Errorf("a markdown preview: %v", err)
	}

	// alice manages the seed's Handbook, bob only views it
	if handbook, err := c.Space(t.Context(), "Handbook"); err == nil {
		top, err := c.Item(t.Context(), handbook, "")
		if err != nil {
			t.Fatal(err)
		}

		target := dir + "-copied.md"
		err = c.Copy(t.Context(), personal, dir+"/a/note.md", handbook, target, false)

		switch {
		case !slices.Contains(top.Permissions, "children/create"):
			if !errors.Is(err, ErrDenied) {
				t.Errorf("a copy into a space the user only views: %v", err)
			}
		case err != nil:
			t.Errorf("a copy into the project space: %v", err)
		default:
			if err := c.Delete(t.Context(), handbook, target); err != nil {
				t.Errorf("deleting the copy: %v", err)
			}
		}

	}

	if err := c.Delete(t.Context(), personal, dir+"/moved"); err != nil {
		t.Fatal(err)
	}

	if err := c.Delete(t.Context(), personal, dir+"/moved"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: %v", err)
	}
}

func TestLiveTheTrashAndTheVersions(t *testing.T) {
	c, _, _ := live(t)

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })
	if i < 0 {
		t.Fatalf("no personal space among %+v", spaces)
	}

	personal := spaces[i]
	dir := fmt.Sprintf("opencloud-mcp-trash-%d", time.Now().UnixNano())

	t.Cleanup(func() {
		if err := c.dav(personal).RemoveAll("/" + dir); err != nil {
			t.Errorf("removing %s: %v", dir, err)
		}

		// t.Context is done by the time a cleanup runs
		trash, err := c.Trash(context.Background(), personal)
		if err != nil {
			t.Errorf("the trash: %v", err)
		}

		for _, d := range trash {
			if strings.HasPrefix(d.Path, dir) {
				if err := c.Purge(context.Background(), personal, d.Key); err != nil {
					t.Errorf("purging %s: %v", d.Path, err)
				}
			}
		}
	})

	for _, content := range []string{"one", "two two", "three"} {
		if err := c.Write(t.Context(), personal, dir+"/v.md", []byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	versions, err := c.Versions(t.Context(), personal, dir+"/v.md")
	if err != nil || len(versions) != 2 || versions[0].Size != 7 || versions[1].Size != 3 || versions[1].Written.IsZero() {
		t.Fatalf("the versions %+v %v", versions, err)
	}

	if b, err := c.ReadVersion(t.Context(), personal, dir+"/v.md", versions[1].Key); err != nil || string(b) != "one" {
		t.Errorf("the first version %q %v", b, err)
	}

	if _, err := c.ReadVersion(t.Context(), personal, dir+"/v.md", "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a version that is not there: %v", err)
	}

	if err := c.RestoreVersion(t.Context(), personal, dir+"/v.md", versions[1].Key); err != nil {
		t.Fatal(err)
	}

	if b, err := c.Read(t.Context(), personal, dir+"/v.md"); err != nil || string(b) != "one" {
		t.Errorf("after the restore %q %v", b, err)
	}

	if _, err := c.Versions(t.Context(), personal, dir); !errors.Is(err, ErrNotAFile) {
		t.Errorf("the versions of a folder: %v", err)
	}

	if err := c.Write(t.Context(), personal, dir+"/a/gone.md", []byte("bye")); err != nil {
		t.Fatal(err)
	}

	if err := c.Delete(t.Context(), personal, dir+"/a"); err != nil {
		t.Fatal(err)
	}

	trash, err := c.Trash(t.Context(), personal)
	if err != nil {
		t.Fatal(err)
	}

	j := slices.IndexFunc(trash, func(d Deleted) bool { return d.Path == dir+"/a" })
	if j < 0 || !trash[j].Folder || trash[j].Deleted.IsZero() || trash[j].SpaceName != personal.Name {
		t.Fatalf("%s/a is not in the trash %+v", dir, trash)
	}

	if _, err := c.Restore(t.Context(), personal, "00000000-0000-0000-0000-000000000000", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("a key that is not in the trash: %v", err)
	}

	if to, err := c.Restore(t.Context(), personal, trash[j].Key, dir+"/b/c"); err != nil || to != dir+"/b/c" {
		t.Fatalf("the restore to %s %v", to, err)
	}

	if b, err := c.Read(t.Context(), personal, dir+"/b/c/gone.md"); err != nil || string(b) != "bye" {
		t.Errorf("the restored file %q %v", b, err)
	}

	if err := c.Delete(t.Context(), personal, dir+"/b/c/gone.md"); err != nil {
		t.Fatal(err)
	}

	if err := c.Write(t.Context(), personal, dir+"/b/c/gone.md", []byte("new")); err != nil {
		t.Fatal(err)
	}

	trash, err = c.Trash(t.Context(), personal)
	if err != nil {
		t.Fatal(err)
	}

	j = slices.IndexFunc(trash, func(d Deleted) bool { return d.Path == dir+"/b/c/gone.md" })
	if j < 0 || trash[j].Folder || trash[j].Size != 3 {
		t.Fatalf("gone.md is not in the trash %+v", trash)
	}

	if _, err := c.Restore(t.Context(), personal, trash[j].Key, ""); !errors.Is(err, ErrExists) {
		t.Errorf("a restore onto a file: %v", err)
	}

	for range 2 {
		if err := c.Purge(t.Context(), personal, trash[j].Key); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := c.Restore(t.Context(), personal, trash[j].Key, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("a restore of what was purged: %v", err)
	}
}

// peer is a client of a second user of the local OpenCloud, as OPENCLOUD_PEER_USER and
// OPENCLOUD_PEER_APP_TOKEN name it, to share with; the test skips when there is none.
func peer(t *testing.T, cloud *Cloud) *Client {
	t.Helper()

	user, token := os.Getenv("OPENCLOUD_PEER_USER"), os.Getenv("OPENCLOUD_PEER_APP_TOKEN")
	if user == "" || token == "" {
		t.Skip("needs: a second user of opencloud, OPENCLOUD_PEER_USER and OPENCLOUD_PEER_APP_TOKEN")
	}

	c, err := cloud.AppToken(user, Secret(token))
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestLiveAFileIsSharedLinkedAcceptedAndUnshared(t *testing.T) {
	c, cloud, user := live(t)
	other := peer(t, cloud)

	me, err := c.Me(t.Context())
	if err != nil || me.Login != user || me.ID == "" || me.Kind != "user" {
		t.Fatalf("me %+v %v", me, err)
	}

	them, err := other.Me(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if found, err := c.FindUsers(t.Context(), them.Login); err != nil || !slices.ContainsFunc(found, func(p Person) bool { return p.ID == them.ID }) {
		t.Errorf("finding %s: %+v %v", them.Login, found, err)
	}

	if _, err := c.FindUsers(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "too short") {
		t.Errorf("a search of one letter: %v", err)
	}

	for _, ref := range []string{them.ID, them.Login} {
		if p, err := c.Recipient(t.Context(), ref); err != nil || p.ID != them.ID || p.Kind != "user" {
			t.Errorf("the recipient %s: %+v %v", ref, p, err)
		}
	}

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	personal := spaces[slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })]
	name := fmt.Sprintf("opencloud-mcp-share-%d.md", time.Now().UnixNano())

	if err := c.Write(t.Context(), personal, name, []byte("# Shared")); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := c.dav(personal).Remove("/" + name); err != nil {
			t.Errorf("removing %s: %v", name, err)
		}
	})

	if _, err := c.Share(t.Context(), personal, name, []Person{them.Person}, "Can manage", time.Time{}); !errors.Is(err, ErrNotFound) ||
		!strings.Contains(err.Error(), "Can view") {
		t.Errorf("a role a file cannot have: %v", err)
	}

	until := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)

	shared, err := c.Share(t.Context(), personal, name, []Person{them.Person}, "can view", until)
	if err != nil || len(shared) != 1 || shared[0].To == nil || shared[0].To.ID != them.ID || shared[0].Role != "Can view" || !shared[0].Expires.Equal(until) {
		t.Fatalf("the share %+v %v", shared, err)
	}

	if _, err := c.Share(t.Context(), personal, name, []Person{them.Person}, "can view", time.Time{}); !errors.Is(err, ErrExists) ||
		!strings.Contains(err.Error(), "shared with "+them.Name+" already") {
		t.Errorf("a second share with the same person: %v", err)
	}

	if _, err := c.CreateLink(t.Context(), personal, name, "view", "", "", time.Time{}); err == nil || !strings.Contains(err.Error(), "password") {
		t.Errorf("a link without the password OpenCloud enforces: %v", err)
	}

	link, err := c.CreateLink(t.Context(), personal, name, "view", "Demo-Pass-2026!", "For the auditors", time.Time{})
	if err != nil || link.Link == nil || link.Link.URL == "" || !link.Link.Password || link.Link.Name != "For the auditors" {
		t.Fatalf("the link %+v %v", link, err)
	}

	if err := c.SetLinkPassword(t.Context(), personal, name, link.ID, "short"); err == nil || !strings.Contains(err.Error(), "at least 8 characters") {
		t.Errorf("a weak password: %v", err)
	}

	if err := c.SetLinkPassword(t.Context(), personal, name, link.ID, "Other-Pass-2027!"); err != nil {
		t.Errorf("a new password: %v", err)
	}

	edit, never := "Can edit", time.Time{}

	changed, err := c.UpdatePermission(t.Context(), personal, name, shared[0].ID, Change{Role: &edit, Expires: &never})
	if err != nil || changed.Role != "Can edit" || !changed.Expires.IsZero() {
		t.Errorf("the changed share %+v %v", changed, err)
	}

	perms, err := c.Permissions(t.Context(), personal, name)
	if err != nil || len(perms.Grants) != 2 || !slices.ContainsFunc(perms.Roles, func(r Role) bool { return r.Name == "Can view" }) {
		t.Errorf("the permissions %+v %v", perms, err)
	}

	// OpenCloud has one role to view files and folders both
	roles, err := c.Roles(t.Context())
	if err != nil || !slices.ContainsFunc(roles, func(r Role) bool {
		return r.Name == "Can view" && slices.Contains(r.On, "file") && slices.Contains(r.On, "folder")
	}) {
		t.Errorf("the roles %+v %v", roles, err)
	}

	byMe, err := c.SharedByMe(t.Context())
	if i := slices.IndexFunc(byMe, func(o Outgoing) bool { return o.Path == name }); err != nil || i < 0 || byMe[i].SpaceName != personal.Name || len(byMe[i].Grants) != 2 ||
		!strings.Contains(byMe[i].Link, "/f/") {
		t.Errorf("shared by me %+v %v", byMe, err)
	}

	withThem, err := other.SharedWithMe(t.Context())
	i := slices.IndexFunc(withThem, func(r Received) bool { return r.Name == name })

	if err != nil || i < 0 || withThem[i].By != me.Name || withThem[i].Role != "Can edit" {
		t.Fatalf("shared with %s %+v %v", them.Login, withThem, err)
	}

	// the recipient sees the file as the top of its mountpoint, not in the sharer's space
	if it, err := other.ItemByID(t.Context(), withThem[i].ItemID); err != nil || it.ID != withThem[i].ItemID || it.SpaceName != name || it.Path != "" {
		t.Errorf("the shared file by its id %+v %v", it, err)
	}

	for range 2 {
		if r, err := other.Decline(t.Context(), name); err != nil || r.Accepted {
			t.Fatalf("declining %+v %v", r, err)
		}
	}

	// OpenCloud still answers the file by its id, only no space of the recipient holds it
	if it, err := other.ItemByID(t.Context(), withThem[i].ItemID); !errors.Is(err, ErrDenied) {
		t.Errorf("the declined file by its id %+v %v", it, err)
	}

	for range 2 {
		if r, err := other.Accept(t.Context(), withThem[i].ID); err != nil || !r.Accepted {
			t.Fatalf("accepting %+v %v", r, err)
		}
	}

	// the share received is a space of its own, without a trash
	theirs, err := other.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, sp := range theirs {
		if sp.Type != "virtual" && (sp.Type != "mountpoint" || sp.Name != name) {
			continue
		}

		if _, err := other.Trash(t.Context(), sp); !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "has no trash of its own") {
			t.Errorf("the trash of %s %s: %v", sp.Type, sp.Name, err)
		}
	}

	if !slices.ContainsFunc(theirs, func(s Space) bool { return s.Type == "mountpoint" && s.Name == name && !s.HasTrash() }) {
		t.Errorf("no share received named %s in %+v", name, theirs)
	}

	// an accepted share is read in the Shares space under its name, as list_shared_with_me says
	shares, err := other.Space(t.Context(), "Shares")
	if err != nil {
		t.Fatal(err)
	}

	if text, err := other.Read(t.Context(), shares, name); err != nil || string(text) != "# Shared" {
		t.Errorf("reading the share in %+v: %q %v", shares, text, err)
	}

	if _, err := other.Hide(t.Context(), name, true); err != nil {
		t.Fatal(err)
	}

	if again, err := other.SharedWithMe(t.Context()); err != nil || !slices.ContainsFunc(again, func(r Received) bool { return r.Name == name && r.Hidden && r.Accepted }) {
		t.Errorf("hidden %+v %v", again, err)
	}

	if it, err := other.ItemByID(t.Context(), withThem[i].ItemID); err != nil || it.SpaceName != name {
		t.Errorf("the hidden file by its id %+v %v", it, err)
	}

	for _, g := range []string{shared[0].ID, link.ID} {
		if err := c.RemovePermission(t.Context(), personal, name, g); err != nil {
			t.Fatal(err)
		}
	}

	if err := c.RemovePermission(t.Context(), personal, name, link.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing twice: %v", err)
	}

	if handbook, err := c.Space(t.Context(), "Handbook"); err == nil {
		members, err := c.Permissions(t.Context(), handbook, "")
		if err != nil || !slices.ContainsFunc(members.Grants, func(g Grant) bool { return g.To != nil && g.To.ID == me.ID }) {
			t.Errorf("the members of the Handbook %+v %v", members, err)
		}
	}
}

func TestLiveAProjectSpaceIsMadeSharedDisabledAndDeleted(t *testing.T) {
	c, cloud, _ := live(t)
	other := peer(t, cloud)

	name := fmt.Sprintf("opencloud-mcp-space-%d", time.Now().UnixNano())

	made, err := c.CreateSpace(t.Context(), name, "made by the live test", 1<<30)
	if errors.Is(err, ErrDenied) {
		t.Skipf("needs: a user who may create spaces, like the demo's alice (%v)", err)
	}

	if err != nil || made.Name != name || made.Type != "project" || made.Quota == nil || made.Quota.Total != 1<<30 {
		t.Fatalf("the space %+v %v", made, err)
	}

	t.Cleanup(func() {
		// t.Context is done by the time a cleanup runs
		ctx := context.Background()

		sp, err := c.Space(ctx, made.ID)
		if errors.Is(err, ErrSpaceNotFound) {
			return
		}

		if err == nil && !sp.Disabled {
			err = c.DisableSpace(ctx, sp)
			sp.Disabled = true
		}

		if err == nil {
			err = c.DeleteSpace(ctx, sp)
		}

		if err != nil {
			t.Errorf("removing the space %s: %v", name, err)
		}
	})

	sp, err := c.Space(t.Context(), made.ID)
	if err != nil {
		t.Fatal(err)
	}

	if err := c.Write(t.Context(), sp, ".space/readme.md", []byte("# Readme")); err != nil {
		t.Fatal(err)
	}

	renamed, desc, quota, readme := name+"-renamed", "changed by the live test", int64(2<<30), ".space/readme.md"

	changed, err := c.UpdateSpace(t.Context(), sp, SpaceChange{Name: &renamed, Description: &desc, Quota: &quota, Readme: &readme})
	if err != nil {
		t.Fatal(err)
	}

	got, err := c.SpaceInfo(t.Context(), sp)
	if err != nil || got.Name != renamed || got.Description != desc || got.Quota == nil || got.Quota.Total != quota || got.Readme != readme || got.Link == "" {
		t.Errorf("the changed space %+v %+v %v", changed, got, err)
	}

	if _, err := c.UpdateSpace(t.Context(), sp, SpaceChange{Image: new(".space")}); !errors.Is(err, ErrNotAFile) {
		t.Errorf("a folder as the image: %v", err)
	}

	them, err := other.Me(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	added, err := c.Share(t.Context(), sp, "", []Person{them.Person}, "Can view", time.Time{})
	if err != nil || len(added) != 1 || added[0].Role != "Can view" {
		t.Fatalf("the member %+v %v", added, err)
	}

	if _, err := other.Space(t.Context(), made.ID); err != nil {
		t.Errorf("the member does not see the space: %v", err)
	}

	edit := "Can edit"
	if m, err := c.UpdatePermission(t.Context(), sp, "", added[0].ID, Change{Role: &edit}); err != nil || m.Role != edit {
		t.Errorf("the changed member %+v %v", m, err)
	}

	if err := c.RemovePermission(t.Context(), sp, "", added[0].ID); err != nil {
		t.Fatal(err)
	}

	if err := c.DeleteSpace(t.Context(), sp); !errors.Is(err, ErrDenied) {
		t.Errorf("deleting a space that is not disabled: %v", err)
	}

	for range 2 {
		if err := c.DisableSpace(t.Context(), sp); err != nil {
			t.Fatal(err)
		}
	}

	if sp, err = c.Space(t.Context(), made.ID); err != nil || !sp.Disabled {
		t.Fatalf("the disabled space %+v %v", sp, err)
	}

	if got, err := c.SpaceInfo(t.Context(), sp); err != nil || !got.Disabled || got.Name != sp.Name {
		t.Errorf("the disabled space's details %+v %v", got, err)
	}

	if err := c.RestoreSpace(t.Context(), sp); err != nil {
		t.Fatal(err)
	}

	if sp, err = c.Space(t.Context(), made.ID); err != nil || sp.Disabled {
		t.Fatalf("the restored space %+v %v", sp, err)
	}

	if err := c.RestoreSpace(t.Context(), sp); err != nil {
		t.Errorf("restoring twice: %v", err)
	}

	if err := c.DisableSpace(t.Context(), sp); err != nil {
		t.Fatal(err)
	}

	sp.Disabled = true
	if err := c.DeleteSpace(t.Context(), sp); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Space(t.Context(), made.ID); !errors.Is(err, ErrSpaceNotFound) {
		t.Errorf("the deleted space: %v", err)
	}
}

func TestLiveAFileIsTaggedAndUntagged(t *testing.T) {
	c, _, _ := live(t)

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	personal := spaces[slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })]
	name := fmt.Sprintf("opencloud-mcp-tags-%d.md", time.Now().UnixNano())

	if err := c.Write(t.Context(), personal, name, []byte("# Tagged")); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := c.dav(personal).Remove("/" + name); err != nil {
			t.Errorf("removing %s: %v", name, err)
		}
	})

	for range 2 {
		if tags, err := c.Tag(t.Context(), personal, name, []string{"invoice", " 2026 ", "invoice"}); err != nil || !slices.Equal(tags, []string{"2026", "invoice"}) {
			t.Fatalf("tagged %v %v", tags, err)
		}
	}

	if tags, err := c.Tag(t.Context(), personal, name, []string{"2026", "paid"}); err != nil || !slices.Equal(tags, []string{"2026", "invoice", "paid"}) {
		t.Errorf("tagged again %v %v", tags, err)
	}

	if it, err := c.Item(t.Context(), personal, name); err != nil || len(it.Tags) != 3 {
		t.Errorf("the item's tags %v %v", it.Tags, err)
	}

	// a folder's children come with their type, tags and link, which the folder view shows
	entries, err := c.List(t.Context(), personal, "")
	if i := slices.IndexFunc(entries, func(e Entry) bool { return e.Path == name }); err != nil || i < 0 ||
		entries[i].MIMEType != "text/markdown" || len(entries[i].Tags) != 3 || !strings.Contains(entries[i].Link, "/f/") {
		t.Errorf("the file among the children %+v %v", entries, err)
	}

	if tags, err := c.Untag(t.Context(), personal, name, []string{"invoice", "never"}); err != nil || !slices.Equal(tags, []string{"2026", "paid"}) {
		t.Errorf("untagged %v %v", tags, err)
	}

	// OpenCloud gathers the tags in use from its search index, which takes a tag in the background
	all, err := c.Tags(t.Context())
	for deadline := time.Now().Add(30 * time.Second); err == nil && !slices.Contains(all, "paid") && time.Now().Before(deadline); {
		time.Sleep(time.Second)
		all, err = c.Tags(t.Context())
	}

	if err != nil || !slices.Contains(all, "paid") {
		t.Errorf("the tags in use %v %v", all, err)
	}

	if _, err := c.Tag(t.Context(), personal, name, []string{"a,b"}); err == nil {
		t.Error("a tag with a comma")
	}
}

func TestLiveTheActivitiesAndNotifications(t *testing.T) {
	c, cloud, _ := live(t)
	other := peer(t, cloud)

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	personal := spaces[slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })]
	name := fmt.Sprintf("opencloud-mcp-notice-%d.md", time.Now().UnixNano())

	if err := c.Write(t.Context(), personal, name, []byte("# Notice")); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := c.dav(personal).Remove("/" + name); err != nil {
			t.Errorf("removing %s: %v", name, err)
		}
	})

	them, err := other.Me(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := c.Share(t.Context(), personal, name, []Person{them.Person}, "Can view", time.Time{}); err != nil {
		t.Fatal(err)
	}

	// both are written by services that take the events in the background
	var (
		notice     Notification
		activities []Activity
	)

	for range 20 {
		all, err := other.Notifications(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		if i := slices.IndexFunc(all, func(n Notification) bool { return strings.Contains(n.Message, name) }); i >= 0 {
			notice = all[i]
		}

		if activities, err = c.Activities(t.Context(), personal, name, 10); err != nil {
			t.Fatal(err)
		}

		if notice.ID != "" && len(activities) > 0 {
			break
		}

		time.Sleep(500 * time.Millisecond)
	}

	if notice.ID == "" || notice.ObjectType != "share" || notice.When.IsZero() {
		t.Errorf("no notification of the share %+v", notice)
	}

	if len(activities) == 0 || !strings.Contains(activities[0].Message, name) || strings.Contains(activities[0].Message, "{") || activities[0].When.IsZero() {
		t.Errorf("the activities %+v", activities)
	}

	for range 2 {
		if err := other.Dismiss(t.Context(), []string{notice.ID}); err != nil {
			t.Fatal(err)
		}
	}

	if all, err := other.Notifications(t.Context()); err != nil || slices.ContainsFunc(all, func(n Notification) bool { return n.ID == notice.ID }) {
		t.Errorf("the dismissed notification is there %+v %v", all, err)
	}
}

func TestLiveADocumentIsMadeAndOpened(t *testing.T) {
	c, _, _ := live(t)

	apps, err := c.Apps(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(apps, func(a App) bool { return slices.Contains(a.Creates, "odt") })
	if i < 0 {
		t.Skipf("needs: an office app in opencloud, like the demo's Collabora (apps %+v)", apps)
	}

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	personal := spaces[slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })]
	dir := fmt.Sprintf("opencloud-mcp-office-%d", time.Now().UnixNano())

	t.Cleanup(func() {
		if err := c.dav(personal).RemoveAll("/" + dir); err != nil {
			t.Errorf("removing %s: %v", dir, err)
		}
	})

	if err := c.CreateDocument(t.Context(), personal, dir+"/q4.odt"); err != nil {
		t.Fatal(err)
	}

	if err := c.CreateDocument(t.Context(), personal, dir+"/q4.odt"); !errors.Is(err, ErrExists) {
		t.Errorf("a document onto a file: %v", err)
	}

	if err := c.CreateDocument(t.Context(), personal, dir+"/q4.xyz"); !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "odt") {
		t.Errorf("a type no app makes: %v", err)
	}

	link, err := c.OpenInApp(t.Context(), personal, dir+"/q4.odt", apps[i].Name)
	if err != nil || !strings.HasPrefix(link, c.base) || !strings.Contains(link, "app="+apps[i].Name) {
		t.Errorf("the link %q %v", link, err)
	}

	if link, err := c.OpenInApp(t.Context(), personal, dir+"/q4.odt", strings.ToLower(apps[i].Name)); err != nil || !strings.Contains(link, "app="+apps[i].Name) {
		t.Errorf("the app's name in lower case: %q %v", link, err)
	}

	if apps[i].Name == "CollaboraOnline" {
		if link, err := c.OpenInApp(t.Context(), personal, dir+"/q4.odt", "Collabora"); err != nil || !strings.Contains(link, "app=CollaboraOnline") {
			t.Errorf("the start of the app's name: %q %v", link, err)
		}
	}

	if _, err := c.OpenInApp(t.Context(), personal, dir+"/q4.odt", "no such app"); !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), apps[i].Name) {
		t.Errorf("an app OpenCloud does not know: %v", err)
	}

	if _, err := c.OpenInApp(t.Context(), personal, dir, ""); !errors.Is(err, ErrNotAFile) {
		t.Errorf("a folder in an app: %v", err)
	}
}

// TestLiveTheTextOfADocumentIsFound needs an OpenCloud that extracts the text of documents, as the
// demo does with Tika; it skips where OpenCloud does not offer full-text search.
func TestLiveTheTextOfADocumentIsFound(t *testing.T) {
	c, _, _ := live(t)

	if !searchesText(t, c) {
		t.Skip("needs: opencloud with content extraction, like the demo's tika")
	}

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	personal := spaces[slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })]
	dir := fmt.Sprintf("opencloud-mcp-text-%d", time.Now().UnixNano())

	t.Cleanup(func() {
		if err := c.dav(personal).RemoveAll("/" + dir); err != nil {
			t.Errorf("removing %s: %v", dir, err)
		}
	})

	// a word no name holds, so only the text can find it
	word := "zanzibarite" + strings.Repeat(string(rune('a'+time.Now().UnixNano()%26)), 3)
	if err := c.Write(t.Context(), personal, dir+"/figures.md", []byte("The quarterly figures mention "+word+" twice.")); err != nil {
		t.Fatal(err)
	}

	// the text is extracted in the background
	deadline := time.Now().Add(60 * time.Second)

	for {
		hits, err := c.SearchDAV(t.Context(), &personal, fmt.Sprintf(`content:%q`, word), 5)
		if err != nil {
			t.Fatal(err)
		}

		if slices.ContainsFunc(hits, func(h Hit) bool { return h.Path == dir+"/figures.md" }) {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("%s is not found by its text: %+v", word, hits)
		}

		time.Sleep(time.Second)
	}
}

// searchesText tells whether OpenCloud offers full-text search, which it does with a content
// extractor like the demo's Tika
func searchesText(t *testing.T, c *Client) bool {
	t.Helper()

	var caps struct {
		OCS struct {
			Data struct {
				Capabilities struct {
					Files struct {
						FullTextSearch bool `json:"full_text_search"`
					} `json:"files"`
				} `json:"capabilities"`
			} `json:"data"`
		} `json:"ocs"`
	}

	if _, err := c.getJSON(t.Context(), c.base+"/ocs/v1.php/cloud/capabilities?format=json", &caps); err != nil {
		t.Fatal(err)
	}

	return caps.OCS.Data.Capabilities.Files.FullTextSearch
}

func TestLiveAFolderSharedWithThePeerIsWorkedIn(t *testing.T) {
	c, cloud, _ := live(t)
	sharedFolderIsWorkedIn(t, c, peer(t, cloud), searchesText(t, c))
}

func TestLiveASharedFolderIsFoundByItsNameAndSearchedIn(t *testing.T) {
	c, cloud, _ := live(t)
	other := peer(t, cloud)
	ctx := t.Context()

	if !hasGraphSearch(t, other) {
		t.Skip("needs: an opencloud with LibreGraph's search")
	}

	them, err := other.Me(ctx)
	if err != nil {
		t.Fatal(err)
	}

	spaces, err := c.Spaces(ctx)
	if err != nil {
		t.Fatal(err)
	}

	personal := spaces[slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })]
	name := fmt.Sprintf("opencloud-mcp-found-%d", time.Now().UnixNano())
	query := Query{KQL: fmt.Sprintf("name:%q", "*"+name+"*"), Size: 10}

	if err := c.Write(ctx, personal, name+"/sub/"+name+".md", []byte("# Note")); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := c.Delete(context.WithoutCancel(ctx), personal, name); err != nil {
			t.Errorf("removing %s: %v", name, err)
		}
	})

	if _, err := c.Share(ctx, personal, name, []Person{them.Person}, "can edit", time.Time{}); err != nil {
		t.Fatal(err)
	}

	var res Result

	// the share is accepted and the files are indexed in the background
	for deadline := time.Now().Add(60 * time.Second); len(res.Hits) < 2 && time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		if res, err = other.Search(ctx, nil, query); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Hits) != 2 {
		t.Fatalf("the folder and its file are not found: %+v", res.Hits)
	}

	if spaces, err = other.Spaces(ctx); err != nil {
		t.Fatal(err)
	}

	mount := spaces[slices.IndexFunc(spaces, func(s Space) bool { return s.ID == res.Hits[0].Space })]

	for _, h := range res.Hits {
		if it, err := other.Item(ctx, mount, h.Path); err != nil || h.Space != mount.ID || it.ID != h.ID || it.Path != h.Path || it.Folder != h.Folder {
			t.Errorf("the hit %+v is the item %+v %v", h, it, err)
		}
	}

	byDAV, err := other.SearchDAV(ctx, nil, query.KQL, 10)
	if err != nil || len(byDAV) != 2 || !slices.ContainsFunc(byDAV, func(h Hit) bool { return h.Space == mount.ID && h.Path == "" && h.Folder }) {
		t.Errorf("by WebDAV %+v %v", byDAV, err)
	}

	// the folder itself is a hit too, outside of what is searched
	if byDAV, err = other.SearchDAV(ctx, &mount, query.KQL, 1); err != nil || len(byDAV) != 1 || byDAV[0].Path != "sub/"+name+".md" {
		t.Errorf("in the share by WebDAV %+v %v", byDAV, err)
	}

	var status struct {
		Version string `json:"productversion"`
	}

	if _, err := c.getJSON(ctx, c.base+"/status.php", &status); err != nil {
		t.Fatal(err)
	}

	// 9.3.0 takes no share as a scope, opencloud-eu/opencloud#4411 came after it
	if status.Version == "9.3.0" {
		return
	}

	if res, err = other.Search(ctx, &mount, query); err != nil || len(res.Hits) != 1 || res.Hits[0].Path != "sub/"+name+".md" {
		t.Errorf("in the share %+v %v", res.Hits, err)
	}
}

// sharedFolderIsWorkedIn shares a folder below the top of c's personal space with other, which
// finds it as a mountpoint and reads, writes, lists, looks up, tags and searches in it, and
// deletes, by the paths below the folder as in a space of its own; it searches the text only
// where OpenCloud extracts it.
func sharedFolderIsWorkedIn(t *testing.T, c, other *Client, searchesText bool) {
	t.Helper()

	ctx := t.Context()

	them, err := other.Me(ctx)
	if err != nil {
		t.Fatal(err)
	}

	spaces, err := c.Spaces(ctx)
	if err != nil {
		t.Fatal(err)
	}

	personal := spaces[slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })]
	top := fmt.Sprintf("opencloud-mcp-shared-%d", time.Now().UnixNano())
	dir := top + "/trip"
	word := fmt.Sprintf("kingfisher%d", time.Now().UnixNano())

	if err := c.Write(ctx, personal, dir+"/sub/note.md", []byte("# Note "+word)); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := c.Delete(context.WithoutCancel(ctx), personal, top); err != nil {
			t.Errorf("removing %s: %v", top, err)
		}
	})

	if _, err := c.Share(ctx, personal, dir, []Person{them.Person}, "can edit", time.Time{}); err != nil {
		t.Fatal(err)
	}

	var mount Space

	// a share is accepted, and its mountpoint listed, in the background
	for deadline := time.Now().Add(15 * time.Second); mount.ID == "" && time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		theirs, err := other.Spaces(ctx)
		if err != nil {
			t.Fatal(err)
		}

		if i := slices.IndexFunc(theirs, func(s Space) bool { return s.shared != nil && s.shared.path == dir }); i >= 0 {
			mount = theirs[i]
		}
	}

	if mount.ID == "" || mount.Type != "mountpoint" || mount.Name != "trip" || mount.shared.drive != personal.ID {
		t.Fatalf("%s is no mountpoint of %s: %+v", dir, them.Login, mount)
	}

	if mount.ETag == "" {
		t.Error("the mountpoint has no etag")
	}

	if b, err := other.Read(ctx, mount, "sub/note.md"); err != nil || !strings.Contains(string(b), word) {
		t.Errorf("reading sub/note.md: %q %v", b, err)
	}

	if err := other.Write(ctx, mount, "sub/deeper/reply.md", []byte("# Reply")); err != nil {
		t.Errorf("writing: %v", err)
	}

	if err := other.MakeFolder(ctx, mount, "made"); err != nil {
		t.Errorf("making a folder: %v", err)
	}

	if top, err := other.List(ctx, mount, ""); err != nil || len(top) != 2 {
		t.Errorf("the top %+v %v", top, err)
	}

	if sub, err := other.List(ctx, mount, "sub"); err != nil || len(sub) != 2 || !slices.ContainsFunc(sub, func(e Entry) bool { return e.Path == "sub/deeper" && e.Folder }) {
		t.Errorf("sub %+v %v", sub, err)
	}

	it, err := other.Item(ctx, mount, "sub/note.md")
	if err != nil || it.Space != mount.ID || it.SpaceName != "trip" || it.Path != "sub/note.md" {
		t.Fatalf("sub/note.md %+v %v", it, err)
	}

	if byID, err := other.ItemByID(ctx, it.ID); err != nil || byID.Space != mount.ID || byID.Path != "sub/note.md" {
		t.Errorf("sub/note.md by its id %+v %v", byID, err)
	}

	if top, err := other.Item(ctx, mount, ""); err != nil || top.Space != mount.ID || top.Path != "" || !top.Folder {
		t.Errorf("the top %+v %v", top, err)
	}

	if _, err := other.Tag(ctx, mount, "sub/note.md", []string{"shared-live"}); err != nil {
		t.Errorf("tagging: %v", err)
	}

	if err := other.Favorite(ctx, mount, "sub/note.md", true); err != nil {
		t.Errorf("a favorite: %v", err)
	}

	// the role "can edit" of a share lets see neither versions nor activities, which need ListGrants
	if _, err := other.Versions(ctx, mount, "sub/note.md"); !errors.Is(err, ErrDenied) {
		t.Errorf("the versions: %v", err)
	}

	if _, err := other.Activities(ctx, mount, "", 5); !errors.Is(err, ErrDenied) {
		t.Errorf("the activities: %v", err)
	}

	for _, p := range []string{"", "sub/note.md"} {
		if _, err := other.Permissions(ctx, mount, p); err != nil {
			t.Errorf("the permissions of %q: %v", p, err)
		}
	}

	if _, err := other.Trash(ctx, mount); !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "no trash") {
		t.Errorf("the trash: %v", err)
	}

	// the text is extracted in the background
	for deadline := time.Now().Add(60 * time.Second); searchesText; time.Sleep(time.Second) {
		everywhere, err := other.SearchDAV(ctx, nil, fmt.Sprintf(`content:%q`, word), 5)
		if err != nil {
			t.Fatal(err)
		}

		inMount, err := other.SearchDAV(ctx, &mount, fmt.Sprintf(`content:%q`, word), 5)
		if err != nil {
			t.Fatal(err)
		}

		found := func(hits []Hit) bool {
			return slices.ContainsFunc(hits, func(h Hit) bool { return h.Space == mount.ID && h.Path == "sub/note.md" })
		}

		if found(everywhere) && found(inMount) {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("sub/note.md is not found: everywhere %+v, in the share %+v", everywhere, inMount)
		}
	}

	if err := other.Delete(ctx, mount, "sub/deeper"); err != nil {
		t.Errorf("deleting: %v", err)
	}

	if _, err := c.Read(ctx, personal, dir+"/sub/deeper/reply.md"); !errors.Is(err, ErrNotFound) {
		t.Errorf("what bob deleted is still there: %v", err)
	}
}

// vault is a new vault of the user of c, deleted when the test ends.
func vault(t *testing.T, c *Client) Space {
	t.Helper()

	name := fmt.Sprintf("opencloud-mcp-vault-%d", time.Now().UnixNano())

	// a vault is made by the web app, which sends the content type with the new project space
	var made struct {
		ID string `json:"id"`
	}

	_, err := c.graphDo(t.Context(), http.MethodPost, c.base+"/graph/v1.0/drives", map[string]string{
		"name": name, "driveType": "project", "@libre.graph.contentType": vaultType,
	}, &made)
	if errors.Is(err, ErrDenied) {
		t.Skipf("needs: a user who may create spaces, like the demo's alice (%v)", err)
	} else if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		// t.Context is done by the time a cleanup runs
		ctx := context.Background()
		sp := Space{ID: made.ID, Name: name}

		err := c.DisableSpace(ctx, sp)
		if err == nil {
			sp.Disabled = true
			err = c.DeleteSpace(ctx, sp)
		}

		if err != nil {
			t.Errorf("removing the vault %s: %v", name, err)
		}
	})

	sp, err := c.Space(t.Context(), made.ID)
	if err != nil {
		t.Fatal(err)
	}

	if !sp.Vault {
		t.Skip("needs: vaults enabled")
	}

	return sp
}

func TestLiveAVaultIsKnown(t *testing.T) {
	c, _, _ := live(t)
	sp := vault(t, c)
	name := sp.Name

	if !errors.Is(sp.Readable(), ErrVault) {
		t.Errorf("the vault %+v is readable", sp)
	}

	info, err := c.SpaceInfo(t.Context(), sp)
	if err != nil || !info.Vault {
		t.Errorf("its info %+v, %v", info, err)
	}

	about := "made by the live test"
	if info, err := c.UpdateSpace(t.Context(), sp, SpaceChange{Description: &about}); err != nil || !info.Vault || info.Description != about {
		t.Errorf("changed %+v, %v", info, err)
	}

	spaces, err := c.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	personal := spaces[slices.IndexFunc(spaces, func(s Space) bool { return s.Type == "personal" })]
	// the vault as a client that does not know vaults sees it
	plain := sp
	plain.Vault = false

	for s, p := range map[*Space]string{&plain: name + "-1.md", &personal: name + "-2.md"} {
		if err := c.Write(t.Context(), *s, p, []byte("of the vault test")); err != nil {
			t.Fatal(err)
		}
	}

	t.Cleanup(func() {
		if err := c.dav(personal).Remove("/" + name + "-2.md"); err != nil {
			t.Errorf("removing %s: %v", name, err)
		}
	})

	query := fmt.Sprintf(`name:"*%s*"`, name)

	// the search indexes in the background; with both files in the index a limit of one shows which counts
	for _, s := range []*Space{&plain, &personal} {
		for deadline := time.Now().Add(60 * time.Second); ; time.Sleep(time.Second) {
			hits, err := c.SearchDAV(t.Context(), s, query, 5)
			if err != nil {
				t.Fatal(err)
			}

			if len(hits) > 0 {
				break
			}

			if time.Now().After(deadline) {
				t.Fatalf("the file in %s is not found", s.Name)
			}
		}
	}

	if hits, err := c.SearchDAV(t.Context(), nil, query, 1); err != nil || len(hits) != 1 || hits[0].Space != personal.ID {
		t.Errorf("the search by WebDAV %+v, %v", hits, err)
	}

	if hasGraphSearch(t, c) {
		if res, err := c.Search(t.Context(), nil, Query{KQL: query, Size: 1}); err != nil || res.Total != 1 || len(res.Hits) != 1 || res.Hits[0].Space != personal.ID {
			t.Errorf("the search %+v, %v", res, err)
		}
	}

	if _, err := c.CreateLink(t.Context(), plain, name+"-1.md", "view", "Demo-Pass-2026!", "", time.Time{}); err != nil {
		t.Fatal(err)
	}

	if out, err := c.SharedByMe(t.Context()); err != nil || slices.ContainsFunc(out, func(o Outgoing) bool { return o.Space == sp.ID }) {
		t.Errorf("shared by me %+v, %v", out, err)
	}
}

func TestLiveWhatIsReceivedOfAVaultIsKnownByItsName(t *testing.T) {
	c, cloud, _ := live(t)
	other := peer(t, cloud)

	them, err := other.Me(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	sp := vault(t, c)

	// names as the web app writes them
	const folder, note = "n37q0p64n20e0pm73ivhp2q0tg", "dbse5bjp50gf1b1io0qc4pfjjc"

	if err := c.Write(t.Context(), sp, folder+"/"+folder+"/"+note, []byte("of the vault test")); err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{folder, folder + "/" + folder, folder + "/" + folder + "/" + note} {
		it, err := c.Item(t.Context(), sp, p)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := c.Share(t.Context(), sp, p, []Person{them.Person}, "Can view", time.Time{}); err != nil {
			t.Fatal(err)
		}

		withThem, err := other.SharedWithMe(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		i := slices.IndexFunc(withThem, func(r Received) bool { return r.ItemID == it.ID })
		if i < 0 {
			t.Fatalf("%s is not among the shares %+v", p, withThem)
		}

		if !withThem[i].Accepted {
			if _, err := other.Accept(t.Context(), withThem[i].ID); err != nil {
				t.Fatal(err)
			}
		}

		if _, err := other.ItemByID(t.Context(), it.ID); !errors.Is(err, ErrVault) {
			t.Errorf("%s by id: %v", p, err)
		}
	}

	// the drive of a share carries the id of its space
	_, id, _ := strings.Cut(sp.ID, "$")

	spaces, err := other.Spaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	found := 0

	for _, s := range spaces {
		if s.Type != "mountpoint" || !strings.Contains(s.ID, id) {
			continue
		}

		found++

		if !s.Vault {
			t.Errorf("the drive %+v is not known as a vault's", s)
		}
	}

	if found != 3 {
		t.Errorf("%d drives of the shares, want 3: %+v", found, spaces)
	}

	plain := sp
	plain.Vault = false

	// the search indexes in the background
	for deadline := time.Now().Add(60 * time.Second); ; time.Sleep(time.Second) {
		hits, err := c.SearchDAV(t.Context(), &plain, "name:"+note, 5)
		if err != nil {
			t.Fatal(err)
		}

		if len(hits) > 0 {
			break
		}

		if time.Now().After(deadline) {
			t.Fatal("the file is not found")
		}
	}

	if hits, err := other.SearchDAV(t.Context(), nil, "name:"+note, 5); err != nil || len(hits) != 0 {
		t.Errorf("the search by WebDAV %+v, %v", hits, err)
	}

	if hasGraphSearch(t, other) {
		if res, err := other.Search(t.Context(), nil, Query{KQL: "name:" + note, Size: 5}); err != nil || res.Total != 0 || len(res.Hits) != 0 {
			t.Errorf("the search %+v, %v", res, err)
		}
	}
}
