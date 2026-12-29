package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (t *tools) tagTools(s *mcp.Server) {
	t.addBrowser(s)

	add(t, s, &mcp.Tool{
		Name:        "list_tags",
		Title:       "List the tags",
		Description: "List the tags in use on the files and folders the user sees." + inView,
		Annotations: readOnly("List the tags"),
		Meta:        withView(browserView),
	}, t.listTags)

	add(t, s, &mcp.Tool{
		Name:        "add_tags",
		Title:       "Add tags",
		Description: "Tag a file or folder." + inView,
		Annotations: idempotent(adds("Add tags")),
		Meta:        withView(browserView),
	}, t.addTags)

	add(t, s, &mcp.Tool{
		Name:        "remove_tags",
		Title:       "Remove tags",
		Description: "Take tags off a file or folder." + inView,
		Annotations: idempotent(changes("Remove tags")),
		Meta:        withView(browserView),
	}, t.removeTags)
}

type (
	tagging struct {
		Space string   `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path  string   `json:"path" jsonschema:"a file or folder of the space, like guides/restore.md"`
		Tags  []string `json:"tags" jsonschema:"the tags, like invoice or 2026"`
	}
)

type tags struct {
	Tags []string `json:"tags"`
}

func (t *tools) listTags(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, tags, error) {
	c, err := t.client(ctx, req)
	if err != nil {
		return nil, tags{}, err
	}

	all, err := c.Tags(ctx)
	if err != nil {
		return nil, tags{}, err
	}

	if len(all) == 0 {
		return text("No tags are in use."), tags{Tags: all}, nil
	}

	return text(strings.Join(all, ", ")), tags{Tags: all}, nil
}

func (t *tools) addTags(ctx context.Context, req *mcp.CallToolRequest, in tagging) (*mcp.CallToolResult, listing, error) {
	return t.retag(ctx, req, in, true)
}

func (t *tools) removeTags(ctx context.Context, req *mcp.CallToolRequest, in tagging) (*mcp.CallToolResult, listing, error) {
	return t.retag(ctx, req, in, false)
}

func (t *tools) retag(ctx context.Context, req *mcp.CallToolRequest, in tagging, on bool) (*mcp.CallToolResult, listing, error) {
	c, sp, p, err := t.at(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, listing{}, err
	}

	retag := c.Untag
	if on {
		retag = c.Tag
	}

	now, err := retag(ctx, sp, p, in.Tags)
	if err != nil {
		return nil, listing{}, err
	}

	done := where(sp, p) + " has no tags."
	if len(now) > 0 {
		done = fmt.Sprintf("%s has the tags %s.", where(sp, p), strings.Join(now, ", "))
	}

	return t.folderShown(ctx, c, sp, parent(p), done, p)
}
