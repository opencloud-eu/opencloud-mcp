package tools

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"maps"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud"
)

var update = flag.Bool("update", false, "write the results the views are tested with into testdata/views, and the tool lists into testdata/tools")

// shapes holds a result of every tool with a view, as the host hands it to the view; the tests of
// the views in ui/src read them, so a change of a result's shape reaches them
const shapes = "testdata/views"

// what differs from run to run: the fake's address, and the times it stamps
var (
	fakeURL = regexp.MustCompile(`http://127\.0\.0\.1:\d+`)
	stamp   = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z`)
	// a version's key is the time it was written, in nanoseconds
	versionKey = regexp.MustCompile(`v\d{19}`)
)

// shown is what of res a view reads: its structuredContent, and its pictures; the text is the
// model's. A folder's entries and a space's documents come in the order WebDAV walks them, which
// varies, so they go by path.
func shown(res *mcp.CallToolResult) map[string]any {
	out := map[string]any{"structuredContent": res.StructuredContent}

	var pictures []mcp.Content
	for _, c := range res.Content {
		if _, ok := c.(*mcp.ImageContent); ok {
			pictures = append(pictures, c)
		}
	}

	if pictures != nil {
		out["content"] = pictures
	}

	r, _ := res.StructuredContent.(map[string]any)
	for _, list := range []string{"entries", "documents"} {
		items, _ := r[list].([]any)
		slices.SortFunc(items, func(a, b any) int {
			return strings.Compare(fmt.Sprint(a.(map[string]any)["path"]), fmt.Sprint(b.(map[string]any)["path"]))
		})
	}

	return out
}

func TestTheViewsGetTheResultsOfTheirTools(t *testing.T) {
	alice, bob, fake := connectBoth(t)
	fake.Group("Support", "bob")

	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 64, 32))); err != nil {
		t.Fatal(err)
	}

	if err := fake.Put("storage$docs", "/team.png", pic.String()); err != nil {
		t.Fatal(err)
	}

	got := map[string]map[string]any{}
	// first is the first item of list in what tool gave last, or its key
	first := func(tool, list, key string) string {
		items, _ := got[tool][list].([]any)
		if len(items) == 0 {
			t.Fatalf("%s gave no %s: %v", tool, list, got[tool])
		}

		if item, ok := items[0].(map[string]any); ok {
			return fmt.Sprint(item[key])
		}

		return fmt.Sprint(items[0])
	}

	steps := []struct {
		as   *mcp.ClientSession
		tool string
		args func() map[string]any
	}{
		{alice, "create_space", func() map[string]any { return map[string]any{"name": "Marketing", "description": "Campaigns", "quota": 1 << 30} }},
		{alice, "update_space", func() map[string]any { return map[string]any{"space": "Marketing", "description": "Campaigns and events"} }},
		{alice, "add_space_member", func() map[string]any { return map[string]any{"space": "Marketing", "recipient": "bob", "role": "Can view"} }},
		{alice, "update_space_member", func() map[string]any {
			return map[string]any{"space": "Marketing", "permission": first("add_space_member", "grants", "id"), "role": "Can edit", "expires": "2027-01-31"}
		}},
		{alice, "list_space_members", func() map[string]any { return map[string]any{"space": "Marketing"} }},
		{alice, "remove_space_member", func() map[string]any {
			return map[string]any{"space": "Marketing", "permission": first("add_space_member", "grants", "id")}
		}},
		{alice, "disable_space", func() map[string]any { return map[string]any{"space": "Marketing"} }},
		{alice, "restore_space", func() map[string]any { return map[string]any{"space": "Marketing"} }},

		{alice, "write_file", func() map[string]any { return map[string]any{"space": "Docs", "path": "guides/install.md", "content": "first"} }},
		{alice, "write_file", func() map[string]any { return map[string]any{"space": "Docs", "path": "guides/install.md", "content": "second"} }},
		{alice, "create_folder", func() map[string]any { return map[string]any{"space": "Docs", "path": "drafts"} }},
		{alice, "copy_item", func() map[string]any { return map[string]any{"space": "Docs", "path": "restore.md", "to": "drafts/restore.md"} }},
		{alice, "move_item", func() map[string]any { return map[string]any{"space": "Docs", "path": "drafts/restore.md", "to": "drafts/old.md"} }},
		{alice, "add_tags", func() map[string]any { return map[string]any{"space": "Docs", "path": "restore.md", "tags": []string{"final", "guide"}} }},
		{alice, "remove_tags", func() map[string]any { return map[string]any{"space": "Docs", "path": "restore.md", "tags": []string{"guide"}} }},
		{alice, "add_favorite", func() map[string]any { return map[string]any{"space": "Docs", "path": "restore.md"} }},

		{alice, "list_versions", func() map[string]any { return map[string]any{"space": "Docs", "path": "guides/install.md"} }},
		{alice, "read_version", func() map[string]any {
			return map[string]any{"space": "Docs", "path": "guides/install.md", "version": first("list_versions", "versions", "key")}
		}},
		{alice, "restore_version", func() map[string]any {
			return map[string]any{"space": "Docs", "path": "guides/install.md", "version": first("list_versions", "versions", "key")}
		}},

		{alice, "delete_item", func() map[string]any { return map[string]any{"space": "Docs", "path": "drafts/old.md"} }},
		{alice, "delete_item", func() map[string]any { return map[string]any{"space": "Docs", "path": "guides/plain.txt"} }},
		{alice, "list_trash", func() map[string]any { return map[string]any{"space": "Docs"} }},
		{alice, "restore_from_trash", func() map[string]any { return map[string]any{"space": "Docs", "key": first("list_trash", "deleted", "key")} }},
		{alice, "list_trash", func() map[string]any { return map[string]any{"space": "Docs"} }},
		{alice, "delete_from_trash", func() map[string]any { return map[string]any{"space": "Docs", "key": first("list_trash", "deleted", "key")} }},
		{alice, "delete_item", func() map[string]any { return map[string]any{"space": "Docs", "path": "drafts"} }},
		{alice, "empty_trash", func() map[string]any { return map[string]any{"space": "Docs"} }},
		{alice, "delete_item", func() map[string]any { return map[string]any{"space": "Docs", "path": "releases/notes.json"} }},
		{alice, "list_trash", func() map[string]any { return map[string]any{"space": "Docs"} }},

		{alice, "share_item", func() map[string]any {
			return map[string]any{"space": "Docs", "path": "guides/install.md", "recipients": []string{"bob", "Support"}, "role": "Can edit", "expires": "2027-01-31"}
		}},
		{alice, "create_link", func() map[string]any {
			return map[string]any{"space": "Docs", "path": "guides/install.md", "password": "Demo-Pass-2026!", "name": "For the auditors"}
		}},
		{alice, "update_permission", func() map[string]any {
			return map[string]any{"space": "Docs", "path": "guides/install.md", "permission": first("share_item", "changed", ""), "role": "Can view"}
		}},
		{alice, "set_link_password", func() map[string]any {
			return map[string]any{"space": "Docs", "path": "guides/install.md", "permission": first("create_link", "changed", ""), "password": "Other-Pass-2027!"}
		}},
		{alice, "create_link", func() map[string]any {
			return map[string]any{"space": "Docs", "path": "guides", "password": "Demo-Pass-2026!"}
		}},
		{alice, "remove_permission", func() map[string]any {
			return map[string]any{"space": "Docs", "path": "guides", "permission": first("create_link", "changed", "")}
		}},
		{alice, "list_permissions", func() map[string]any { return map[string]any{"space": "Docs", "path": "guides/install.md"} }},
		{alice, "list_shared_by_me", func() map[string]any { return map[string]any{} }},
		{bob, "list_shared_with_me", func() map[string]any { return map[string]any{} }},
		{bob, "list_notifications", func() map[string]any { return map[string]any{} }},
		{bob, "dismiss_notifications", func() map[string]any {
			return map[string]any{"ids": []string{first("list_notifications", "notifications", "id")}}
		}},
		{alice, "list_activities", func() map[string]any { return map[string]any{"space": "Docs", "path": "guides"} }},

		{alice, "list_spaces", func() map[string]any { return map[string]any{} }},
		{alice, "get_space", func() map[string]any { return map[string]any{"space": "Marketing"} }},
		{alice, "list_folder", func() map[string]any { return map[string]any{"space": "Docs", "path": "guides"} }},
		{alice, "get_item", func() map[string]any { return map[string]any{"space": "Docs", "path": "restore.md"} }},
		{alice, "read_file", func() map[string]any { return map[string]any{"space": "Docs", "path": "restore.md"} }},
		{alice, "read_section", func() map[string]any { return map[string]any{"space": "Docs", "path": "restore.md", "heading": "single file"} }},
		{alice, "preview_image", func() map[string]any { return map[string]any{"space": "Docs", "path": "team.png", "size": 32} }},
		{alice, "search", func() map[string]any { return map[string]any{"query": "restore"} }},
		{alice, "list_favorites", func() map[string]any { return map[string]any{} }},
		{alice, "list_tags", func() map[string]any { return map[string]any{} }},
		{alice, "list_documents", func() map[string]any { return map[string]any{"space": "Docs"} }},
		{alice, "list_apps", func() map[string]any { return map[string]any{} }},
		{alice, "get_me", func() map[string]any { return map[string]any{} }},
		{alice, "find_users", func() map[string]any { return map[string]any{"query": "bob"} }},
		{alice, "find_groups", func() map[string]any { return map[string]any{"query": "supp"} }},
	}

	results := map[string]*mcp.CallToolResult{}

	for _, s := range steps {
		res, err := s.as.CallTool(t.Context(), &mcp.CallToolParams{Name: s.tool, Arguments: s.args()})
		if err != nil {
			t.Fatalf("%s: %v", s.tool, err)
		}

		if res.IsError {
			t.Fatalf("%s: %v", s.tool, res.Content)
		}

		got[s.tool], _ = res.StructuredContent.(map[string]any)
		results[s.tool] = res
	}

	tools, err := alice.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	views := map[string]string{}
	for _, tool := range tools.Tools {
		ui, _ := tool.Meta["ui"].(map[string]any)
		if _, ok := results[tool.Name]; ui != nil && !ok {
			t.Errorf("%s has a view but no result for it here", tool.Name)
		} else if ui != nil {
			views[tool.Name] = strings.TrimPrefix(fmt.Sprint(ui["resourceUri"]), "ui://opencloud/")
		}
	}

	if *update {
		if err := os.RemoveAll(shapes); err != nil {
			t.Fatal(err)
		}

		if err := os.MkdirAll(shapes, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range slices.Sorted(maps.Keys(views)) {
		v := shown(results[name])
		v["view"] = views[name]

		out, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			t.Fatal(err)
		}

		out = fakeURL.ReplaceAll(out, []byte("https://cloud.example.com"))
		out = stamp.ReplaceAll(out, []byte("2026-01-15T09:30:00Z"))
		out = append(versionKey.ReplaceAll(out, []byte("v1768469400000000000")), '\n')

		file := filepath.Join(shapes, name+".json")
		if *update {
			if err := os.WriteFile(file, out, 0o600); err != nil {
				t.Fatal(err)
			}

			continue
		}

		if was, err := os.ReadFile(file); err != nil || !bytes.Equal(was, out) {
			t.Errorf("the result of %s is not the one the views are tested with in %s; go test ./internal/tools -run %s -update writes it",
				name, file, t.Name())
		}
	}
}

// toolLists holds the tool list of the server, searching by WebDAV and by LibreGraph; tools.test.js in
// ui/src parses them with both TypeScript SDKs of MCP, which the Go SDK of these tests does not
// stand in for
const toolLists = "testdata/tools"

func TestTheClientsOnTheTypeScriptSDKGetTheToolList(t *testing.T) {
	graph, fake := connect(t)

	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	cloud, err := opencloud.New(opencloud.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	webdav := sessionWith(t, cloud, "alice", token, Options{NoGraphSearch: true})

	for name, cs := range map[string]*mcp.ClientSession{"webdav": webdav, "graph": graph} {
		res, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}

		out, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			t.Fatal(err)
		}

		out = append(fakeURL.ReplaceAll(out, []byte("https://cloud.example.com")), '\n')

		file := filepath.Join(toolLists, name+".json")
		if *update {
			if err := os.MkdirAll(toolLists, 0o750); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(file, out, 0o600); err != nil {
				t.Fatal(err)
			}

			continue
		}

		if was, err := os.ReadFile(file); err != nil || !bytes.Equal(was, out) {
			t.Errorf("the tool list is not the one the TypeScript SDKs are tested with in %s; go test ./internal/tools -run %s -update writes it",
				file, t.Name())
		}
	}
}
