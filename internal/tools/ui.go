package tools

import (
	"context"
	"embed"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud"
)

// the MCP Apps views, each one HTML file with its script and style inline, which mise run ui
// builds from ui/src; without them the build fails here
//
//go:embed ui/dist/*.html
var views embed.FS

// appMIME is the type of an MCP Apps view, as the ext-apps SDK names it.
const appMIME = "text/html;profile=mcp-app"

// uiExtension is the client capability of MCP Apps, with the types of view a client shows, as the
// ext-apps SDK names it.
const uiExtension = "io.modelcontextprotocol/ui"

// browserView shows the spaces, a space, a folder, an item, search hits, the tags, the trash, the
// shares, the documents of a space and the apps as their tools give them, a document read or a
// picture of a file, and a space or a folder after a change, in one view: a host such as LibreChat
// opens one view at a time, and the view moves between them by calling the tools itself.
var browserView = &mcp.Resource{
	URI:   "ui://opencloud/browser",
	Name:  "browser",
	Title: "The spaces and their files",
	Description: "The spaces, a space, a folder, search hits, the tags, the trash, the shares, the documents of a space or the apps, " +
		"as list_spaces, get_space, list_folder, get_item, search, list_favorites, list_tags, list_trash, list_shared_with_me, " +
		"list_shared_by_me, list_documents and list_apps give them; a document or a section of it as read_file and " +
		"read_section give it, or the picture preview_image gives of a file; a space after " +
		"create_space, update_space, disable_space or restore_space as get_space gives it, and a folder after " +
		"write_file, create_folder, move_item, copy_item, delete_item, restore_from_trash, restore_version, add_tags or " +
		"remove_tags, what they made or changed marked.",
	MIMEType: appMIME,
}

// sharesView shows who has access to a file, folder or space and its links, as list_permissions
// and list_space_members give them and every change of a share after it, and the people one shares
// with, as get_me, find_users and find_groups give them; people and roles read differently from
// files, so not the browser.
var sharesView = &mcp.Resource{
	URI:   "ui://opencloud/shares",
	Name:  "shares",
	Title: "The shares of a file, folder or space",
	Description: "Who has access to a file, folder or space and its links, as list_permissions and list_space_members give them, " +
		"and after a change of a share, link or member with what it changed marked; the user as get_me gives it, and the " +
		"users and groups find_users and find_groups find.",
	MIMEType: appMIME,
}

// historyView shows the versions of a file, what happened to a file, folder or space, and the
// user's notifications, as list_versions, list_activities and list_notifications give them; a
// timeline reads differently from files, so not the browser.
var historyView = &mcp.Resource{
	URI:   "ui://opencloud/history",
	Name:  "history",
	Title: "The history of a file, folder or space, and the notifications",
	Description: "The versions of a file as list_versions gives them, what happened to a file, folder or space as list_activities gives it, " +
		"and the user's notifications as list_notifications gives them.",
	MIMEType: appMIME,
}

// allViews are the views the server may offer.
var allViews = []*mcp.Resource{browserView, sharesView, historyView}

// Views are the names of the views.
var Views = func() []string {
	out := make([]string, 0, len(allViews))
	for _, v := range allViews {
		out = append(out, v.Name)
	}

	return out
}()

// showsViews is whether a client shows views, as its capabilities say; a request that carries
// none, like one of stateless HTTP after initialize, is taken to come from one that does.
func showsViews(c *mcp.ClientCapabilities) bool {
	if c == nil {
		return true
	}

	ui, _ := c.Extensions[uiExtension].(map[string]any)
	types, _ := ui["mimeTypes"].([]any)

	return slices.Contains(types, any(appMIME))
}

// viewedIn is whether the client of a call shows its result in v, which then needs the text the
// model has beside it; without a view that would be the same text twice.
func (t *tools) viewedIn(req *mcp.CallToolRequest, v *mcp.Resource) bool {
	return t.views[v.URI] && showsViews(req.ClientCapabilities())
}

// withoutView is tool without its view: no _meta.ui, and no word of a view in its description.
func withoutView(tool *mcp.Tool) *mcp.Tool {
	if tool.Meta["ui"] == nil {
		return tool
	}

	out := *tool
	out.Meta = maps.Clone(tool.Meta)
	delete(out.Meta, "ui")
	if len(out.Meta) == 0 {
		out.Meta = nil
	}

	out.Description = strings.TrimSuffix(strings.TrimSuffix(tool.Description, inView), textInView)

	return &out
}

// inView ends the description of a tool the browser shows: a host such as LibreChat shows the view
// to the user but hands the model only the text, and leaves a server's instructions out behind OAuth
const inView = " Where the client shows MCP Apps, the user sees the result in a view already: answer on " +
	"what stands out instead of listing the items again."

// textInView ends the description of a tool that shows a document's text in the browser, as inView
// does for a list: the model is to work with the text, not to repeat it.
const textInView = " Where the client shows MCP Apps, the user sees the text in a view already: answer what was " +
	"asked of it instead of repeating it."

// addShares serves sharesView, as addBrowser does the browser.
func (t *tools) addShares(s *mcp.Server) {
	t.addView(s, sharesView)
}

// addBrowser serves browserView; every toolset with a tool it shows adds it, the last one stays.
func (t *tools) addBrowser(s *mcp.Server) {
	t.addView(s, browserView)
}

// addHistory serves historyView, as addBrowser does the browser.
func (t *tools) addHistory(s *mcp.Server) {
	t.addView(s, historyView)
}

// addView serves v where the server offers it.
func (t *tools) addView(s *mcp.Server, v *mcp.Resource) {
	if !t.views[v.URI] {
		return
	}

	s.AddResource(v, t.readView(v))

	if !slices.Contains(t.served, v) {
		t.served = append(t.served, v)
	}
}

// viewOf is v with its _meta.ui: a card that draws its own border, and the origin of the web UI at
// web in the CSP, as a host such as LibreChat opens a view's link only to an origin the CSP names;
// resourceDomains is the narrowest list it reads, connectDomains would let the view send requests there.
func viewOf(v *mcp.Resource, web string) *mcp.Resource {
	ui := map[string]any{"prefersBorder": false}
	if u, err := url.Parse(web); err == nil && u.Host != "" {
		ui["csp"] = map[string]any{"resourceDomains": []string{u.Scheme + "://" + u.Host}}
	}

	if v == sharesView {
		// its Copy of a link needs the clipboard, which a host's frame allows only when the view asks for it
		ui["permissions"] = map[string]any{"clipboardWrite": map[string]any{}}
	}

	out := *v
	out.Meta = mcp.Meta{"ui": ui}

	return &out
}

// web is the address of the web UI, which the links of the user's spaces tell; a view still opens
// without them, its links then only where the server reaches OpenCloud at the same address.
func (t *tools) web(ctx context.Context, req *mcp.ReadResourceRequest) string {
	c, err := t.access(ctx, tokenInfo(ctx, req.Extra))
	if err == nil {
		var spaces []opencloud.Space
		if spaces, err = c.Spaces(ctx); err == nil {
			return c.Web(spaces)
		}
	}

	t.log.WarnContext(ctx, "looking up the web address for a view", "err", err)

	return t.cloud
}

// withView is the tool's _meta that has an MCP Apps host show its result in v.
func withView(v *mcp.Resource) mcp.Meta {
	return mcp.Meta{"ui": map[string]any{"resourceUri": v.URI}}
}

// readView is resources/read of v: one document, as a host loads a view without fetching
// anything, with v's _meta once more, as a host such as LibreChat reads it from the document only.
func (t *tools) readView(v *mcp.Resource) mcp.ResourceHandler {
	return func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		page, err := views.ReadFile("ui/dist/" + v.Name + ".html")
		if err != nil {
			return nil, fmt.Errorf("the view %s has no page: %w", v.Name, err)
		}

		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: v.URI, MIMEType: appMIME, Text: string(page), Meta: viewOf(v, t.web(ctx, req)).Meta}}}, nil
	}
}
