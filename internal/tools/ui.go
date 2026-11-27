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

// spaceView shows a space as get_space gives it.
var spaceView = &mcp.Resource{
	URI:         "ui://opencloud/space",
	Name:        "space",
	Title:       "A space",
	Description: "A space with its description, quota and use, as get_space gives it.",
	MIMEType:    appMIME,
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
