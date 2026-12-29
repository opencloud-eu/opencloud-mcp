package tools

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud"
	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud/opencloudtest"
)

const token = "app-token-4711"

// viewer is a client that shows views, as an MCP Apps host says in its capabilities.
var viewer = &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{
	Extensions: map[string]any{uiExtension: map[string]any{"mimeTypes": []string{appMIME}}},
}}

const guide = "# Restore\n\nPick a snapshot first.\n\n## A single file\n\nRun lark restore --file PATH.\n\n## Everything\n\nRun lark restore --all."

// connect is a client session on the server, working as alice on a fake OpenCloud with her personal
// space and the project space Docs, beside bob with his own personal space.
func connect(t *testing.T) (*mcp.ClientSession, *opencloudtest.Cloud) {
	cs, _, fake := connectBoth(t)

	return cs, fake
}

// connectBoth is a session as alice and one as bob on the fake OpenCloud of connect.
func connectBoth(t *testing.T) (*mcp.ClientSession, *mcp.ClientSession, *opencloudtest.Cloud) {
	t.Helper()

	fake := opencloudtest.New("alice", token)
	if err := fake.Space("personal-id", "Alice", "personal", map[string]string{"/mine.md": "Alice's own note."}); err != nil {
		t.Fatal(err)
	}

	if err := fake.Space("storage$docs", "Docs", "project", map[string]string{
		"/restore.md":          guide,
		"/guides/install.md":   "Install with apt install larkspur-agent.",
		"/guides/diagram.png":  "\x89PNG\x00",
		"/guides/plain.txt":    "No headings here.",
		"/releases/notes.json": `{"version": "1.2"}`,
	}); err != nil {
		t.Fatal(err)
	}

	fake.Account("bob", "bob-"+token)

	if err := fake.SpaceOf("bob", "bob-id", "Bob", "personal", map[string]string{"/bobs.md": "Bob's own note."}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	cloud, err := opencloud.New(opencloud.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	return session(t, cloud, "alice", token), session(t, cloud, "bob", "bob-"+token), fake
}

// session is a client session on the server as user.
func session(t *testing.T, cloud *opencloud.Cloud, user, tok string) *mcp.ClientSession {
	t.Helper()

	return sessionWith(t, cloud, user, tok, Options{})
}

// sessionWith is a session on a server of these options, working as user.
func sessionWith(t *testing.T, cloud *opencloud.Cloud, user, tok string, opts Options) *mcp.ClientSession {
	t.Helper()

	c, err := cloud.AppToken(user, opencloud.Secret(tok))
	if err != nil {
		t.Fatal(err)
	}

	st, ct := mcp.NewInMemoryTransports()

	opts.Access, opts.Version, opts.Cloud = As(c), "test", cloud.URL()

	ss, err := New(opts).Connect(t.Context(), st, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = ss.Close() })

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, viewer).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = cs.Close() })

	return cs
}

// call is the text a tool answers and whether it is an error.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	var b strings.Builder

	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}

	return b.String(), res.IsError
}

// kinds is every tool by what it does to the user's OpenCloud: it reads, adds or changes.
var kinds = map[string]string{
	"list_spaces": "reads", "get_space": "reads", "create_space": "adds", "update_space": "changes",
	"disable_space": "changes", "restore_space": "adds", "delete_space": "changes",
	"list_space_members": "reads", "add_space_member": "adds", "update_space_member": "changes", "remove_space_member": "changes",

	"list_folder": "reads", "read_file": "reads", "read_section": "reads", "write_file": "changes", "get_item": "reads",
	"create_folder": "adds", "move_item": "changes", "copy_item": "changes", "delete_item": "changes",
	"add_favorite": "adds", "remove_favorite": "changes", "preview_image": "reads",

	"list_documents": "reads", "search": "reads", "list_favorites": "reads",

	"list_trash": "reads", "restore_from_trash": "adds", "delete_from_trash": "changes", "empty_trash": "changes",

	"list_versions": "reads", "read_version": "reads", "restore_version": "changes",

	"list_share_roles": "reads", "list_permissions": "reads", "share_item": "adds", "create_link": "adds",
	"update_permission": "changes", "set_link_password": "changes", "remove_permission": "changes",
	"list_shared_with_me": "reads", "list_shared_by_me": "reads", "accept_share": "adds", "decline_share": "changes",
	"hide_share": "changes",

	"get_me": "reads", "find_users": "reads", "find_groups": "reads",

	"list_tags": "reads", "add_tags": "adds", "remove_tags": "changes",

	"list_activities": "reads", "list_notifications": "reads", "dismiss_notifications": "changes",

	"list_apps": "reads", "open_in_app": "reads", "create_document": "adds",
}

// browsed are the tools whose result the browser shows
var browsed = []string{
	"list_spaces", "get_space", "list_folder", "get_item", "search", "list_tags", "list_favorites", "list_trash", "list_shared_with_me", "list_shared_by_me",
	"create_space", "update_space", "disable_space", "restore_space",
	"write_file", "create_folder", "move_item", "copy_item", "delete_item",
	"restore_from_trash", "delete_from_trash", "empty_trash", "restore_version", "add_tags", "remove_tags",
	"list_apps", "list_documents",
}

// the TypeScript SDK of MCP, LibreChat's among others, takes a schema only as an object and drops
// the whole tool list over a true
func TestEverySchemaOfAToolIsAnObject(t *testing.T) {
	cs, _ := connect(t)

	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	var walk func(tool, at string, schema any)
	walk = func(tool, at string, schema any) {
		s, ok := schema.(map[string]any)
		if !ok {
			t.Errorf("%s: the schema at %s is %v, not an object", tool, at, schema)
			return
		}

		props, _ := s["properties"].(map[string]any)
		for name, sub := range props {
			walk(tool, at+"."+name, sub)
		}

		if items, ok := s["items"]; ok {
			walk(tool, at+"[]", items)
		}
	}

	for _, tool := range res.Tools {
		for at, schema := range map[string]any{"input": tool.InputSchema, "output": tool.OutputSchema} {
			if schema == nil {
				continue
			}

			b, err := json.Marshal(schema)
			if err != nil {
				t.Fatal(err)
			}

			var v any
			if err := json.Unmarshal(b, &v); err != nil {
				t.Fatal(err)
			}

			walk(tool.Name, at, v)
		}
	}
}

func TestTheToolsOfTheBrowserKeepTheModelFromRepeatingIt(t *testing.T) {
	cs, _ := connect(t)

	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	desc := map[string]string{}
	for _, tool := range res.Tools {
		desc[tool.Name] = tool.Description
	}

	for _, name := range browsed {
		if !strings.HasSuffix(desc[name], inView) {
			t.Errorf("%s does not say the view shows it: %q", name, desc[name])
		}
	}

	if !strings.Contains(desc["list_folder"], "call search once") {
		t.Errorf("list_folder does not point to search: %q", desc["list_folder"])
	}

	if d := (&tools{}).listFolderDescription(); strings.Contains(d, "search") {
		t.Errorf("without search list_folder still points to it: %q", d)
	}

	got := cs.InitializeResult().Instructions
	for _, want := range []string{"instead of listing the items again", "one such call", "instead of repeating its text", "call search once"} {
		if !strings.Contains(got, want) {
			t.Errorf("the instructions %q miss %q", got, want)
		}
	}

	if got := instructions(true, false); strings.Contains(got, "search once") {
		t.Errorf("without search the instructions still point to it: %q", got)
	}

	if got := instructions(false, false); got != "" {
		t.Errorf("without a tool of the browser the instructions are %q", got)
	}
}

// the demo's LibreChat gets the instructions as text of its own, as it fetches none behind OAuth
func TestTheDemoGivesLibreChatTheInstructions(t *testing.T) {
	compose, err := os.ReadFile("../../compose.yaml")
	if err != nil {
		t.Fatal(err)
	}

	m := regexp.MustCompile(`serverInstructions: >-\n((?: {12}.*\n)+)`).FindSubmatch(compose)
	if m == nil {
		t.Fatal("compose.yaml gives LibreChat no serverInstructions")
	}

	if got := strings.Join(strings.Fields(string(m[1])), " "); got != instructions(true, true) {
		t.Errorf("compose.yaml gives LibreChat\n%q\nbut the server says\n%q", got, instructions(true, true))
	}
}

func TestTheToolsSayWhatTheyChange(t *testing.T) {
	cs, _ := connect(t)

	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Tools) != len(kinds) {
		t.Errorf("%d tools, want %d", len(res.Tools), len(kinds))
	}

	for _, tool := range res.Tools {
		a := tool.Annotations
		if a == nil || tool.Description == "" || tool.InputSchema == nil {
			t.Fatalf("%s lacks annotations, a description or a schema", tool.Name)
		}

		if a.OpenWorldHint == nil || *a.OpenWorldHint {
			t.Errorf("%s is marked open world", tool.Name)
		}

		got := "reads"

		switch {
		case a.ReadOnlyHint:
		case a.DestructiveHint == nil:
			t.Errorf("%s writes but does not say whether it removes", tool.Name)
		case *a.DestructiveHint:
			got = "changes"
		default:
			got = "adds"
		}

		if want, ok := kinds[tool.Name]; !ok || got != want {
			t.Errorf("%s %s, want %q", tool.Name, got, want)
		}
	}
}

func TestTheSpacesAndAFolderAreListed(t *testing.T) {
	cs, _ := connect(t)

	if out, isErr := call(t, cs, "list_spaces", nil); isErr || out != "Alice (personal, id personal-id)\nDocs (project, id storage$docs)\n" {
		t.Errorf("spaces %q", out)
	}

	out, isErr := call(t, cs, "list_folder", map[string]any{"space": "docs", "path": "guides"})
	if isErr || !strings.Contains(out, "guides/install.md (40 bytes)\n") || !strings.Contains(out, "guides/diagram.png") {
		t.Errorf("list %q", out)
	}

	if out, _ = call(t, cs, "list_folder", map[string]any{"space": "storage$docs"}); !strings.Contains(out, "guides/\n") || !strings.Contains(out, "restore.md (") {
		t.Errorf("the top by id %q", out)
	}
}

func TestAFileStillProcessedIsSaidSo(t *testing.T) {
	cs, fake := connect(t)

	fake.Processing("storage$docs", "guides/install.md", true)

	if out, isErr := call(t, cs, "read_file", map[string]any{"space": "Docs", "path": "guides/install.md"}); !isErr || !strings.Contains(out, "after its upload; try again in a moment") {
		t.Errorf("read %q", out)
	}
}

func TestAFileAndASectionAreRead(t *testing.T) {
	cs, _ := connect(t)

	if out, isErr := call(t, cs, "read_file", map[string]any{"space": "Docs", "path": "/guides/install.md"}); isErr || out != "Install with apt install larkspur-agent." {
		t.Errorf("read %q", out)
	}

	if out, isErr := call(t, cs, "read_file", map[string]any{"space": "Docs", "path": "releases/notes.json"}); isErr || out != `{"version": "1.2"}` {
		t.Errorf("other text %q", out)
	}

	if out, isErr := call(t, cs, "read_file", map[string]any{"space": "Docs", "path": "guides/diagram.png"}); !isErr || !strings.Contains(out, "not a text file or PDF") {
		t.Errorf("an image %q", out)
	}

	if out, isErr := call(t, cs, "read_section", map[string]any{"space": "Docs", "path": "restore.md", "heading": "single file"}); isErr ||
		out != "## A single file\n\nRun lark restore --file PATH." {
		t.Errorf("section %q", out)
	}

	if out, isErr := call(t, cs, "read_section", map[string]any{"space": "Docs", "path": "restore.md", "heading": "Downgrade"}); !isErr ||
		!strings.Contains(out, `restore.md has no heading "Downgrade"; its headings are: # Restore; ## A single file; ## Everything`) {
		t.Errorf("a missing heading %q", out)
	}

	if out, isErr := call(t, cs, "read_section", map[string]any{"space": "Docs", "path": "guides/plain.txt", "heading": "Intro"}); !isErr ||
		!strings.Contains(out, "has no headings") {
		t.Errorf("a document without headings %q", out)
	}
}

func TestAFileIsWrittenAndFound(t *testing.T) {
	cs, fake := connect(t)

	if out, isErr := call(t, cs, "write_file", map[string]any{"space": "Docs", "path": "/notes/case-17.md", "content": "Restore failed."}); isErr ||
		out != "Wrote notes/case-17.md in Docs (15 bytes)." {
		t.Fatalf("write %q", out)
	}

	if out, _ := call(t, cs, "read_file", map[string]any{"space": "Docs", "path": "notes/case-17.md"}); out != "Restore failed." {
		t.Errorf("read back %q", out)
	}

	out, isErr := call(t, cs, "search", map[string]any{"space": "Docs", "query": "restore"})
	if isErr || !strings.Contains(out, "restore.md") || !strings.Contains(out, "notes/case-17.md: <mark>restore</mark>") {
		t.Errorf("search %q", out)
	}

	// each word on its own, in any order
	if out, _ := call(t, cs, "search", map[string]any{"space": "Docs", "query": "md install"}); !strings.Contains(out, "guides/install.md") || strings.Contains(out, "restore.md") {
		t.Errorf("by words %q", out)
	}

	if out, _ := call(t, cs, "search", map[string]any{"space": "Docs", "query": "nothing like it"}); out != `Nothing in Docs matches (name:"*nothing*" OR content:"nothing") AND (name:"*like*" OR content:"like") AND (name:"*it*" OR content:"it").` {
		t.Errorf("no hits %q", out)
	}

	// the personal space is never searched for Docs
	if out, _ := call(t, cs, "search", map[string]any{"space": "Docs", "query": "own note"}); strings.Contains(out, "mine.md") {
		t.Errorf("a search crossed spaces %q", out)
	}

	// without a space it looks in every space, and says whose each hit is
	if out, _ := call(t, cs, "search", map[string]any{"query": "own note"}); out != "Alice: mine.md: <mark>own</mark> <mark>note</mark>\n" {
		t.Errorf("across spaces %q", out)
	}

	if fake.Wrong.Load() != 0 {
		t.Errorf("%d requests went without the token", fake.Wrong.Load())
	}
}

func TestASearchGivesTheViewItsFilter(t *testing.T) {
	cs, _ := connect(t)

	args := map[string]any{"space": "Docs", "query": "restore", "tags": []any{"final"}, "type": "document", "modifiedAfter": "2026-01-31"}

	got, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "search", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}

	if shown, _ := got.StructuredContent.(map[string]any); got.IsError || !reflect.DeepEqual(shown["filter"], args) {
		t.Errorf("what the view of search shows %v", got.StructuredContent)
	}

	// favorites are no search the view could filter
	got, err = cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_favorites", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}

	if shown, _ := got.StructuredContent.(map[string]any); got.IsError || shown["filter"] != nil {
		t.Errorf("what the view of list_favorites shows %v", got.StructuredContent)
	}
}

func TestTheViewNamesWhatALookupLookedFor(t *testing.T) {
	cs, _ := connect(t)

	got, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "find_users", Arguments: map[string]any{"query": "bob"}})
	if err != nil {
		t.Fatal(err)
	}

	shown, _ := got.StructuredContent.(map[string]any)
	if found, _ := shown["people"].([]any); got.IsError || shown["query"] != "bob" || len(found) != 1 {
		t.Errorf("what the view of find_users shows %v", got.StructuredContent)
	}
}

func TestTheDocumentsNameTheirSpace(t *testing.T) {
	cs, _ := connect(t)

	got, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_documents", Arguments: map[string]any{"space": "Docs"}})
	if err != nil {
		t.Fatal(err)
	}

	// the browser's breadcrumb goes through the space by its name
	shown, _ := got.StructuredContent.(map[string]any)
	if sp, _ := shown["space"].(map[string]any); got.IsError || sp["name"] != "Docs" || sp["id"] != "storage$docs" {
		t.Errorf("what the view of list_documents shows %v", got.StructuredContent)
	}
}

func TestTheAggregationsAreOutlined(t *testing.T) {
	cs, _ := connect(t)

	out, isErr := call(t, cs, "search", map[string]any{
		"space": "Docs", "query": "restore",
		"aggregations": []map[string]any{{"field": "name", "sortBy": "keyAsString", "subAggregations": []map[string]any{{"field": "size", "metric": "sum"}}}},
	})
	if isErr || !strings.HasPrefix(out, "1 matches in all.\nname:\n  restore.md: 1\n    sum of size: ") {
		t.Errorf("aggregations %q", out)
	}

	// with aggregations and no limit the hits stay out
	if strings.Contains(out, "Docs: restore.md") {
		t.Errorf("hits besides the aggregations %q", out)
	}

	out, isErr = call(t, cs, "search", map[string]any{"space": "Docs", "query": "restore", "limit": 5, "sortBy": "name", "aggregations": []map[string]any{{"field": "size", "metric": "sum"}}})
	if isErr || !strings.HasPrefix(out, "restore.md") || !strings.Contains(out, "\nsum of size: ") {
		t.Errorf("hits and aggregations %q", out)
	}

	// a metric adds no level to the three of the buckets
	out, isErr = call(t, cs, "search", map[string]any{"space": "Docs", "query": "restore", "aggregations": []map[string]any{{"field": "mimeType", "subAggregations": []map[string]any{{"field": "name", "subAggregations": []map[string]any{{"field": "size", "subAggregations": []map[string]any{{"field": "size", "metric": "max"}}}}}}}}})
	if isErr || !strings.HasPrefix(out, "1 matches in all.\nmimeType:\n  text/markdown: 1\n    name:\n      restore.md: 1\n        size:\n          ") || !strings.Contains(out, "\n            max of size: ") {
		t.Errorf("a metric below three levels of buckets %q", out)
	}

	out, isErr = call(t, cs, "search", map[string]any{"space": "Docs", "query": "restore", "aggregations": slices.Repeat([]map[string]any{{"field": "size", "metric": "sum"}}, 17)})
	if !isErr || !strings.Contains(out, "at most 16 aggregations") {
		t.Errorf("17 aggregations %q", out)
	}
}

func TestTheHitsAreOrderedByAField(t *testing.T) {
	cs, _ := connect(t)

	names := func(descending bool) []string {
		out, isErr := call(t, cs, "search", map[string]any{"space": "Docs", "type": "file", "limit": 200, "sortBy": "name", "descending": descending})
		if isErr {
			t.Fatalf("ordered by name %q", out)
		}

		var got []string
		for line := range strings.Lines(out) {
			name, _, _ := strings.Cut(path.Base(strings.TrimSpace(line)), ":")
			got = append(got, name)
		}

		return got
	}

	up, down := names(false), names(true)
	if len(up) < 2 || !slices.IsSorted(up) {
		t.Errorf("by name %q", up)
	}

	slices.Reverse(down)

	if !slices.Equal(up, down) {
		t.Errorf("by name descending %q, ascending %q", down, up)
	}

	if out, isErr := call(t, cs, "search", map[string]any{"space": "Docs", "type": "file", "sortBy": "mtime"}); !isErr || !strings.Contains(out, "not sortable") {
		t.Errorf("ordered by mtime %q", out)
	}
}

func TestAnAggregationAloneIsOverEveryFile(t *testing.T) {
	cs, fake := connect(t)

	out, isErr := call(t, cs, "search", map[string]any{"space": "Docs", "aggregations": []map[string]any{{"field": "size", "metric": "sum"}}})
	if isErr || !strings.Contains(out, "sum of size: ") || !slices.Equal(fake.Searches(), []string{"mediatype:file"}) {
		t.Errorf("an aggregation alone %q, asked %q", out, fake.Searches())
	}

	for _, field := range []string{"mediatype", "lastModifiedDateTime"} {
		out, isErr = call(t, cs, "search", map[string]any{"space": "Docs", "aggregations": []map[string]any{{"field": field}}})
		if !isErr || !strings.Contains(out, field) || !strings.Contains(out, "mimeType") {
			t.Errorf("the aggregation of %s %q", field, out)
		}
	}
}

func TestWithoutGraphSearchTheSearchGoesByWebDAV(t *testing.T) {
	_, _, fake := connectBoth(t)
	fake.NoGraphSearch.Store(true)

	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	cloud, err := opencloud.New(opencloud.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	// on an OpenCloud without the route the Graph search says how to start the server
	cs := session(t, cloud, "alice", token)
	if out, isErr := call(t, cs, "search", map[string]any{"space": "Docs", "query": "restore"}); !isErr || !strings.Contains(out, "with --no-graph-search") {
		t.Errorf("graph search on 9.2.0 %q", out)
	}

	cs = sessionWith(t, cloud, "alice", token, Options{NoGraphSearch: true})

	if out, isErr := call(t, cs, "search", map[string]any{"space": "Docs", "query": "restore"}); isErr || out != "restore.md: <mark>restore</mark>\n" {
		t.Errorf("search %q", out)
	}

	if out, isErr := call(t, cs, "search", map[string]any{"query": "own note"}); isErr || out != "Alice: mine.md: <mark>own</mark> <mark>note</mark>\n" {
		t.Errorf("across spaces %q", out)
	}

	if out, isErr := call(t, cs, "list_favorites", nil); isErr || !strings.HasPrefix(out, "Nothing in any space matches is:favorite") {
		t.Errorf("favorites %q", out)
	}

	// the inputs only LibreGraph serves are not offered at all
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, tool := range tools.Tools {
		if tool.Name != "search" {
			continue
		}

		schema, _ := json.Marshal(tool.InputSchema)
		for _, graphOnly := range []string{"aggregations", "sortBy", "descending", "offset"} {
			if strings.Contains(string(schema), `"`+graphOnly+`"`) {
				t.Errorf("the WebDAV search offers %s", graphOnly)
			}
		}

		if !strings.Contains(string(schema), `"kql"`) || !strings.Contains(string(schema), `"limit"`) {
			t.Errorf("the WebDAV search lacks its inputs %s", schema)
		}
	}
}

func TestTheFiltersBecomeOneQuery(t *testing.T) {
	cs, fake := connect(t)

	_, isErr := call(t, cs, "search", map[string]any{
		"space": "Docs", "query": "report", "folder": "/guides/", "tags": []string{"final"}, "type": "pdf",
		"modifiedAfter": "2026-01-31", "modifiedBefore": "2026-02-01T12:00:00+01:00", "largerThan": 1000, "favorites": true,
	})
	if isErr {
		t.Fatal("the search failed")
	}

	if out, _ := call(t, cs, "list_favorites", nil); !strings.HasPrefix(out, "Nothing in any space matches is:favorite") {
		t.Errorf("favorites %q", out)
	}

	want := []string{
		`(name:"*report*" OR content:"report") AND path:"./guides" AND tag:("final") AND mediatype:pdf AND mtime>"2026-01-31T00:00:00Z" AND ` +
			`mtime<"2026-02-01T11:00:00Z" AND size>1000 AND is:favorite`,
		"is:favorite",
	}
	if got := fake.Searches(); !slices.Equal(got, want) {
		t.Errorf("queries %q", got)
	}
}

func TestAFavoriteIsAddedListedAndRemoved(t *testing.T) {
	cs, _ := connect(t)

	for range 2 {
		if out, isErr := call(t, cs, "add_favorite", map[string]any{"space": "Docs", "path": "/guides/install.md"}); isErr || out != "guides/install.md in Docs is a favorite." {
			t.Fatalf("add %q", out)
		}
	}

	if out, _ := call(t, cs, "list_favorites", nil); out != "Docs: guides/install.md\n" {
		t.Errorf("list %q", out)
	}

	for range 2 {
		if out, isErr := call(t, cs, "remove_favorite", map[string]any{"space": "Docs", "path": "guides/install.md"}); isErr || out != "guides/install.md in Docs is no favorite." {
			t.Fatalf("remove %q", out)
		}
	}

	if out, _ := call(t, cs, "list_favorites", map[string]any{"space": "Docs"}); out != "Nothing in Docs matches is:favorite." {
		t.Errorf("list after removing %q", out)
	}

	if out, isErr := call(t, cs, "add_favorite", map[string]any{"space": "Docs", "path": "nope.md"}); !isErr || !strings.Contains(out, "is not in the space Docs") {
		t.Errorf("a missing file %q", out)
	}
}

func TestTheFileToolsWork(t *testing.T) {
	cs, fake := connect(t)

	steps := []struct {
		tool string
		args map[string]any
		want string
	}{
		{"create_folder", map[string]any{"space": "Docs", "path": "/archive/2026/"}, "archive/2026 is a folder in Docs."},
		{"create_folder", map[string]any{"space": "Docs", "path": "archive/2026"}, "archive/2026 is a folder in Docs."},
		{"copy_item", map[string]any{"space": "Docs", "path": "restore.md", "to": "archive/2026/restore.md"}, "Copied restore.md in Docs to archive/2026/restore.md in Docs."},
		{"copy_item", map[string]any{"space": "Docs", "path": "guides", "to": "from-docs/guides", "toSpace": "Alice"}, "Copied guides in Docs to from-docs/guides in Alice."},
		{"move_item", map[string]any{"space": "Docs", "path": "archive/2026/restore.md", "to": "archive/old.md"}, "Moved archive/2026/restore.md to archive/old.md in Docs."},
		{"delete_item", map[string]any{"space": "Docs", "path": "archive"}, "Deleted archive from Docs; it is in the trash of Docs now."},
	}

	for _, s := range steps {
		if out, isErr := call(t, cs, s.tool, s.args); isErr || out != s.want {
			t.Fatalf("%s: %q", s.tool, out)
		}
	}

	if out, _ := call(t, cs, "read_file", map[string]any{"space": "Alice", "path": "from-docs/guides/install.md"}); out != "Install with apt install larkspur-agent." {
		t.Errorf("the copy in the other space %q", out)
	}

	out, isErr := call(t, cs, "get_item", map[string]any{"space": "Docs", "path": "guides/install.md"})
	if isErr || !strings.HasPrefix(out, "guides/install.md in Docs, id storage$docs!") || !strings.Contains(out, "text/markdown, 40 bytes, changed ") ||
		!strings.Contains(out, "the user may: content/read, standard/delete, deleted/delete\n") || !strings.Contains(out, "opens at https://cloud.example.com/f/") {
		t.Errorf("get_item %q", out)
	}

	if out, _ := call(t, cs, "get_item", map[string]any{"space": "Docs"}); !strings.HasPrefix(out, "the top in Docs") || !strings.Contains(out, "a folder") {
		t.Errorf("the top %q", out)
	}

	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2000, 1000))); err != nil {
		t.Fatal(err)
	}

	if err := fake.Put("storage$docs", "/team.png", pic.String()); err != nil {
		t.Fatal(err)
	}

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "preview_image", Arguments: map[string]any{"space": "Docs", "path": "team.png"}})
	if err != nil || res.IsError || len(res.Content) != 1 {
		t.Fatalf("preview %+v %v", res, err)
	}

	img, ok := res.Content[0].(*mcp.ImageContent)
	if !ok || img.MIMEType != "image/png" {
		t.Fatalf("preview content %+v", res.Content[0])
	}

	if cfg, err := png.DecodeConfig(bytes.NewReader(img.Data)); err != nil || cfg.Width != 512 || cfg.Height != 256 {
		t.Errorf("the preview is %dx%d %v, want 512x256", cfg.Width, cfg.Height, err)
	}

	// the browser shows the picture under the file's space and folder
	if shown, _ := res.StructuredContent.(map[string]any); shown["pictured"] != true || shown["path"] != "team.png" ||
		shown["space"].(map[string]any)["name"] != "Docs" {
		t.Errorf("what the view of a preview shows %v", res.StructuredContent)
	}

	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"move_item", map[string]any{"space": "Docs", "path": "restore.md", "to": "guides/install.md"}, "overwrite replaces it"},
		{"move_item", map[string]any{"space": "Docs", "path": "nope.md", "to": "x.md"}, `"nope.md" is not in the space Docs`},
		{"delete_item", map[string]any{"space": "Docs", "path": ""}, "not a file path"},
		{"create_folder", map[string]any{"space": "Docs", "path": "restore.md"}, "is a file in the space Docs, not a folder"},
		{"preview_image", map[string]any{"space": "Docs", "path": "restore.md"}, "OpenCloud makes no preview of restore.md (text/markdown)"},
		{"preview_image", map[string]any{"space": "Docs", "path": "team.png", "size": 4096}, "a preview is 32 to 1024 pixels"},
		{"get_item", map[string]any{}, "name the space and the path, or the id"},
		{"get_item", map[string]any{"id": "nothing"}, "is no id of a file or folder"},
	} {
		if out, isErr := call(t, cs, c.tool, c.args); !isErr || !strings.Contains(out, c.want) {
			t.Errorf("%s %v: %q", c.tool, c.args, out)
		}
	}
}

func TestTheTrashAndTheVersionsWork(t *testing.T) {
	cs, fake := connect(t)

	// a share received has no trash, list_trash of every space passes it by
	if err := fake.SpaceOf("alice", "mount-id", "reading-list.md", "mountpoint", map[string]string{"/reading-list.md": "# Read"}); err != nil {
		t.Fatal(err)
	}

	for _, content := range []string{"first", "second"} {
		if out, isErr := call(t, cs, "write_file", map[string]any{"space": "Docs", "path": "guides/install.md", "content": content}); isErr {
			t.Fatal(out)
		}
	}

	out, isErr := call(t, cs, "list_versions", map[string]any{"space": "Docs", "path": "guides/install.md"})
	keys := regexp.MustCompile(`key (\S+)`).FindAllStringSubmatch(out, -1)

	if isErr || len(keys) != 2 || !strings.Contains(out, ", 5 bytes, key ") || !strings.Contains(out, ", 40 bytes, key ") {
		t.Fatalf("list_versions %q", out)
	}

	// the newest first: "first", then the seed's text
	if out, _ := call(t, cs, "read_version", map[string]any{"space": "Docs", "path": "guides/install.md", "version": keys[1][1]}); out != "Install with apt install larkspur-agent." {
		t.Errorf("read_version %q", out)
	}

	if out, isErr := call(t, cs, "restore_version", map[string]any{"space": "Docs", "path": "guides/install.md", "version": keys[0][1]}); isErr {
		t.Fatal(out)
	}

	if out, _ := call(t, cs, "read_file", map[string]any{"space": "Docs", "path": "guides/install.md"}); out != "first" {
		t.Errorf("after restore_version %q", out)
	}

	for _, p := range []string{"guides", "restore.md"} {
		if out, isErr := call(t, cs, "delete_item", map[string]any{"space": "Docs", "path": p}); isErr {
			t.Fatal(out)
		}
	}

	out, isErr = call(t, cs, "list_trash", map[string]any{})
	trashed := regexp.MustCompile(`(?m)^(\S+) in Docs \((a folder|\d+ bytes)\), deleted \S+, key (\S+)$`).FindAllStringSubmatch(out, -1)

	if isErr || len(trashed) != 2 {
		t.Fatalf("list_trash %q", out)
	}

	keyOf := map[string]string{trashed[0][1]: trashed[0][3], trashed[1][1]: trashed[1][3]}

	steps := []struct {
		tool string
		args map[string]any
		want string
	}{
		{"restore_from_trash", map[string]any{"space": "Docs", "key": keyOf["guides"]}, "Restored guides in Docs."},
		{"restore_from_trash", map[string]any{"space": "Docs", "key": keyOf["restore.md"], "to": "old/restore.md"}, "Restored old/restore.md in Docs."},
		{"delete_item", map[string]any{"space": "Docs", "path": "old"}, "Deleted old from Docs; it is in the trash of Docs now."},
		{"empty_trash", map[string]any{"space": "Docs"}, "The trash of Docs is empty."},
		{"list_trash", map[string]any{"space": "Docs"}, "The trash is empty."},
		{"delete_from_trash", map[string]any{"space": "Docs", "key": keyOf["guides"]}, "Deleted " + keyOf["guides"] + " from the trash of Docs for good."},
	}

	for _, s := range steps {
		if out, isErr := call(t, cs, s.tool, s.args); isErr || out != s.want {
			t.Fatalf("%s %v: %q", s.tool, s.args, out)
		}
	}

	if out, _ := call(t, cs, "read_file", map[string]any{"space": "Docs", "path": "guides/install.md"}); out != "first" {
		t.Errorf("the restored file %q", out)
	}

	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"restore_from_trash", map[string]any{"space": "Docs", "key": keyOf["guides"]}, "is not in the trash of the space Docs"},
		{"list_trash", map[string]any{"space": "reading-list.md"}, "the space reading-list.md holds shares received and has no trash of its own"},
		{"list_versions", map[string]any{"space": "Docs", "path": "guides"}, "only a file has versions"},
		{"read_version", map[string]any{"space": "Docs", "path": "guides/install.md", "version": "nope"}, "has no version"},
		{"read_version", map[string]any{"space": "Docs", "path": "guides/install.md", "version": "../x"}, "is no key of a version"},
	} {
		if out, isErr := call(t, cs, c.tool, c.args); !isErr || !strings.Contains(out, c.want) {
			t.Errorf("%s %v: %q", c.tool, c.args, out)
		}
	}
}

func TestAFileIsSharedLinkedAcceptedAndUnshared(t *testing.T) {
	alice, bob, fake := connectBoth(t)
	fake.Group("Support", "bob")

	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"get_me", map[string]any{}, "Alice Example (user alice, alice@example.com, id user-alice)\nlanguage: en\n"},
		{"find_users", map[string]any{"query": "bob"}, "Bob Example (user bob, id user-bob)\n"},
		{"find_groups", map[string]any{"query": "supp"}, "Support (group, id group-Support)\n"},
		{"list_permissions", map[string]any{"space": "Docs", "path": "guides/install.md"}, "It is shared with nobody and has no links.\nroles to share with: Can view, Can edit\n"},
		{"list_share_roles", map[string]any{}, "Can view, for a file or folder: Can view a file or folder (id view)\n" +
			"Can edit, for a file: Can edit a file (id edit-file)\nCan edit, for a folder: Can edit a folder (id edit-folder)\n" +
			"Can view, for a space: Can view a root (id view-space)\nCan edit, for a space: Can edit a root (id edit-space)\n" +
			"Can manage, for a space: Can manage a root (id manage-space)\n"},
	} {
		if out, isErr := call(t, alice, c.tool, c.args); isErr || out != c.want {
			t.Errorf("%s: %q", c.tool, out)
		}
	}

	out, isErr := call(t, alice, "share_item", map[string]any{
		"space": "Docs", "path": "guides/install.md", "recipients": []string{"bob", "Support"}, "role": "can edit", "expires": "2027-01-31",
	})
	if isErr || !strings.HasPrefix(out, "Shared guides/install.md in Docs with:\n") ||
		!strings.Contains(out, "Bob Example (user, id user-bob): Can edit, until 2027-01-31T00:00:00Z, permission share-") ||
		!strings.Contains(out, "Support (group, id group-Support): Can edit") {
		t.Fatalf("share_item %q", out)
	}

	share := regexp.MustCompile(`permission (share-\d+)`).FindStringSubmatch(out)[1]

	if out, isErr := call(t, alice, "create_link", map[string]any{"space": "Docs", "path": "guides", "type": "view"}); !isErr || !strings.Contains(out, "password protection is enforced") {
		t.Errorf("a link without a password %q", out)
	}

	out, isErr = call(t, alice, "create_link", map[string]any{"space": "Docs", "path": "guides", "password": "Demo-Pass-2026!", "name": "For the auditors"})
	if isErr || !strings.HasPrefix(out, `Made a view link https://cloud.example.com/s/link-`) || !strings.Contains(out, `named "For the auditors", with a password`) {
		t.Fatalf("create_link %q", out)
	}

	link := regexp.MustCompile(`permission (link-\d+)`).FindStringSubmatch(out)[1]

	steps := []struct {
		user *mcp.ClientSession
		tool string
		args map[string]any
		want string
	}{
		{alice, "update_permission", map[string]any{"space": "Docs", "path": "guides/install.md", "permission": share, "role": "Can view", "expires": "never"},
			"Changed: Bob Example (user, id user-bob): Can view, permission " + share + ", of guides/install.md in Docs."},
		{alice, "update_permission", map[string]any{"space": "Docs", "path": "guides", "permission": link, "type": "edit", "name": "Renamed"},
			"Changed: an edit link https://cloud.example.com/s/" + link + ` named "Renamed", with a password, permission ` + link + ", of guides in Docs."},
		{alice, "set_link_password", map[string]any{"space": "Docs", "path": "guides", "permission": link, "password": "Other-Pass-2027!"},
			"The link " + link + " of guides in Docs has the new password."},
		{bob, "decline_share", map[string]any{"share": "install.md"}, "install.md from Alice Example, Can view, not accepted, share shares-jail!" + share + "."},
		{bob, "decline_share", map[string]any{"share": "install.md"}, "install.md from Alice Example, Can view, not accepted, share shares-jail!" + share + "."},
		{bob, "accept_share", map[string]any{"share": "shares-jail!" + share}, "install.md from Alice Example, Can view, accepted, in the space Shares as install.md, share shares-jail!" + share + "."},
		{bob, "hide_share", map[string]any{"share": "install.md", "hidden": true}, "install.md from Alice Example, Can view, accepted, in the space Shares as install.md, hidden, share shares-jail!" + share + "."},
		{bob, "list_shared_with_me", map[string]any{}, "install.md from Alice Example, Can view, accepted, in the space Shares as install.md, hidden, share shares-jail!" + share + "\n"},
		{alice, "list_shared_by_me", map[string]any{"only": "links"}, "guides in Docs:\n  an edit link https://cloud.example.com/s/" + link + ` named "Renamed", with a password, permission ` + link + "\n"},
		{alice, "remove_permission", map[string]any{"space": "Docs", "path": "guides", "permission": link}, "Removed " + link + " of guides in Docs."},
	}

	for _, s := range steps {
		if out, isErr := call(t, s.user, s.tool, s.args); isErr || out != s.want {
			t.Fatalf("%s %v: %q", s.tool, s.args, out)
		}
	}

	if out, _ := call(t, alice, "list_shared_by_me", map[string]any{}); !strings.HasPrefix(out, "guides/install.md in Docs:\n  Bob Example") || strings.Contains(out, "link") {
		t.Errorf("list_shared_by_me %q", out)
	}

	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"share_item", map[string]any{"space": "Docs", "path": "guides", "recipients": []string{"bob"}, "role": "Can manage"}, "has no role \"Can manage\"; its roles are: Can view, Can edit"},
		{"share_item", map[string]any{"space": "Docs", "path": "", "recipients": []string{"bob"}, "role": "Can view"}, "add_space_member gives access to the whole space"},
		{"share_item", map[string]any{"space": "Docs", "path": "guides", "recipients": []string{"nobody"}, "role": "Can view"}, `OpenCloud knows no user or group "nobody"`},
		{"share_item", map[string]any{"space": "Docs", "path": "guides", "recipients": []string{"bob"}, "role": "Can view", "expires": "soon"}, `"soon" is no date`},
		{"share_item", map[string]any{"space": "Docs", "path": "guides/install.md", "recipients": []string{"bob"}, "role": "Can view"},
			"guides/install.md in the space Docs is shared with Bob Example already; update_permission changes that share"},
		{"remove_permission", map[string]any{"space": "Docs", "path": "guides", "permission": link}, "not found"},
		{"list_shared_by_me", map[string]any{"only": "groups"}, "only is people or links"},
		{"accept_share", map[string]any{"share": "nothing"}, `nothing named "nothing" is shared with alice`},
	} {
		if out, isErr := call(t, alice, c.tool, c.args); !isErr || !strings.Contains(out, c.want) {
			t.Errorf("%s %v: %q", c.tool, c.args, out)
		}
	}
}

func TestAChangedSpaceIsShownAsGetSpaceGivesIt(t *testing.T) {
	alice, _ := connect(t)

	for _, s := range []struct {
		tool     string
		args     map[string]any
		name     string
		disabled bool
	}{
		{"create_space", map[string]any{"name": "Marketing", "description": "Campaigns"}, "Marketing", false},
		{"update_space", map[string]any{"space": "Marketing", "name": "Sales"}, "Sales", false},
		{"disable_space", map[string]any{"space": "Sales"}, "Sales", true},
		{"restore_space", map[string]any{"space": "Sales"}, "Sales", false},
	} {
		got, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: s.tool, Arguments: s.args})
		if err != nil {
			t.Fatal(err)
		}

		sp, _ := got.StructuredContent.(map[string]any)
		if got.IsError || sp["name"] != s.name || sp["description"] != "Campaigns" || (sp["disabled"] == true) != s.disabled {
			t.Errorf("what the view of %s shows %v", s.tool, got.StructuredContent)
		}
	}
}

func TestAChangeOfAFileShowsItsFolderWithItMarked(t *testing.T) {
	alice, _ := connect(t)

	for _, s := range []struct {
		tool    string
		args    map[string]any
		folder  string
		changed string
		listed  bool
	}{
		{"write_file", map[string]any{"space": "Docs", "path": "notes/a.md", "content": "# A"}, "notes", "notes/a.md", true},
		{"create_folder", map[string]any{"space": "Docs", "path": "notes/sub"}, "notes", "notes/sub", true},
		{"move_item", map[string]any{"space": "Docs", "path": "notes/a.md", "to": "notes/sub/b.md"}, "notes/sub", "notes/sub/b.md", true},
		{"copy_item", map[string]any{"space": "Docs", "path": "notes/sub/b.md", "to": "c.md"}, "", "c.md", true},
		{"delete_item", map[string]any{"space": "Docs", "path": "c.md"}, "", "", false},
		{"add_tags", map[string]any{"space": "Docs", "path": "notes/sub/b.md", "tags": []string{"draft"}}, "notes/sub", "notes/sub/b.md", true},
		{"remove_tags", map[string]any{"space": "Docs", "path": "notes/sub/b.md", "tags": []string{"draft"}}, "notes/sub", "notes/sub/b.md", true},
	} {
		got, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: s.tool, Arguments: s.args})
		if err != nil {
			t.Fatal(err)
		}

		folder, _ := got.StructuredContent.(map[string]any)
		entries, _ := folder["entries"].([]any)
		changed, _ := folder["changed"].([]any)
		path := cmp.Or(s.changed, fmt.Sprint(s.args["path"]))
		listed := slices.ContainsFunc(entries, func(e any) bool { it, _ := e.(map[string]any); return it["path"] == path })

		if got.IsError || folder["path"] != s.folder || listed != s.listed || (s.changed == "") != (len(changed) == 0) ||
			(s.changed != "" && changed[0] != s.changed) {
			t.Errorf("what the view of %s shows %v", s.tool, got.StructuredContent)
		}
	}
}

func TestARestoreShowsItsFolderWithItMarked(t *testing.T) {
	alice, _ := connect(t)

	if out, isErr := call(t, alice, "write_file", map[string]any{"space": "Docs", "path": "guides/install.md", "content": "first"}); isErr {
		t.Fatal(out)
	}

	out, _ := call(t, alice, "list_versions", map[string]any{"space": "Docs", "path": "guides/install.md"})
	version := regexp.MustCompile(`key (\S+)`).FindStringSubmatch(out)

	if out, isErr := call(t, alice, "delete_item", map[string]any{"space": "Docs", "path": "restore.md"}); isErr || version == nil {
		t.Fatal(out)
	}

	out, _ = call(t, alice, "list_trash", map[string]any{"space": "Docs"})
	key := regexp.MustCompile(`key (\S+)`).FindStringSubmatch(out)

	if key == nil {
		t.Fatalf("list_trash %q", out)
	}

	for _, s := range []struct {
		tool    string
		args    map[string]any
		folder  string
		changed string
	}{
		{"restore_version", map[string]any{"space": "Docs", "path": "guides/install.md", "version": version[1]}, "guides", "guides/install.md"},
		{"restore_from_trash", map[string]any{"space": "Docs", "key": key[1], "to": "old/restore.md"}, "old", "old/restore.md"},
	} {
		got, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: s.tool, Arguments: s.args})
		if err != nil {
			t.Fatal(err)
		}

		folder, _ := got.StructuredContent.(map[string]any)
		entries, _ := folder["entries"].([]any)
		changed, _ := folder["changed"].([]any)
		listed := slices.ContainsFunc(entries, func(e any) bool { it, _ := e.(map[string]any); return it["path"] == s.changed })

		if got.IsError || folder["path"] != s.folder || !listed || len(changed) != 1 || changed[0] != s.changed {
			t.Errorf("what the view of %s shows %v", s.tool, got.StructuredContent)
		}
	}
}

func TestDeletingFromTheTrashShowsWhatIsLeft(t *testing.T) {
	alice, _ := connect(t)

	for _, p := range []string{"guides", "restore.md"} {
		if out, isErr := call(t, alice, "delete_item", map[string]any{"space": "Docs", "path": p}); isErr {
			t.Fatal(out)
		}
	}

	out, _ := call(t, alice, "list_trash", map[string]any{"space": "Docs"})
	key := regexp.MustCompile(`(?m)^guides in Docs .*, key (\S+)$`).FindStringSubmatch(out)

	if key == nil {
		t.Fatalf("list_trash %q", out)
	}

	for _, s := range []struct {
		tool string
		args map[string]any
		left []string
	}{
		{"list_trash", map[string]any{"space": "Docs"}, []string{"guides", "restore.md"}},
		{"delete_from_trash", map[string]any{"space": "Docs", "key": key[1]}, []string{"restore.md"}},
		{"empty_trash", map[string]any{"space": "Docs"}, []string{}},
	} {
		got, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: s.tool, Arguments: s.args})
		if err != nil {
			t.Fatal(err)
		}

		shown, _ := got.StructuredContent.(map[string]any)
		sp, _ := shown["space"].(map[string]any)
		deleted, isList := shown["deleted"].([]any)
		left := []string{}

		for _, d := range deleted {
			it, _ := d.(map[string]any)
			left = append(left, fmt.Sprint(it["path"]))
		}

		slices.Sort(left)

		if got.IsError || sp["name"] != "Docs" || !isList || !slices.Equal(left, s.left) {
			t.Errorf("what the view of %s shows %v", s.tool, got.StructuredContent)
		}
	}
}

// A folder alice shares with bob is a space of his, a mountpoint, in which the tools work by the
// paths below the folder; it has no trash, so his trash of every space leaves it out.
func TestAFolderSharedWithBobIsWorkedInByHim(t *testing.T) {
	alice, bob, _ := connectBoth(t)

	if out, isErr := call(t, alice, "share_item", map[string]any{"space": "Docs", "path": "guides", "recipients": []string{"bob"}, "role": "can edit"}); isErr {
		t.Fatalf("share_item %q", out)
	}

	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"list_spaces", nil, "Bob (personal, id bob-id)\nguides (mountpoint, id mounts$mounts!share-"},
		{"read_file", map[string]any{"space": "guides", "path": "install.md"}, "Install with apt install larkspur-agent."},
		{"write_file", map[string]any{"space": "guides", "path": "notes/bob.md", "content": "# Bob"}, "Wrote notes/bob.md"},
		{"list_folder", map[string]any{"space": "guides", "path": "notes"}, "bob.md"},
		{"search", map[string]any{"space": "guides", "query": "larkspur"}, "install.md"},
		{"list_trash", map[string]any{}, "The trash is empty."},
	} {
		if out, isErr := call(t, bob, c.tool, c.args); isErr || !strings.Contains(out, c.want) {
			t.Errorf("%s: %q", c.tool, out)
		}
	}

	if out, isErr := call(t, bob, "list_trash", map[string]any{"space": "guides"}); !isErr || !strings.Contains(out, "no trash of its own") {
		t.Errorf("the trash of guides %q", out)
	}
}

func TestAProjectSpaceIsMadeSharedDisabledAndDeleted(t *testing.T) {
	alice, bob, _ := connectBoth(t)

	out, isErr := call(t, alice, "create_space", map[string]any{"name": "Marketing", "description": "Campaigns", "quota": 1 << 30})
	if isErr || !strings.HasPrefix(out, "Made the space Marketing (project, id storage$space-") || !strings.Contains(out, "description: Campaigns\n") ||
		!strings.Contains(out, "quota: 0 of 1073741824 bytes used, 1073741824 left\n") {
		t.Fatalf("create_space %q", out)
	}

	if out, isErr := call(t, alice, "write_file", map[string]any{"space": "Marketing", "path": ".space/readme.md", "content": "# Marketing"}); isErr {
		t.Fatal(out)
	}

	out, isErr = call(t, alice, "add_space_member", map[string]any{"space": "Marketing", "recipient": "bob", "role": "Can view"})
	if isErr || !strings.HasPrefix(out, "Shared Marketing with:\nBob Example (user, id user-bob): Can view, permission share-") {
		t.Fatalf("add_space_member %q", out)
	}

	member := regexp.MustCompile(`permission (share-\d+)`).FindStringSubmatch(out)[1]

	steps := []struct {
		user *mcp.ClientSession
		tool string
		args map[string]any
		want string
	}{
		{alice, "update_space", map[string]any{"space": "Marketing", "name": "Sales", "readme": ".space/readme.md"}, "readme: .space/readme.md\n"},
		{bob, "get_space", map[string]any{"space": "Sales"}, "Sales (project, id storage$space-"},
		{alice, "update_space_member", map[string]any{"space": "Sales", "permission": member, "role": "Can edit", "expires": "2027-01-31"},
			"Changed: Bob Example (user, id user-bob): Can edit, until 2027-01-31T00:00:00Z, permission " + member + ", of Sales."},
		{alice, "list_space_members", map[string]any{"space": "Sales"}, "Bob Example (user, id user-bob): Can edit, until 2027-01-31T00:00:00Z, permission " + member + "\n"},
		{alice, "remove_space_member", map[string]any{"space": "Sales", "permission": member}, "Removed " + member + " from Sales."},
		{alice, "disable_space", map[string]any{"space": "Sales"}, "The space Sales is disabled"},
		{alice, "list_spaces", map[string]any{}, "Sales (project, disabled, id storage$space-"},
		{alice, "restore_space", map[string]any{"space": "Sales"}, "The space Sales is enabled."},
		{alice, "restore_space", map[string]any{"space": "Sales"}, "The space Sales is enabled."},
		{alice, "disable_space", map[string]any{"space": "Sales"}, "The space Sales is disabled"},
		{alice, "delete_space", map[string]any{"space": "Sales"}, "The space Sales is deleted for good."},
	}

	for _, s := range steps {
		if out, isErr := call(t, s.user, s.tool, s.args); isErr || !strings.Contains(out, s.want) {
			t.Fatalf("%s %v: %q", s.tool, s.args, out)
		}
	}

	if out, _ := call(t, bob, "get_space", map[string]any{"space": "Sales"}); !strings.Contains(out, `there is no space named "Sales"`) {
		t.Errorf("the deleted space %q", out)
	}

	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"delete_space", map[string]any{"space": "Docs"}, "disable_space comes first"},
		{"update_space", map[string]any{"space": "Docs"}, "nothing to change is given"},
		{"update_space", map[string]any{"space": "Docs", "image": "guides"}, "is a folder in the space Docs; the image is a file"},
		{"create_space", map[string]any{"name": "Big", "quota": -1}, "a quota is a number of bytes"},
	} {
		if out, isErr := call(t, alice, c.tool, c.args); !isErr || !strings.Contains(out, c.want) {
			t.Errorf("%s %v: %q", c.tool, c.args, out)
		}
	}
}

func TestTheSpacesFoldersAndHitsAreShownInTheBrowser(t *testing.T) {
	cs, _ := connect(t)

	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	const view = "ui://opencloud/browser"

	for _, tool := range browsed {
		i := slices.IndexFunc(tools.Tools, func(t *mcp.Tool) bool { return t.Name == tool })
		if ui, _ := tools.Tools[i].Meta["ui"].(map[string]any); ui["resourceUri"] != view {
			t.Errorf("%s names no view: %v", tool, tools.Tools[i].Meta)
		}
	}

	res, err := cs.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: view})
	if err != nil {
		t.Fatal(err)
	}

	// ui/initialize is the ext-apps SDK's handshake, there only when the SDK is bundled in; a host
	// fetches nothing for a view, so no script or style may come from elsewhere
	if page := res.Contents[0]; page.MIMEType != "text/html;profile=mcp-app" || !strings.Contains(page.Text, "ui/initialize") ||
		strings.Contains(page.Text, "<script src=") || strings.Contains(page.Text, "<link") {
		t.Errorf("the view %s %.200q", page.MIMEType, page.Text)
	}

	// a frame whose color-scheme differs from its host's gets an opaque canvas, which squares
	// the card's rounded corners; LibreChat leaves it normal
	if strings.Contains(res.Contents[0].Text, `name="color-scheme"`) {
		t.Error("the view sets its color-scheme")
	}

	// a host may read the view's _meta from the document alone, and opens the view's link to
	// OpenCloud only when the CSP names its origin
	ui, _ := res.Contents[0].Meta["ui"].(map[string]any)
	csp, _ := ui["csp"].(map[string]any)
	// the origin is the one of the spaces' links, not the address the server reaches OpenCloud at
	if domains, _ := csp["resourceDomains"].([]any); ui["prefersBorder"] != false || len(domains) != 1 || domains[0] != "https://cloud.example.com" {
		t.Errorf("the view's document carries no _meta.ui with OpenCloud's origin: %v", res.Contents[0].Meta)
	}

	got, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_space", Arguments: map[string]any{"space": "Docs"}})
	if err != nil {
		t.Fatal(err)
	}

	if sp, _ := got.StructuredContent.(map[string]any); got.IsError || sp["name"] != "Docs" || sp["id"] != "storage$docs" {
		t.Errorf("what the view of get_space shows %v", got.StructuredContent)
	}

	got, err = cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_spaces", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}

	// a tile opens its space, so each carries its link
	all, _ := got.StructuredContent.(map[string]any)["spaces"].([]any)
	if got.IsError || !slices.ContainsFunc(all, func(s any) bool {
		sp, _ := s.(map[string]any)
		return sp["name"] == "Docs" && sp["link"] == "https://cloud.example.com/f/storage$docs"
	}) {
		t.Errorf("what the view of list_spaces shows %v", got.StructuredContent)
	}

	if out, isErr := call(t, cs, "add_tags", map[string]any{"space": "Docs", "path": "guides/install.md", "tags": []string{"howto"}}); isErr {
		t.Fatal(out)
	}

	got, err = cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_folder", Arguments: map[string]any{"space": "Docs", "path": "/guides/"}})
	if err != nil {
		t.Fatal(err)
	}

	// the breadcrumb names the space and the path, a row its type and tags, and a click opens it
	folder, _ := got.StructuredContent.(map[string]any)
	sp, _ := folder["space"].(map[string]any)
	entries, _ := folder["entries"].([]any)

	if got.IsError || sp["id"] != "storage$docs" || sp["name"] != "Docs" || folder["path"] != "guides" || !slices.ContainsFunc(entries, func(e any) bool {
		it, _ := e.(map[string]any)
		tags, _ := it["tags"].([]any)

		return it["path"] == "guides/install.md" && it["mimeType"] == "text/markdown" && len(tags) == 1 && tags[0] == "howto" &&
			strings.HasPrefix(fmt.Sprint(it["link"]), "https://cloud.example.com/f/storage$docs")
	}) {
		t.Errorf("what the view of list_folder shows %v", got.StructuredContent)
	}

	got, err = cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "search", Arguments: map[string]any{"space": "Docs", "query": "restore"}})
	if err != nil {
		t.Fatal(err)
	}

	// a hit opens in OpenCloud by its id, the id's ! escaped as LibreGraph's links have it, and its
	// folder in the view by its space
	found, _ := got.StructuredContent.(map[string]any)
	hits, _ := found["hits"].([]any)

	if got.IsError || found["query"] == "" || !slices.ContainsFunc(hits, func(h any) bool {
		it, _ := h.(map[string]any)

		return it["path"] == "restore.md" && it["space"] == "storage$docs" && it["spaceName"] == "Docs" &&
			regexp.MustCompile(`^https://cloud\.example\.com/f/storage\$docs%21[0-9a-f]+$`).MatchString(fmt.Sprint(it["link"]))
	}) {
		t.Errorf("what the view of search shows %v", got.StructuredContent)
	}
}

func TestADocumentIsShownInTheBrowser(t *testing.T) {
	cs, _ := connect(t)

	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	const view = "ui://opencloud/browser"

	for _, tool := range []string{"read_file", "read_section", "preview_image"} {
		i := slices.IndexFunc(tools.Tools, func(t *mcp.Tool) bool { return t.Name == tool })
		if ui, _ := tools.Tools[i].Meta["ui"].(map[string]any); ui["resourceUri"] != view ||
			tool != "preview_image" && !strings.HasSuffix(tools.Tools[i].Description, textInView) {
			t.Errorf("%s names no view or lets the model repeat the text: %v %q", tool, tools.Tools[i].Meta, tools.Tools[i].Description)
		}
	}

	res, err := cs.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: view})
	if err != nil {
		t.Fatal(err)
	}

	if page := res.Contents[0]; page.MIMEType != "text/html;profile=mcp-app" || !strings.Contains(page.Text, "ui/initialize") ||
		strings.Contains(page.Text, "<script src=") || strings.Contains(page.Text, "<link") {
		t.Errorf("the view %s %.200q", page.MIMEType, page.Text)
	}

	// the view gets the text as the model does, without the outline, with what it is and where
	for _, c := range []struct {
		tool, path string
		args       map[string]any
		text       string
	}{
		{"read_file", "guides/install.md", map[string]any{"space": "Docs", "path": "/guides/install.md"}, "Install with apt install larkspur-agent."},
		{"read_section", "restore.md", map[string]any{"space": "Docs", "path": "restore.md", "heading": "single file"}, "## A single file"},
	} {
		got, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
		if err != nil {
			t.Fatal(err)
		}

		doc, _ := got.StructuredContent.(map[string]any)
		space, _ := doc["space"].(map[string]any)

		if got.IsError || doc["path"] != c.path || space["name"] != "Docs" || doc["mimeType"] != "text/markdown" ||
			!strings.HasPrefix(fmt.Sprint(doc["text"]), c.text) || strings.Contains(fmt.Sprint(doc["text"]), "Its outline") ||
			!regexp.MustCompile(`^https://cloud\.example\.com/f/storage\$docs%21[0-9a-f]+$`).MatchString(fmt.Sprint(doc["link"])) {
			t.Errorf("what the view of %s shows %v", c.tool, got.StructuredContent)
		}
	}
}

func TestADocumentIsReadWhenItsLookupFails(t *testing.T) {
	fake := opencloudtest.New("alice", token)
	if err := fake.Space("storage$docs", "Docs", "project", map[string]string{"/restore.md": guide}); err != nil {
		t.Fatal(err)
	}

	// the WebDAV read goes through, LibreGraph's lookup of the item fails
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/root:/restore.md") {
			w.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	cloud, err := opencloud.New(opencloud.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	cs := session(t, cloud, "alice", token)

	if out, isErr := call(t, cs, "read_file", map[string]any{"space": "Docs", "path": "restore.md"}); isErr || !strings.Contains(out, "Pick a snapshot first.") {
		t.Errorf("read_file %q", out)
	}
}

func TestTheSharesAreListedWhenTheLookupOfTheirItemFails(t *testing.T) {
	fake := opencloudtest.New("alice", token)
	if err := fake.Space("storage$docs", "Docs", "project", map[string]string{"/restore.md": guide}); err != nil {
		t.Fatal(err)
	}

	// the shares take the item's id alone, the lookup of its details has a query
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (strings.HasSuffix(r.URL.Path, "/root:/restore.md") || strings.HasSuffix(r.URL.Path, "/items/storage$docs")) && r.URL.RawQuery != "" {
			w.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	cloud, err := opencloud.New(opencloud.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	cs := session(t, cloud, "alice", token)

	if out, isErr := call(t, cs, "get_item", map[string]any{"space": "Docs", "path": "restore.md"}); !isErr {
		t.Fatalf("the lookup does not fail: %q", out)
	}

	if out, isErr := call(t, cs, "create_link", map[string]any{"space": "Docs", "path": "restore.md", "password": "Demo-Pass-2026!"}); isErr {
		t.Fatal(out)
	}

	for tool, args := range map[string]map[string]any{
		"list_permissions":   {"space": "Docs", "path": "restore.md"},
		"list_space_members": {"space": "Docs"},
	} {
		got, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}

		a, _ := got.StructuredContent.(map[string]any)
		// what LibreGraph's permissions give beside the grants, of which the space has none
		if roles, _ := a["roles"].([]any); got.IsError || len(roles) == 0 {
			t.Errorf("%s %v %v", tool, got.Content, got.StructuredContent)
		}
	}
}

func TestTheHistoryIsShownInItsView(t *testing.T) {
	alice, bob, _ := connectBoth(t)

	tools, err := alice.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, tool := range []string{"list_versions", "read_version", "list_activities", "list_notifications", "dismiss_notifications"} {
		i := slices.IndexFunc(tools.Tools, func(t *mcp.Tool) bool { return t.Name == tool })
		if ui, _ := tools.Tools[i].Meta["ui"].(map[string]any); ui["resourceUri"] != "ui://opencloud/history" || !strings.HasSuffix(tools.Tools[i].Description, inView) {
			t.Errorf("%s names no view or lets the model list the history again: %v %q", tool, tools.Tools[i].Meta, tools.Tools[i].Description)
		}
	}

	for _, content := range []string{"first", "second"} {
		if out, isErr := call(t, alice, "write_file", map[string]any{"space": "Docs", "path": "guides/install.md", "content": content}); isErr {
			t.Fatal(out)
		}
	}

	// the view gets what it is and where, the file as it is now, and the versions as the model does
	got, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_versions", Arguments: map[string]any{"space": "Docs", "path": "guides/install.md"}})
	if err != nil {
		t.Fatal(err)
	}

	v, _ := got.StructuredContent.(map[string]any)
	space, _ := v["space"].(map[string]any)
	current, _ := v["current"].(map[string]any)
	versions, _ := v["versions"].([]any)

	if got.IsError || v["path"] != "guides/install.md" || space["name"] != "Docs" || len(versions) != 2 ||
		current["size"] != float64(len("second")) || current["link"] == nil {
		t.Errorf("what the view of list_versions shows %v", got.StructuredContent)
	}

	// a version comes with the file now, for the view to show what changed since
	key := fmt.Sprint(versions[0].(map[string]any)["key"])

	got, err = alice.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_version", Arguments: map[string]any{"space": "Docs", "path": "guides/install.md", "version": key}})
	if err != nil {
		t.Fatal(err)
	}

	if r, _ := got.StructuredContent.(map[string]any); got.IsError || r["version"] != key || r["text"] != "first" || r["current"] != "second" || r["link"] == nil {
		t.Errorf("what the view of read_version shows %v", got.StructuredContent)
	}

	got, err = alice.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_activities", Arguments: map[string]any{"space": "Docs", "path": "guides"}})
	if err != nil {
		t.Fatal(err)
	}

	a, _ := got.StructuredContent.(map[string]any)
	space, _ = a["space"].(map[string]any)

	if all, _ := a["activities"].([]any); got.IsError || a["path"] != "guides" || space["name"] != "Docs" || len(all) == 0 {
		t.Errorf("what the view of list_activities shows %v", got.StructuredContent)
	}

	for _, path := range []string{"guides/install.md", "guides"} {
		if out, isErr := call(t, alice, "share_item", map[string]any{"space": "Docs", "path": path, "recipients": []string{"bob"}, "role": "Can view"}); isErr {
			t.Fatal(out)
		}
	}

	out, _ := call(t, bob, "list_notifications", map[string]any{})
	ids := regexp.MustCompile(`\(id (notice-\d+)\)`).FindAllStringSubmatch(out, -1)

	if len(ids) != 2 {
		t.Fatalf("list_notifications %q", out)
	}

	// a dismissal shows the notifications left, so the view drops the one dismissed
	got, err = bob.CallTool(t.Context(), &mcp.CallToolParams{Name: "dismiss_notifications", Arguments: map[string]any{"ids": []string{ids[0][1]}}})
	if err != nil {
		t.Fatal(err)
	}

	n, _ := got.StructuredContent.(map[string]any)
	if left, _ := n["notifications"].([]any); got.IsError || len(left) != 1 || left[0].(map[string]any)["id"] != ids[1][1] {
		t.Errorf("what the view of dismiss_notifications shows %v", got.StructuredContent)
	}
}

func TestTheSharesAreShownInTheirView(t *testing.T) {
	alice, _, _ := connectBoth(t)

	tools, err := alice.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	const view = "ui://opencloud/shares"

	for _, tool := range []string{"list_permissions", "list_space_members", "share_item", "create_link", "update_permission",
		"set_link_password", "remove_permission", "add_space_member", "update_space_member", "remove_space_member",
		"get_me", "find_users", "find_groups"} {
		i := slices.IndexFunc(tools.Tools, func(t *mcp.Tool) bool { return t.Name == tool })
		if ui, _ := tools.Tools[i].Meta["ui"].(map[string]any); ui["resourceUri"] != view || !strings.HasSuffix(tools.Tools[i].Description, inView) {
			t.Errorf("%s names no view or lets the model list the shares again: %v %q", tool, tools.Tools[i].Meta, tools.Tools[i].Description)
		}
	}

	// the view copies a link, which a host's frame allows only when asked
	res, err := alice.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: view})
	if err != nil {
		t.Fatal(err)
	}

	if ui, _ := res.Contents[0].Meta["ui"].(map[string]any); res.Contents[0].MIMEType != appMIME || ui["permissions"] == nil {
		t.Errorf("the view %s %v", res.Contents[0].MIMEType, res.Contents[0].Meta)
	}

	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"share_item", map[string]any{"space": "Docs", "path": "guides", "recipients": []string{"bob"}, "role": "Can view"}},
		{"create_link", map[string]any{"space": "Docs", "path": "guides", "password": "Demo-Pass-2026!"}},
	} {
		if out, isErr := call(t, alice, c.tool, c.args); isErr {
			t.Fatalf("%s %q", c.tool, out)
		}
	}

	// the view gets what it is and where, its link, and the shares and links as the model does
	got, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_permissions", Arguments: map[string]any{"space": "Docs", "path": "guides"}})
	if err != nil {
		t.Fatal(err)
	}

	a, _ := got.StructuredContent.(map[string]any)
	space, _ := a["space"].(map[string]any)
	grants, _ := a["grants"].([]any)

	if got.IsError || a["path"] != "guides" || a["folder"] != true || space["name"] != "Docs" || len(grants) != 2 ||
		!regexp.MustCompile(`^https://cloud\.example\.com/f/storage\$docs%21[0-9a-f]+$`).MatchString(fmt.Sprint(a["link"])) {
		t.Errorf("what the view of list_permissions shows %v", got.StructuredContent)
	}

	// a space's members are the space's own shares, without a path
	got, err = alice.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_space_members", Arguments: map[string]any{"space": "Docs"}})
	if err != nil {
		t.Fatal(err)
	}

	a, _ = got.StructuredContent.(map[string]any)
	space, _ = a["space"].(map[string]any)

	if got.IsError || a["path"] != nil || space["name"] != "Docs" || a["grants"] == nil {
		t.Errorf("what the view of list_space_members shows %v", got.StructuredContent)
	}
}

func TestAChangeOfAShareShowsAllSharesWithItMarked(t *testing.T) {
	alice, _, _ := connectBoth(t)

	// change calls tool and is what the view gets: the item's shares and links after it, and the
	// ids it marks
	change := func(tool string, args map[string]any) (grants []map[string]any, changed []any, raw string) {
		t.Helper()

		got, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}

		if got.IsError {
			t.Fatalf("%s %v", tool, got.Content[0])
		}

		b, err := json.Marshal(got.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}

		var a struct {
			Grants  []map[string]any `json:"grants"`
			Changed []any            `json:"changed"`
		}
		if err := json.Unmarshal(b, &a); err != nil {
			t.Fatal(err)
		}

		return a.Grants, a.Changed, string(b)
	}

	guides := func(more map[string]any) map[string]any {
		args := map[string]any{"space": "Docs", "path": "guides"}
		maps.Copy(args, more)

		return args
	}

	grants, changed, _ := change("share_item", guides(map[string]any{"recipients": []string{"bob"}, "role": "Can view"}))
	if len(grants) != 1 || len(changed) != 1 || changed[0] != grants[0]["id"] {
		t.Fatalf("after share_item %v marked %v", grants, changed)
	}

	share := grants[0]["id"]

	grants, changed, raw := change("create_link", guides(map[string]any{"password": "Demo-Pass-2026!"}))
	if len(grants) != 2 || len(changed) != 1 || changed[0] == share || strings.Contains(raw, "Demo-Pass-2026!") {
		t.Fatalf("after create_link %s", raw)
	}

	link := changed[0]

	// a password never comes back, the link only says it has one
	grants, changed, raw = change("set_link_password", guides(map[string]any{"permission": link, "password": "Other-Pass-2026!"}))
	if len(grants) != 2 || len(changed) != 1 || changed[0] != link || strings.Contains(raw, "Other-Pass-2026!") {
		t.Errorf("after set_link_password %s", raw)
	}

	grants, changed, _ = change("update_permission", guides(map[string]any{"permission": share, "role": "Can edit"}))
	if len(grants) != 2 || len(changed) != 1 || changed[0] != share {
		t.Errorf("after update_permission %v marked %v", grants, changed)
	}

	// a removed share is gone from the view, with nothing to mark
	grants, changed, _ = change("remove_permission", guides(map[string]any{"permission": share}))
	if len(grants) != 1 || grants[0]["id"] != link || len(changed) != 0 {
		t.Errorf("after remove_permission %v marked %v", grants, changed)
	}

	before, _, _ := change("list_space_members", map[string]any{"space": "Docs"})

	grants, changed, _ = change("add_space_member", map[string]any{"space": "Docs", "recipient": "bob", "role": "Can view"})
	if len(grants) != len(before)+1 || len(changed) != 1 {
		t.Fatalf("after add_space_member %v marked %v", grants, changed)
	}

	member := changed[0]

	grants, changed, _ = change("update_space_member", map[string]any{"space": "Docs", "permission": member, "role": "Can edit"})
	if len(grants) != len(before)+1 || len(changed) != 1 || changed[0] != member {
		t.Errorf("after update_space_member %v marked %v", grants, changed)
	}

	grants, changed, _ = change("remove_space_member", map[string]any{"space": "Docs", "permission": member})
	if len(grants) != len(before) || len(changed) != 0 {
		t.Errorf("after remove_space_member %v marked %v", grants, changed)
	}
}

func TestTheTrashAndTheSharesAreShownInTheBrowser(t *testing.T) {
	alice, bob, _ := connectBoth(t)

	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"delete_item", map[string]any{"space": "Docs", "path": "restore.md"}},
		{"share_item", map[string]any{"space": "Docs", "path": "guides", "recipients": []string{"bob"}, "role": "Can view"}},
		{"create_link", map[string]any{"space": "Docs", "path": "guides", "password": "Demo-Pass-2026!"}},
	} {
		if out, isErr := call(t, alice, c.tool, c.args); isErr {
			t.Fatalf("%s %q", c.tool, out)
		}
	}

	// a row of the trash names its space, as it may hold every space's
	got, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_trash", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}

	deleted, _ := got.StructuredContent.(map[string]any)["deleted"].([]any)
	if got.IsError || !slices.ContainsFunc(deleted, func(d any) bool {
		it, _ := d.(map[string]any)
		return it["path"] == "restore.md" && it["spaceName"] == "Docs" && it["deleted"] != nil
	}) {
		t.Errorf("what the view of list_trash shows %v", got.StructuredContent)
	}

	// a row of what the user shares opens it, and shows with whom and its links
	got, err = alice.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_shared_by_me", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}

	shared, _ := got.StructuredContent.(map[string]any)["shared"].([]any)
	if got.IsError || !slices.ContainsFunc(shared, func(o any) bool {
		it, _ := o.(map[string]any)
		grants, _ := it["grants"].([]any)

		return it["path"] == "guides" && it["spaceName"] == "Docs" && len(grants) == 2 &&
			strings.HasPrefix(fmt.Sprint(it["link"]), "https://cloud.example.com/f/storage$docs")
	}) {
		t.Errorf("what the view of list_shared_by_me shows %v", got.StructuredContent)
	}

	got, err = bob.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_shared_with_me", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}

	received, _ := got.StructuredContent.(map[string]any)["shares"].([]any)
	if got.IsError || !slices.ContainsFunc(received, func(r any) bool {
		it, _ := r.(map[string]any)
		return it["name"] == "guides" && it["by"] == "Alice Example" && it["role"] == "Can view" && it["folder"] == true
	}) {
		t.Errorf("what the view of list_shared_with_me shows %v", got.StructuredContent)
	}

	// a row's menu replaces the row by the share a change gives, found by its id
	i := slices.IndexFunc(received, func(r any) bool { return r.(map[string]any)["name"] == "guides" })
	id := received[i].(map[string]any)["id"]

	for _, c := range []struct {
		tool string
		args map[string]any
		key  string
		want bool
	}{
		{"hide_share", map[string]any{"share": id, "hidden": true}, "hidden", true},
		{"accept_share", map[string]any{"share": id}, "accepted", true},
		{"decline_share", map[string]any{"share": id}, "accepted", false},
	} {
		got, err = bob.CallTool(t.Context(), &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
		if err != nil {
			t.Fatal(err)
		}

		after, _ := got.StructuredContent.(map[string]any)
		if got.IsError || after["id"] != id || (after[c.key] == true) != c.want {
			t.Errorf("what %s gives the row %v", c.tool, got.StructuredContent)
		}
	}
}

func TestAFileIsTaggedAndUntagged(t *testing.T) {
	cs, _ := connect(t)

	for _, s := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"list_tags", map[string]any{}, "No tags are in use."},
		{"add_tags", map[string]any{"space": "Docs", "path": "restore.md", "tags": []string{"guide", "2026"}}, "restore.md in Docs has the tags 2026, guide."},
		{"add_tags", map[string]any{"space": "Docs", "path": "restore.md", "tags": []string{"guide"}}, "restore.md in Docs has the tags 2026, guide."},
		{"add_tags", map[string]any{"space": "Docs", "path": "guides", "tags": []string{"howto"}}, "guides in Docs has the tags howto."},
		{"list_tags", map[string]any{}, "2026, guide, howto"},
		{"remove_tags", map[string]any{"space": "Docs", "path": "restore.md", "tags": []string{"guide", "2026"}}, "restore.md in Docs has no tags."},
	} {
		if out, isErr := call(t, cs, s.tool, s.args); isErr || out != s.want {
			t.Fatalf("%s %v: %q", s.tool, s.args, out)
		}
	}

	if out, _ := call(t, cs, "get_item", map[string]any{"space": "Docs", "path": "guides"}); !strings.Contains(out, "tags: howto\n") {
		t.Errorf("get_item %q", out)
	}

	if out, isErr := call(t, cs, "add_tags", map[string]any{"space": "Docs", "path": "restore.md", "tags": []string{"a,b"}}); !isErr || !strings.Contains(out, "a tag holds no comma") {
		t.Errorf("a tag with a comma %q", out)
	}
}

func TestTheActivitiesNotificationsAndApps(t *testing.T) {
	alice, bob, _ := connectBoth(t)

	if out, isErr := call(t, alice, "write_file", map[string]any{"space": "Docs", "path": "guides/new.md", "content": "# New"}); isErr {
		t.Fatal(out)
	}

	if out, isErr := call(t, alice, "share_item", map[string]any{"space": "Docs", "path": "guides/new.md", "recipients": []string{"bob"}, "role": "Can view"}); isErr {
		t.Fatal(out)
	}

	out, isErr := call(t, alice, "list_activities", map[string]any{"space": "Docs", "path": "guides"})
	if isErr || !strings.HasSuffix(out, " Alice Example added new.md to Docs\n") {
		t.Errorf("list_activities %q", out)
	}

	out, isErr = call(t, bob, "list_notifications", map[string]any{})
	id := regexp.MustCompile(`\(id (notice-\d+)\)`).FindStringSubmatch(out)

	if isErr || id == nil || !strings.Contains(out, " Resource shared: Alice Example shared new.md with you (id ") {
		t.Fatalf("list_notifications %q", out)
	}

	steps := []struct {
		user *mcp.ClientSession
		tool string
		args map[string]any
		want string
	}{
		{bob, "dismiss_notifications", map[string]any{"ids": []string{id[1]}}, "Dismissed 1 notifications."},
		{bob, "list_notifications", map[string]any{}, "The user has no notifications."},
		{alice, "list_apps", map[string]any{}, "CollaboraOnline: Open office documents with Collabora; opens odt, docx; makes new odt\n"},
		{alice, "create_document", map[string]any{"space": "Docs", "path": "reports/q4.odt"}, "Made the document reports/q4.odt in Docs; open_in_app gives the link to edit it."},
		{alice, "open_in_app", map[string]any{"space": "Docs", "path": "reports/q4.odt"}, "reports/q4.odt in Docs opens at https://cloud.example.com/external?app=CollaboraOnline&fileId=storage%24docs%21"},
		{alice, "open_in_app", map[string]any{"space": "Docs", "path": "reports/q4.odt", "app": "collaboraonline"}, "reports/q4.odt in Docs opens at https://cloud.example.com/external?app=CollaboraOnline&"},
		{alice, "open_in_app", map[string]any{"space": "Docs", "path": "reports/q4.odt", "app": "Collabora"}, "reports/q4.odt in Docs opens at https://cloud.example.com/external?app=CollaboraOnline&"},
	}

	for _, s := range steps {
		if out, isErr := call(t, s.user, s.tool, s.args); isErr || !strings.HasPrefix(out, s.want) {
			t.Fatalf("%s %v: %q", s.tool, s.args, out)
		}
	}

	// the browser's menu follows the link of the result, not of the text
	got, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: "open_in_app", Arguments: map[string]any{"space": "Docs", "path": "reports/q4.odt"}})
	if link, _ := got.StructuredContent.(map[string]any)["link"].(string); err != nil || got.IsError ||
		!strings.HasPrefix(link, "https://cloud.example.com/external?app=CollaboraOnline&fileId=storage%24docs%21") {
		t.Errorf("the link open_in_app gives the view %v %v", got, err)
	}

	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"create_document", map[string]any{"space": "Docs", "path": "reports/q4.odt"}, "the file already exists"},
		{"create_document", map[string]any{"space": "Docs", "path": "reports/q4.docx"}, `no app makes documents of the type "docx"; these it makes: odt`},
		{"open_in_app", map[string]any{"space": "Docs", "path": "reports"}, "an app opens a file"},
		{"open_in_app", map[string]any{"space": "Docs", "path": "reports/q4.odt", "app": "Word"}, `there is no app "Word"; there are CollaboraOnline`},
		{"list_activities", map[string]any{"space": "Docs", "limit": 500}, "a limit is 1 to 100"},
		{"dismiss_notifications", map[string]any{"ids": []string{" "}}, "no notification is given"},
	} {
		if out, isErr := call(t, alice, c.tool, c.args); !isErr || !strings.Contains(out, c.want) {
			t.Errorf("%s %v: %q", c.tool, c.args, out)
		}
	}
}

func TestARefusedQueryIsAnsweredWithExamples(t *testing.T) {
	cs, _ := connect(t)

	out, isErr := call(t, cs, "search", map[string]any{"kql": `tag:("draft") AND (mediatype:pdf`})
	if !isErr || !strings.HasPrefix(out, `OpenCloud's search refuses (tag:("draft") AND (mediatype:pdf): invalid query syntax at 1:35.`) ||
		!strings.Contains(out, "\n`tag:(\"foo-bar\")` finds invoice.txt") || !strings.Contains(out, "`mediatype:text/markdown` finds notes.md") ||
		!strings.HasSuffix(out, "More in opencloud:///search/kql.") {
		t.Errorf("refused %q", out)
	}
}

// offered are the names of the tools a server of the options lists.
func offered(t *testing.T, opts Options) []string {
	t.Helper()

	res, err := bare(t, opts).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	var out []string
	for _, tool := range res.Tools {
		out = append(out, tool.Name)
	}

	slices.Sort(out)

	return out
}

// bare is a client of New(opts), with no OpenCloud behind it.
func bare(t *testing.T, opts Options) *mcp.ClientSession {
	t.Helper()

	if opts.Access == nil {
		opts.Access = func(context.Context, *auth.TokenInfo) (*opencloud.Client, error) {
			return nil, errors.New("no OpenCloud here")
		}
	}

	st, ct := mcp.NewInMemoryTransports()

	ss, err := New(opts).Connect(t.Context(), st, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = ss.Close() })

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, viewer).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = cs.Close() })

	return cs
}

func TestEveryToolsetServesTheViewsOfItsTools(t *testing.T) {
	for _, set := range Toolsets {
		cs := bare(t, Options{Toolsets: []string{set}})

		tools, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}

		for _, tool := range tools.Tools {
			ui, _ := tool.Meta["ui"].(map[string]any)
			if ui == nil {
				continue
			}

			// the session has no OpenCloud to list the resources of, so the view is read by its address
			if _, err := cs.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: fmt.Sprint(ui["resourceUri"])}); err != nil {
				t.Errorf("the toolset %s alone leaves out the view of %s: %v", set, tool.Name, err)
			}

			if cs.InitializeResult().Instructions == "" {
				t.Errorf("the toolset %s alone has a view but no instructions", set)
			}
		}
	}
}

func TestTheViewsAreListedForAClientThatShowsThem(t *testing.T) {
	fake := opencloudtest.New("alice", token)
	if err := fake.Space("personal-id", "Alice", "personal", map[string]string{"/mine.md": "Alice's own note."}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	cloud, err := opencloud.New(opencloud.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	c, err := cloud.AppToken("alice", token)
	if err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		cs   *mcp.ClientSession
		want []string
	}{
		"all":                  {sessionWith(t, cloud, "alice", token, Options{}), []string{browserView.URI, sharesView.URI, historyView.URI}},
		"of the toolsets":      {sessionWith(t, cloud, "alice", token, Options{Toolsets: []string{"files", "tags"}}), []string{browserView.URI}},
		"of --views":           {sessionWith(t, cloud, "alice", token, Options{Views: []string{"shares"}}), []string{sharesView.URI}},
		"a client without any": {textOnly(t, Options{Access: As(c)}), nil},
	} {
		res, err := tc.cs.ListResources(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}

		var got []string

		for _, r := range res.Resources {
			if r.MIMEType != appMIME {
				continue
			}

			got = append(got, r.URI)

			// a host may take the _meta from the listing or from the document
			read, err := tc.cs.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: r.URI})
			if err != nil {
				t.Fatal(err)
			}

			ui, _ := r.Meta["ui"].(map[string]any)
			if ui["csp"] == nil || !reflect.DeepEqual(r.Meta, read.Contents[0].Meta) {
				t.Errorf("%s: %s is listed with %v, read with %v", name, r.URI, r.Meta, read.Contents[0].Meta)
			}
		}

		slices.Sort(got)
		slices.Sort(tc.want)

		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: the views %v, want %v", name, got, tc.want)
		}
	}
}

func TestTheTemplateCompletesSpacesAndPaths(t *testing.T) {
	cs, _ := connect(t)

	complete := func(name, value, space string) []string {
		t.Helper()

		params := &mcp.CompleteParams{
			Ref:      &mcp.CompleteReference{Type: "ref/resource", URI: "opencloud:///spaces/{space}/{+path}"},
			Argument: mcp.CompleteParamsArgument{Name: name, Value: value},
		}
		if space != "" {
			params.Context = &mcp.CompleteContext{Arguments: map[string]string{"space": space}}
		}

		res, err := cs.Complete(t.Context(), params)
		if err != nil {
			t.Fatalf("%s %q: %v", name, value, err)
		}

		return res.Completion.Values
	}

	for _, c := range []struct {
		name, value, space string
		want               []string
	}{
		{"space", "do", "", []string{"storage$docs"}},
		{"space", "STORAGE", "", []string{"storage$docs"}},
		{"space", "", "", []string{"personal-id", "storage$docs"}},
		{"path", "", "storage$docs", []string{"guides/", "releases/", "restore.md"}},
		{"path", "guides/", "storage$docs", []string{"guides/install.md", "guides/plain.txt"}},
		{"path", "guides/IN", "storage$docs", []string{"guides/install.md"}},
		{"path", "nowhere/x", "storage$docs", []string{}},
		{"path", "../", "storage$docs", []string{}},
		{"path", "r", "", []string{}},
		{"path", "r", "no-such-space", []string{}},
	} {
		got := complete(c.name, c.value, c.space)
		slices.Sort(got)

		if !slices.Equal(got, c.want) {
			t.Errorf("%s %q in %q: %v, want %v", c.name, c.value, c.space, got, c.want)
		}
	}
}

func TestEveryToolIsInOneToolset(t *testing.T) {
	var all []string

	for _, set := range Toolsets {
		names := offered(t, Options{Toolsets: []string{set}})
		if len(names) == 0 {
			t.Errorf("the toolset %s has no tools", set)
		}

		all = append(all, names...)
	}

	slices.Sort(all)

	if want := slices.Sorted(maps.Keys(kinds)); !slices.Equal(all, want) {
		t.Errorf("the toolsets hold %v, want each of %v once", all, want)
	}

	if got := offered(t, Options{Toolsets: []string{"tags", "people"}}); !slices.Equal(got, []string{"add_tags", "find_groups", "find_users", "get_me", "list_tags", "remove_tags"}) {
		t.Errorf("tags and people %v", got)
	}
}

func TestReadOnlyOffersOnlyWhatReads(t *testing.T) {
	var want []string

	for name, kind := range kinds {
		if kind == "reads" {
			want = append(want, name)
		}
	}

	slices.Sort(want)

	if got := offered(t, Options{ReadOnly: true}); !slices.Equal(got, want) {
		t.Errorf("read-only %v, want %v", got, want)
	}

	if got := offered(t, Options{ReadOnly: true, Toolsets: []string{"trash"}}); !slices.Equal(got, []string{"list_trash"}) {
		t.Errorf("read-only trash %v", got)
	}
}

func TestEveryResultNamesTheToolsAViewMayCall(t *testing.T) {
	refused := func(context.Context, *auth.TokenInfo) (*opencloud.Client, error) { return nil, errors.New("no cloud") }

	for _, opts := range []Options{{Access: refused}, {Access: refused, ReadOnly: true}, {Access: refused, Toolsets: []string{"trash"}}} {
		res, err := bare(t, opts).CallTool(t.Context(), &mcp.CallToolParams{Name: "list_trash", Arguments: map[string]any{"space": "Docs"}})
		if err != nil {
			t.Fatal(err)
		}

		var named []string
		for _, n := range res.Meta[toolsKey].([]any) {
			named = append(named, n.(string))
		}

		slices.Sort(named)

		opts.Access = nil
		if want := offered(t, opts); !slices.Equal(named, want) {
			t.Errorf("%+v names %v, want %v", opts, named, want)
		}
	}
}

func TestAReadNamesItsCallAndAChangeNone(t *testing.T) {
	alice, _ := connect(t)

	for _, s := range []struct {
		tool  string
		args  map[string]any
		again bool
	}{
		{"list_folder", map[string]any{"space": "Docs", "path": ""}, true},
		{"list_spaces", nil, true},
		{"create_folder", map[string]any{"space": "Docs", "path": "again"}, false},
		{"list_folder", map[string]any{"space": "Docs", "path": "nowhere"}, false},
	} {
		res, err := alice.CallTool(t.Context(), &mcp.CallToolParams{Name: s.tool, Arguments: s.args})
		if err != nil {
			t.Fatal(err)
		}

		again, named := res.Meta[againKey].(map[string]any)
		if named != s.again {
			t.Errorf("%s %v names %v", s.tool, s.args, res.Meta[againKey])

			continue
		}

		args, _ := again["arguments"].(map[string]any)
		if named && (again["name"] != s.tool || len(args) != len(s.args) || (s.args != nil && args["space"] != s.args["space"])) {
			t.Errorf("%s %v names %v", s.tool, s.args, again)
		}
	}
}

// textOnly connects a client that announces no views to New(opts).
func textOnly(t *testing.T, opts Options) *mcp.ClientSession {
	t.Helper()

	st, ct := mcp.NewInMemoryTransports()

	ss, err := New(opts).Connect(t.Context(), st, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = ss.Close() })

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = cs.Close() })

	return cs
}

// viewsOf are the tools of cs by name, each with the address of its view, empty for none; a tool
// without one must not speak of a view.
func viewsOf(t *testing.T, cs *mcp.ClientSession) map[string]string {
	t.Helper()

	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	out := map[string]string{}
	for _, tool := range res.Tools {
		ui, _ := tool.Meta["ui"].(map[string]any)
		said := strings.HasSuffix(tool.Description, inView) || strings.HasSuffix(tool.Description, textInView)
		if ui == nil && said {
			t.Errorf("%s has no view but speaks of one: %q", tool.Name, tool.Description)
		}

		if ui != nil {
			out[tool.Name] = fmt.Sprint(ui["resourceUri"])
		} else {
			out[tool.Name] = ""
		}
	}

	return out
}

func TestAClientThatShowsNoViewsGetsTheToolsAsText(t *testing.T) {
	cs := textOnly(t, Options{})

	for name, view := range viewsOf(t, cs) {
		if view != "" {
			t.Errorf("%s shows in %s", name, view)
		}
	}

	if got := cs.InitializeResult().Instructions; got != "" {
		t.Errorf("the instructions are %q", got)
	}

	if views := viewsOf(t, bare(t, Options{})); views["list_folder"] != browserView.URI || views["read_file"] != browserView.URI {
		t.Errorf("a client that shows views gets %v", views)
	}

	// a request of stateless HTTP after initialize carries no capabilities
	if !showsViews(nil) {
		t.Error("a request without capabilities shows no views")
	}
}

func TestADocumentsTextComesTwiceOnlyForAView(t *testing.T) {
	fake := opencloudtest.New("alice", token)
	if err := fake.Space("storage$docs", "Docs", "project", map[string]string{"/restore.md": guide}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	cloud, err := opencloud.New(opencloud.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	c, err := cloud.AppToken("alice", opencloud.Secret(token))
	if err != nil {
		t.Fatal(err)
	}

	for name, s := range map[string]struct {
		cs    *mcp.ClientSession
		twice bool
	}{
		"a client with views":    {bare(t, Options{Access: As(c)}), true},
		"a client without":       {textOnly(t, Options{Access: As(c)}), false},
		"a server without views": {bare(t, Options{Access: As(c), Views: []string{}}), false},
	} {
		if out, isErr := call(t, s.cs, "write_file", map[string]any{"space": "Docs", "path": "restore.md", "content": guide}); isErr {
			t.Fatal(out)
		}

		list, _ := call(t, s.cs, "list_versions", map[string]any{"space": "Docs", "path": "restore.md"})
		_, key, _ := strings.Cut(strings.SplitN(list, "\n", 2)[0], "key ")

		for tool, more := range map[string]map[string]any{
			"read_file": {}, "read_section": {"heading": "single file"}, "read_version": {"version": key},
		} {
			args := map[string]any{"space": "Docs", "path": "restore.md"}
			maps.Copy(args, more)

			got, err := s.cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
			if err != nil {
				t.Fatal(err)
			}

			if got.IsError || len(got.Content) != 1 {
				t.Fatalf("%s for %s %v", tool, name, got.Content)
			}

			r, _ := got.StructuredContent.(map[string]any)
			_, text := r["text"]
			_, current := r["current"]

			if r["path"] != "restore.md" || text != s.twice || current != (s.twice && tool == "read_version") {
				t.Errorf("%s for %s gives %v", tool, name, got.StructuredContent)
			}
		}
	}
}

func TestTheViewsLeftOutAnswerAsText(t *testing.T) {
	cs := bare(t, Options{Views: []string{"history"}})

	views := viewsOf(t, cs)
	if views["list_folder"] != "" || views["read_file"] != "" || views["list_versions"] != historyView.URI {
		t.Errorf("with the history view alone %v", views)
	}

	if _, err := cs.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: browserView.URI}); err == nil {
		t.Error("the browser left out is still served")
	}

	if _, err := cs.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: historyView.URI}); err != nil {
		t.Errorf("the history view: %v", err)
	}

	if cs.InitializeResult().Instructions == "" {
		t.Error("with a view there are no instructions")
	}

	cs = bare(t, Options{Views: []string{}})
	for name, view := range viewsOf(t, cs) {
		if view != "" {
			t.Errorf("with no views %s shows in %s", name, view)
		}
	}

	if got := cs.InitializeResult().Instructions; got != "" {
		t.Errorf("with no views the instructions are %q", got)
	}
}

func TestASearchThatFindsNothingSaysWhatItMayHaveMissed(t *testing.T) {
	cs, _ := connect(t)

	out, isErr := call(t, cs, "search", map[string]any{"space": "Docs", "kql": "colour:red"})
	if isErr || !strings.Contains(out, "Nothing in Docs matches (colour:red). OpenCloud's parity report proves no field colour") {
		t.Errorf("found %q", out)
	}
}

func TestTheErrorsAreSaid(t *testing.T) {
	cs, _ := connect(t)

	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"list_folder", map[string]any{"space": "Nope"}, `there is no space named "Nope" that alice sees`},
		{"list_folder", map[string]any{"space": ""}, "no space is given"},
		{"read_file", map[string]any{"space": "Docs", "path": "../personal-id/mine.md"}, "leads outside the space"},
		{"write_file", map[string]any{"space": "Docs", "path": "../../x.md", "content": "x"}, "leads outside the space"},
		{"write_file", map[string]any{"space": "Docs", "path": "/", "content": "x"}, "not a file path"},
		{"read_file", map[string]any{"space": "Docs", "path": "nope.md"}, `"nope.md" is not in the space Docs`},
		{"list_folder", map[string]any{"space": "Docs", "path": "nowhere"}, `"nowhere" is not in the space Docs`},
		{"search", map[string]any{"space": "Docs", "query": `""`}, "the search names nothing to look for"},
		{"search", map[string]any{"folder": "guides"}, "a folder needs its space"},
		{"search", map[string]any{"space": "Docs", "type": "cat pictures"}, `"cat pictures" is no kind of file`},
		{"search", map[string]any{"space": "Docs", "query": "x", "modifiedAfter": "last week"}, `"last week" is no date`},
	} {
		if out, isErr := call(t, cs, c.tool, c.args); !isErr || !strings.Contains(out, c.want) {
			t.Errorf("%s %v: %q", c.tool, c.args, out)
		}
	}
}

func TestALongDocumentIsCutWithItsOutline(t *testing.T) {
	cs, _ := connect(t)
	long := "# Big\n\n" + strings.Repeat("word ", maxText/5) + "\n\n## Tail\n\nThe end."

	if out, isErr := call(t, cs, "write_file", map[string]any{"space": "Docs", "path": "big.md", "content": long}); isErr {
		t.Fatal(out)
	}

	out, isErr := call(t, cs, "read_file", map[string]any{"space": "Docs", "path": "big.md"})
	if want := "(Cut here: the first 100000 of " + strconv.Itoa(len(long)) + " characters.)\nIts outline: # Big; ## Tail"; isErr || !strings.HasSuffix(out, want) {
		t.Errorf("read ends %q", out[max(0, len(out)-120):])
	}

	if out, _ := call(t, cs, "read_section", map[string]any{"space": "Docs", "path": "big.md", "heading": "Tail"}); out != "## Tail\n\nThe end." {
		t.Errorf("section %q", out)
	}
}

func TestTheCacheHintsKeepTheUsersDataPrivate(t *testing.T) {
	cs, _ := connect(t)
	ctx := t.Context()
	keep := int(unchanged.Milliseconds())

	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}

	docs, err := cs.ListResources(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}

	var doc string

	for _, r := range docs.Resources {
		if strings.HasPrefix(r.URI, uriPrefix) {
			doc = r.URI

			break
		}
	}

	read, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: doc})
	if err != nil {
		t.Fatalf("%s: %v", doc, err)
	}

	view, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: browserView.URI})
	if err != nil {
		t.Fatal(err)
	}

	for what, c := range map[string]struct {
		got  mcp.Cacheable
		keep int
	}{
		"tools/list":          {tools.Cacheable, keep},
		"resources/list":      {docs.Cacheable, 0},
		"a document":          {read.Cacheable, 0},
		"the view's document": {view.Cacheable, keep},
	} {
		if c.got.CacheScope != "private" || c.got.TTLMs != c.keep {
			t.Errorf("%s is %+v, want private for %d ms", what, c.got, c.keep)
		}
	}
}

func TestAVaultIsListedAndItsFilesAreRefused(t *testing.T) {
	cs, fake := connect(t)
	if err := fake.Space("storage$vault", "Vault", "project", map[string]string{"/secret.md": "encrypted"}); err != nil {
		t.Fatal(err)
	}

	if err := fake.Vault("storage$vault"); err != nil {
		t.Fatal(err)
	}

	if out, isErr := call(t, cs, "list_spaces", nil); isErr || !strings.Contains(out, "Vault (project, a vault: encrypted, its files out of reach, id storage$vault)\n") {
		t.Errorf("spaces %q", out)
	}

	if out, isErr := call(t, cs, "get_space", map[string]any{"space": "Vault"}); isErr || !strings.Contains(out, "a vault: encrypted end to end") {
		t.Errorf("space %q", out)
	}

	for name, args := range map[string]map[string]any{
		"list_folder":    {"space": "Vault"},
		"read_file":      {"space": "Vault", "path": "secret.md"},
		"write_file":     {"space": "Vault", "path": "plain.md", "content": "plain"},
		"get_item":       {"space": "Vault", "path": "secret.md"},
		"create_folder":  {"space": "Vault", "path": "plain"},
		"list_documents": {"space": "Vault"},
		"search":         {"space": "Vault", "kql": "name:secret"},
		"list_trash":     {"space": "Vault"},
		"copy_item":      {"space": "Docs", "path": "restore.md", "toSpace": "Vault", "to": "restore.md"},
	} {
		if out, isErr := call(t, cs, name, args); !isErr || !strings.Contains(out, "the space Vault is a vault, encrypted end to end") {
			t.Errorf("%s %q", name, out)
		}
	}

	for r, err := range cs.Resources(t.Context(), nil) {
		if err != nil {
			t.Fatal(err)
		}

		if strings.Contains(r.URI, "vault") {
			t.Errorf("resource %s", r.URI)
		}
	}

	res, err := cs.Complete(t.Context(), &mcp.CompleteParams{
		Ref:      &mcp.CompleteReference{Type: "ref/resource", URI: template.URITemplate},
		Argument: mcp.CompleteParamsArgument{Name: "space", Value: "storage"},
	})
	if err != nil || !slices.Equal(res.Completion.Values, []string{"storage$docs"}) {
		t.Errorf("completed %+v, %v", res, err)
	}
}

func TestAChangeInAVaultIsNoChangeOfTheList(t *testing.T) {
	w := &watcher{}
	w.compare(t.Context(), nil, []opencloud.Space{{ID: "storage$docs", ETag: "1"}, {ID: "storage$vault", ETag: "1", Vault: true}}, false)

	if want := map[string]string{"storage$docs": "1"}; !maps.Equal(w.roots, want) {
		t.Errorf("watched %v, want %v", w.roots, want)
	}
}
