package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/opencloud-eu/opencloud-mcp/internal/document"
	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud"
)

func (t *tools) versionTools(s *mcp.Server) {
	t.addBrowser(s)
	t.addHistory(s)

	add(t, s, &mcp.Tool{
		Name:        "list_versions",
		Title:       "List the versions of a file",
		Description: "List the earlier versions of a file, each with its key, size and when it was written." + inView,
		Annotations: readOnly("List the versions of a file"),
		Meta:        withView(historyView),
	}, t.listVersions)

	add(t, s, &mcp.Tool{
		Name:        "read_version",
		Title:       "Read a version of a file",
		Description: "Read an earlier version of a file as text, the way read_file reads the current one." + inView,
		Annotations: readOnly("Read a version of a file"),
		Meta:        withView(historyView),
	}, t.readVersion)

	add(t, s, &mcp.Tool{
		Name:        "restore_version",
		Title:       "Restore a version of a file",
		Description: "Make an earlier version of a file the current one; the current one becomes a version." + inView,
		Annotations: changes("Restore a version of a file"),
		Meta:        withView(browserView),
	}, t.restoreVersion)
}

type (
	version struct {
		Space   string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path    string `json:"path" jsonschema:"the file's path in the space, like guides/restore.md"`
		Version string `json:"version" jsonschema:"the version's key as list_versions gives it"`
	}
)

type versions struct {
	Space opencloud.Space `json:"space"`
	Path  string          `json:"path"`
	// Current is the file as it is now, left out when it could not be read.
	Current  *opencloud.Item     `json:"current,omitempty"`
	Versions []opencloud.Version `json:"versions"`
}

func (t *tools) listVersions(ctx context.Context, req *mcp.CallToolRequest, in file) (*mcp.CallToolResult, versions, error) {
	c, sp, p, err := t.at(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, versions{}, err
	}

	all, err := c.Versions(ctx, sp, p)
	if err != nil {
		return nil, versions{}, err
	}

	out := versions{Space: sp, Path: p, Versions: all}
	if now, err := c.Item(ctx, sp, p); err != nil {
		// the versions are read, the view shows them without the file as it is now
		t.log.WarnContext(ctx, "reading the file of its versions", "space", sp.ID, "path", p, "err", err)
	} else {
		out.Current = &now
	}

	var b strings.Builder

	for _, v := range all {
		fmt.Fprintf(&b, "%s, %d bytes, key %s\n", v.Written.Format(time.RFC3339), v.Size, v.Key)
	}

	if len(all) == 0 {
		fmt.Fprintf(&b, "%s has no earlier versions.", p)
	}

	return text(b.String()), out, nil
}

// versionRead is a version's text for the view, beside the file's text now to show what changed;
// both are cut as the model's text is
type versionRead struct {
	Space   opencloud.Space `json:"space"`
	Path    string          `json:"path"`
	Version string          `json:"version"`
	// Text is for a view alone, as in reading.
	Text *string `json:"text,omitempty"`
	// Current is the file's text now, for a view alone, left out when it could not be read as text.
	Current *string `json:"current,omitempty"`
	Link    string  `json:"link,omitempty"`
}

func (t *tools) readVersion(ctx context.Context, req *mcp.CallToolRequest, in version) (*mcp.CallToolResult, versionRead, error) {
	c, sp, p, err := t.at(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, versionRead{}, err
	}

	b, err := c.ReadVersion(ctx, sp, p, in.Version)
	if err != nil {
		return nil, versionRead{}, err
	}

	body, err := document.Text(p, b)
	if errors.Is(err, document.ErrNotText) {
		return nil, versionRead{}, fmt.Errorf("%s is not a text file, PDF or office document", p)
	} else if err != nil {
		return nil, versionRead{}, fmt.Errorf("the version of %s cannot be read as text: %w", p, err)
	}

	out := versionRead{Space: sp, Path: p, Version: in.Version}
	if !t.viewedIn(req, historyView) {
		return text(asRead(body)), out, nil
	}

	out.Text = new(clip(body))

	// the version is read, the view shows it without what changed when the file itself fails
	if now, text, err := t.readIn(ctx, c, sp, p); err != nil {
		t.log.WarnContext(ctx, "reading the file beside its version", "space", sp.ID, "path", p, "err", err)
	} else {
		out.Current, out.Link = new(clip(text)), now.Link
	}

	return text(asRead(body)), out, nil
}

func (t *tools) restoreVersion(ctx context.Context, req *mcp.CallToolRequest, in version) (*mcp.CallToolResult, listing, error) {
	c, sp, p, err := t.at(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, listing{}, err
	}

	if err := c.RestoreVersion(ctx, sp, p, in.Version); err != nil {
		return nil, listing{}, err
	}

	done := fmt.Sprintf("%s in %s has the content of the version %s now; the one it had is a version.", p, sp.Name, in.Version)

	return t.folderShown(ctx, c, sp, parent(p), done, p)
}
