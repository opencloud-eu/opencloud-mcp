package tools

import (
	"context"
	"embed"
	"fmt"
	"net/url"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// the MCP Apps views, each one HTML file with its script and style inline, which mise run ui
// builds from ui/src; without them the build fails here
//
//go:embed ui/dist/*.html
var views embed.FS

// appMIME is the type of an MCP Apps view, as the ext-apps SDK names it.
const appMIME = "text/html;profile=mcp-app"

// browserView shows the spaces, a space, a folder, an item, search hits, the tags, the trash, the
// shares, the documents of a space and the apps as their tools give them, and a space or a folder
// after a change, in one view: a host such as LibreChat opens one view at a time, and the view
// moves between them by calling the tools itself.
var browserView = &mcp.Resource{
	URI:   "ui://opencloud/browser",
	Name:  "browser",
	Title: "The spaces and their files",
	Description: "The spaces, a space, a folder, search hits, the tags, the trash, the shares, the documents of a space or the apps, " +
		"as list_spaces, get_space, list_folder, get_item, search, list_favorites, list_tags, list_trash, list_shared_with_me, " +
		"list_shared_by_me, list_documents and list_apps give them; a space after " +
		"create_space, update_space, disable_space or restore_space as get_space gives it, and a folder after " +
		"write_file, create_folder, move_item, copy_item, delete_item, restore_from_trash, restore_version, add_tags or " +
		"remove_tags, what they made or changed marked.",
	MIMEType: appMIME,
}

// documentView shows a document as read_file and read_section give it: markdown as markdown, any
// other text as written; and the picture preview_image gives of a file.
var documentView = &mcp.Resource{
	URI:         "ui://opencloud/document",
	Name:        "document",
	Title:       "A document",
	Description: "A document or a section of it, as read_file and read_section give it, or the picture preview_image gives of a file.",
	MIMEType:    appMIME,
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

// inView ends the description of a tool the browser shows: a host such as LibreChat shows the view
// to the user but hands the model only the text, and leaves a server's instructions out behind OAuth
const inView = " Where the client shows MCP Apps, the user sees the result in a view already: answer on " +
	"what stands out instead of listing the items again."

// inDocumentView ends the description of a tool the document view shows, as inView does for the
// browser: the model is to work with the text, not to repeat it.
const inDocumentView = " Where the client shows MCP Apps, the user sees the text in a view already: answer what was " +
	"asked of it instead of repeating it."

// addShares serves sharesView, as addBrowser does the browser; its Copy of a link needs the
// clipboard, which a host's frame allows only when the view asks for it.
func (t *tools) addShares(s *mcp.Server) {
	v := t.view(sharesView)
	v.Meta["ui"].(map[string]any)["permissions"] = map[string]any{"clipboardWrite": map[string]any{}}
	s.AddResource(v, readView(v))
}

// addBrowser serves browserView; every toolset with a tool it shows adds it, the last one stays.
func (t *tools) addBrowser(s *mcp.Server) {
	v := t.view(browserView)
	s.AddResource(v, readView(v))
}

// addHistory serves historyView, as addBrowser does the browser.
func (t *tools) addHistory(s *mcp.Server) {
	v := t.view(historyView)
	s.AddResource(v, readView(v))
}

// view is v with its _meta.ui: a card that draws its own border, and OpenCloud's origin in the CSP,
// as a host such as LibreChat opens a view's link only to an origin the CSP names; resourceDomains
// is the narrowest list it reads, connectDomains would let the view send requests there.
func (t *tools) view(v *mcp.Resource) *mcp.Resource {
	ui := map[string]any{"prefersBorder": false}
	if u, err := url.Parse(t.cloud); err == nil && u.Host != "" {
		ui["csp"] = map[string]any{"resourceDomains": []string{u.Scheme + "://" + u.Host}}
	}

	out := *v
	out.Meta = mcp.Meta{"ui": ui}

	return &out
}

// withView is the tool's _meta that has an MCP Apps host show its result in v.
func withView(v *mcp.Resource) mcp.Meta {
	return mcp.Meta{"ui": map[string]any{"resourceUri": v.URI}}
}

// readView is resources/read of v: one document, as a host loads a view without fetching
// anything, with v's _meta once more, as a host such as LibreChat reads it from the document only.
func readView(v *mcp.Resource) mcp.ResourceHandler {
	return func(_ context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		page, err := views.ReadFile("ui/dist/" + v.Name + ".html")
		if err != nil {
			return nil, fmt.Errorf("the view %s has no page: %w", v.Name, err)
		}

		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: v.URI, MIMEType: appMIME, Text: string(page), Meta: v.Meta}}}, nil
	}
}
