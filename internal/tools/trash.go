package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud"
)

func (t *tools) trashTools(s *mcp.Server) {
	t.addBrowser(s)

	add(t, s, &mcp.Tool{
		Name:  "list_trash",
		Title: "List the trash",
		Description: "List what was deleted in a space, or in every space whose trash the user sees, newest first, each with its " +
			"old path, when it was deleted and its key." + inView,
		Annotations: readOnly("List the trash"),
		Meta:        withView(browserView),
	}, t.listTrash)

	add(t, s, &mcp.Tool{
		Name:        "restore_from_trash",
		Title:       "Restore from the trash",
		Description: "Bring a deleted file or folder back from the trash of its space, to its old path or another one." + inView,
		Annotations: adds("Restore from the trash"),
		Meta:        withView(browserView),
	}, t.restoreFromTrash)

	add(t, s, &mcp.Tool{
		Name:        "delete_from_trash",
		Title:       "Delete from the trash",
		Description: "Delete one file or folder from the trash of a space for good." + inView,
		Annotations: idempotent(changes("Delete from the trash")),
		Meta:        withView(browserView),
	}, t.deleteFromTrash)

	add(t, s, &mcp.Tool{
		Name:        "empty_trash",
		Title:       "Empty the trash",
		Description: "Delete everything in the trash of a space for good." + inView,
		Annotations: idempotent(changes("Empty the trash")),
		Meta:        withView(browserView),
	}, t.emptyTrash)
}

type (
	bin struct {
		Space string `json:"space,omitempty" jsonschema:"the space, by its name or id as list_spaces gives it; every space when left out"`
	}

	trashed struct {
		Space string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Key   string `json:"key" jsonschema:"the deleted item's key as list_trash gives it"`
		To    string `json:"to,omitempty" jsonschema:"where restore_from_trash puts it, like guides/restore.md; its old path when left out"`
	}
)

type trash struct {
	// Space is the one space whose trash it is, none for the trash of every space.
	Space   *opencloud.Space    `json:"space,omitempty"`
	Deleted []opencloud.Deleted `json:"deleted"`
}

func (t *tools) listTrash(ctx context.Context, req *mcp.CallToolRequest, in bin) (*mcp.CallToolResult, trash, error) {
	c, err := t.client(ctx, req)
	if err != nil {
		return nil, trash{}, err
	}

	var (
		spaces []opencloud.Space
		one    *opencloud.Space
	)

	if in.Space != "" {
		sp, err := files(ctx, c, in.Space)
		if err != nil {
			return nil, trash{}, err
		}

		spaces, one = []opencloud.Space{sp}, &sp
	} else if spaces, err = c.Spaces(ctx); err != nil {
		return nil, trash{}, err
	}

	all := []opencloud.Deleted{}

	for _, sp := range spaces {
		// a vault's trash holds encrypted names
		if in.Space == "" && (!sp.HasTrash() || sp.Vault) {
			continue
		}

		deleted, err := c.Trash(ctx, sp)
		if in.Space == "" && errors.Is(err, opencloud.ErrDenied) {
			continue
		} else if err != nil {
			return nil, trash{}, err
		}

		all = append(all, deleted...)
	}

	var b strings.Builder

	for _, d := range all {
		kind := fmt.Sprintf("%d bytes", d.Size)
		if d.Folder {
			kind = "a folder"
		}

		fmt.Fprintf(&b, "%s in %s (%s), deleted %s, key %s\n", d.Path, d.SpaceName, kind, d.Deleted.Format(time.RFC3339), d.Key)
	}

	if len(all) == 0 {
		b.WriteString("The trash is empty.")
	}

	return text(b.String()), trash{Space: one, Deleted: all}, nil
}

func (t *tools) restoreFromTrash(ctx context.Context, req *mcp.CallToolRequest, in trashed) (*mcp.CallToolResult, listing, error) {
	c, sp, to, err := t.at(ctx, req, in.Space, in.To)
	if err != nil {
		return nil, listing{}, err
	}

	at, err := c.Restore(ctx, sp, in.Key, to)
	if err != nil {
		return nil, listing{}, err
	}

	return t.folderShown(ctx, c, sp, parent(at), fmt.Sprintf("Restored %s in %s.", at, sp.Name), at)
}

func (t *tools) deleteFromTrash(ctx context.Context, req *mcp.CallToolRequest, in trashed) (*mcp.CallToolResult, trash, error) {
	c, sp, _, err := t.at(ctx, req, in.Space, "")
	if err != nil {
		return nil, trash{}, err
	}

	if err := c.Purge(ctx, sp, in.Key); err != nil {
		return nil, trash{}, err
	}

	return t.trashShown(ctx, c, sp, fmt.Sprintf("Deleted %s from the trash of %s for good.", in.Key, sp.Name))
}

func (t *tools) emptyTrash(ctx context.Context, req *mcp.CallToolRequest, in space) (*mcp.CallToolResult, trash, error) {
	c, sp, _, err := t.at(ctx, req, in.Space, "")
	if err != nil {
		return nil, trash{}, err
	}

	if err := c.EmptyTrash(ctx, sp); err != nil {
		return nil, trash{}, err
	}

	return t.trashShown(ctx, c, sp, fmt.Sprintf("The trash of %s is empty.", sp.Name))
}

// trashShown tells the model done and gives the view the trash of the space, read after a change.
func (t *tools) trashShown(ctx context.Context, c *opencloud.Client, sp opencloud.Space, done string) (*mcp.CallToolResult, trash, error) {
	deleted, err := c.Trash(ctx, sp)
	if err != nil {
		// the change is done, failing the call would tell the model otherwise; the view shows less
		t.log.WarnContext(ctx, "reading the trash after a change", "space", sp.ID, "err", err)
	}

	// an empty list, not none, keeps the view on the trash page
	if deleted == nil {
		deleted = []opencloud.Deleted{}
	}

	return text(done), trash{Space: &sp, Deleted: deleted}, nil
}
