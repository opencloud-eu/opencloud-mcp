// Package tools is the MCP server: the tools that let a model work in the user's OpenCloud as the
// user does, with spaces, files, shares, trash, versions, tags, activities and apps.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud"
)

// maxText bounds how many characters of a document a read returns, so a result stays within what
// a model reads of it.
const maxText = 100_000

// Access is how a session reaches OpenCloud as its user, given the TokenInfo of the request at
// hand, which is nil on stdio.
type Access func(ctx context.Context, info *auth.TokenInfo) (*opencloud.Client, error)

// As is the access of one configured user.
func As(c *opencloud.Client) Access {
	return func(context.Context, *auth.TokenInfo) (*opencloud.Client, error) { return c, nil }
}

// Options are what a server works with.
type Options struct {
	Access  Access
	Version string
	// Interval is how often an open subscriptions/listen looks at the root etags of the spaces.
	Interval time.Duration
	// Log takes what goes wrong outside a request; nothing is logged when nil.
	Log *slog.Logger
	// Toolsets are the groups of tools the server offers, all of them when empty.
	Toolsets []string
	// ReadOnly leaves out every tool that changes something.
	ReadOnly bool
	// Cloud is OpenCloud's address, which a view links to.
	Cloud string
	// Views are the views the server offers, all of them when nil, none when empty; a tool whose
	// view is left out answers as text alone.
	Views []string
	// NoGraphSearch searches by the WebDAV REPORT instead of LibreGraph, for an OpenCloud before
	// 9.3.0, which has no LibreGraph search; search then offers no order, paging, facets or
	// aggregations.
	NoGraphSearch bool
}

// toolsets are the groups of tools by what they work on, and what registers each.
var toolsets = []struct {
	name     string
	register []func(*tools, *mcp.Server)
}{
	{"spaces", []func(*tools, *mcp.Server){(*tools).spaceTools}},
	{"files", []func(*tools, *mcp.Server){(*tools).fileTools}},
	{"search", []func(*tools, *mcp.Server){(*tools).documentTools, (*tools).searchTools}},
	{"trash", []func(*tools, *mcp.Server){(*tools).trashTools}},
	{"versions", []func(*tools, *mcp.Server){(*tools).versionTools}},
	{"sharing", []func(*tools, *mcp.Server){(*tools).sharingTools}},
	{"people", []func(*tools, *mcp.Server){(*tools).peopleTools}},
	{"tags", []func(*tools, *mcp.Server){(*tools).tagTools}},
	{"activity", []func(*tools, *mcp.Server){(*tools).activityTools}},
	{"apps", []func(*tools, *mcp.Server){(*tools).appTools}},
}

// Toolsets are the names of the groups of tools.
var Toolsets = func() []string {
	out := make([]string, 0, len(toolsets))
	for _, set := range toolsets {
		out = append(out, set.name)
	}

	return out
}()

// New is the MCP server: of one request over HTTP, or of the one session on stdio.
func New(opts Options) *mcp.Server {
	on := func(set string) bool { return len(opts.Toolsets) == 0 || slices.Contains(opts.Toolsets, set) }
	t := &tools{access: opts.Access, interval: opts.Interval, log: opts.Log, readOnly: opts.ReadOnly, cloud: opts.Cloud,
		noGraphSearch: opts.NoGraphSearch, searches: on("search"), views: map[string]bool{}, reads: map[string]bool{}}
	for _, v := range allViews {
		t.views[v.URI] = opts.Views == nil || slices.Contains(opts.Views, v.Name)
	}

	if t.interval <= 0 {
		t.interval = 5 * time.Second
	}

	if t.log == nil {
		t.log = slog.New(slog.DiscardHandler)
	}

	s := mcp.NewServer(&mcp.Implementation{Name: "opencloud-mcp", Title: "OpenCloud", Version: opts.Version}, &mcp.ServerOptions{
		Logger:             t.log,
		SubscribeHandler:   t.subscribe,
		CompletionHandler:  t.complete,
		UnsubscribeHandler: func(context.Context, *mcp.UnsubscribeRequest) error { return nil },
		SetCacheable:       cacheable,
	})
	t.server = s

	s.AddResourceTemplate(template, t.readResource)
	s.AddReceivingMiddleware(t.middleware)

	for _, set := range toolsets {
		if len(opts.Toolsets) > 0 && !slices.Contains(opts.Toolsets, set.name) {
			continue
		}

		for _, register := range set.register {
			register(t, s)
		}
	}

	return s
}

// instructions say once for the whole server what the descriptions of the browser's tools say each:
// a host may pass either, LibreChat leaves the instructions of a server behind OAuth out. The
// middleware gives them to a client that shows views, of a server with a tool in one.
func instructions(views, searches bool) string {
	if !views {
		return ""
	}

	out := "If your client shows MCP Apps, a tool whose description says so shows its result to the user in a " +
		"view, so the user sees every item already: answer in a sentence or two on what stands out instead of " +
		"listing the items again, and keep the result for what follows. Every call opens a view of its own, so " +
		"answer a request with one such call where one does it. A document read into a view is there for the " +
		"user to read: answer what was asked of it instead of repeating its text."
	if searches {
		out += " For every file of a space, or of a folder and below, call search once with the space, the " +
			"folder and type file instead of walking list_folder folder by folder."
	}

	return out
}

// add is mcp.AddTool, leaving out a tool that changes something when the server is read-only.
func add[In, Out any](t *tools, s *mcp.Server, tool *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) {
	if t.readOnly && (tool.Annotations == nil || !tool.Annotations.ReadOnlyHint) {
		return
	}

	if ui, _ := tool.Meta["ui"].(map[string]any); ui != nil {
		if !t.views[fmt.Sprint(ui["resourceUri"])] {
			tool = withoutView(tool)
		} else {
			t.viewed = true
		}
	}

	mcp.AddTool(s, tool, h)
	t.names = append(t.names, tool.Name)

	if tool.Annotations != nil && tool.Annotations.ReadOnlyHint {
		t.reads[tool.Name] = true
	}
}

// toolsKey names, in the _meta of every tool result, the tools the server offers: a view cannot
// list them itself, and leaves out what --read-only or --toolsets left out
const toolsKey = "opencloud.eu/tools"

// againKey names, in the _meta of a result of a tool that only reads, the call that gave it: a
// view repeats it to show the page anew, as a host need not tell a view what called it (LibreChat
// sends the arguments without the tool); a change it must never repeat, so a change has none
const againKey = "opencloud.eu/again"

func readOnly(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, OpenWorldHint: new(false)}
}

// adds is a tool that writes but removes or replaces nothing.
func adds(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, DestructiveHint: new(false), OpenWorldHint: new(false)}
}

// changes is a tool that replaces or removes something.
func changes(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, DestructiveHint: new(true), OpenWorldHint: new(false)}
}

// idempotent is a tool that a second call with the same input changes nothing more.
func idempotent(a *mcp.ToolAnnotations) *mcp.ToolAnnotations {
	a.IdempotentHint = true
	return a
}

type tools struct {
	access   Access
	server   *mcp.Server
	interval time.Duration
	log      *slog.Logger
	readOnly bool
	cloud    string
	// noGraphSearch is Options.NoGraphSearch.
	noGraphSearch bool
	// searches is whether the search tool is there, which list_folder points to
	searches bool
	// names are the tools added, which every result names for a view
	names []string
	// reads are the tools added that only read, whose call a result names to repeat
	reads map[string]bool
	// views are the addresses of the views, each whether the server offers it
	views map[string]bool
	// served are the views the toolsets added, which resources/list names
	served []*mcp.Resource
	// viewed is whether a tool added shows its result in a view
	viewed bool
}

// unchanged is how long a client may keep what changes only with a new server: the tools, the
// instructions, the views and the query guide; a restart with other flags shows within it
const unchanged = 5 * time.Minute

// cacheable sets the cache hints of a result: private throughout, as the tools and instructions
// follow the client's capabilities and the rest is a user's own; a user's documents and listings
// are stale at once
func cacheable(_ context.Context, req mcp.Request, c *mcp.Cacheable) {
	c.CacheScope = "private"
	c.TTLMs = 0

	switch r := req.(type) {
	case *mcp.ListToolsRequest, *mcp.ListPromptsRequest, *mcp.ListResourceTemplatesRequest,
		*mcp.ServerRequest[*mcp.DiscoverParams]:
		c.TTLMs = int(unchanged.Milliseconds())
	case *mcp.ReadResourceRequest:
		if r.Params != nil && !strings.HasPrefix(r.Params.URI, uriPrefix) {
			c.TTLMs = int(unchanged.Milliseconds())
		}
	}
}

// middleware answers resources/list for the request's user, whose documents are not resources
// added to the server, watches the spaces while a subscriptions/listen is open, names the
// server's tools in every tool result, and gives a client that shows no views neither the
// instructions nor the views of the tools.
func (t *tools) middleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		switch r := req.(type) {
		case *mcp.ServerRequest[*mcp.InitializeParams]:
			res, err := next(ctx, method, req)
			if out, ok := res.(*mcp.InitializeResult); ok && out != nil {
				out.Instructions = instructions(t.viewed && showsViews(r.Params.Capabilities), t.searches)
			}

			return res, err
		case *mcp.ServerRequest[*mcp.DiscoverParams]:
			res, err := next(ctx, method, req)
			if out, ok := res.(*mcp.DiscoverResult); ok && out != nil {
				out.Instructions = instructions(t.viewed && showsViews(r.ClientCapabilities()), t.searches)
			}

			return res, err
		case *mcp.ListToolsRequest:
			res, err := next(ctx, method, req)
			if out, ok := res.(*mcp.ListToolsResult); ok && out != nil && !showsViews(r.ClientCapabilities()) {
				// the slice is the result's own, its tools are the server's
				for i, tool := range out.Tools {
					out.Tools[i] = withoutView(tool)
				}
			}

			return res, err
		case *mcp.ListResourcesRequest:
			// answered here, so past the go-sdk's SetCacheable
			res, err := t.listResources(ctx, r)
			if res != nil {
				cacheable(ctx, r, &res.Cacheable)
			}

			return res, err
		case *mcp.CallToolRequest:
			res, err := next(ctx, method, req)
			if out, ok := res.(*mcp.CallToolResult); ok && out != nil {
				if out.Meta == nil {
					out.Meta = mcp.Meta{}
				}
				out.Meta[toolsKey] = t.names

				if r.Params != nil && t.reads[r.Params.Name] && !out.IsError {
					args := r.Params.Arguments
					if len(args) == 0 {
						args = json.RawMessage("{}")
					}

					out.Meta[againKey] = map[string]any{"name": r.Params.Name, "arguments": args}
				}
			}

			return res, err
		case *mcp.SubscriptionsListenRequest:
			if r.Params != nil && r.Params.Notifications != nil {
				listening, end := context.WithCancelCause(ctx)
				defer end(nil)

				go t.watch(listening, end, tokenInfo(ctx, r.Extra), r.Params.Notifications)

				res, err := next(listening, method, req)
				if cause := context.Cause(listening); errors.Is(cause, errSignInGone) {
					return nil, cause
				}

				return res, err
			}
		}

		return next(ctx, method, req)
	}
}

// client is the OpenCloud client for a call, signed in as the request's identity.
func (t *tools) client(ctx context.Context, req *mcp.CallToolRequest) (*opencloud.Client, error) {
	var info *auth.TokenInfo
	if req != nil && req.Extra != nil {
		info = req.Extra.TokenInfo
	}

	return t.access(ctx, info)
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}
