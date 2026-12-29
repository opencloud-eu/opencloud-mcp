package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/opencloud-eu/opencloud-mcp/internal/document"
	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud"
)

func (t *tools) fileTools(s *mcp.Server) {
	t.addBrowser(s)

	add(t, s, &mcp.Tool{
		Name:        "list_folder",
		Title:       "List a folder",
		Description: t.listFolderDescription(),
		Annotations: readOnly("List a folder"),
		Meta:        withView(browserView),
	}, t.listFolder)

	add(t, s, &mcp.Tool{
		Name:  "read_file",
		Title: "Read a file",
		Description: "Read a file of a space as text: markdown, plain text, CSV and other text as written, a PDF by its text layer, " +
			"a docx or odt as markdown, an xlsx or ods as CSV under a heading per sheet. " +
			"For one section of a markdown or office document, read_section reads only that. " +
			"A document past 100000 characters is cut, a markdown one with its outline for read_section." + textInView,
		Annotations: readOnly("Read a file"),
		Meta:        withView(browserView),
	}, t.readFile)

	add(t, s, &mcp.Tool{
		Name:  "read_section",
		Title: "Read a section of a document",
		Description: "Read one section of a markdown or office document by its heading, with everything under it down to the next heading " +
			"of its level. The exact heading wins, else the first that contains the words." + textInView,
		Annotations: readOnly("Read a section of a document"),
		Meta:        withView(browserView),
	}, t.readSection)

	add(t, s, &mcp.Tool{
		Name:        "write_file",
		Title:       "Write a file",
		Description: "Write a text file into a space, creating its folders. Replaces a file of that path." + inView,
		Annotations: idempotent(changes("Write a file")),
		Meta:        withView(browserView),
	}, t.writeFile)

	add(t, s, &mcp.Tool{
		Name:  "get_item",
		Title: "Get a file or folder",
		Description: "Get a file or folder, by its path or by its id as search, a share, an activity or a notification names it, " +
			"with its space and path, size, last modification, permissions and tags, " +
			"whether it is a favorite, how it is shared, the photo or audio details OpenCloud has of it " +
			"and the link that opens it in OpenCloud." + inView,
		Annotations: readOnly("Get a file or folder"),
		Meta:        withView(browserView),
	}, t.getItem)

	add(t, s, &mcp.Tool{
		Name:        "create_folder",
		Title:       "Create a folder",
		Description: "Create a folder in a space, with the folders above it." + inView,
		Annotations: idempotent(adds("Create a folder")),
		Meta:        withView(browserView),
	}, t.createFolder)

	add(t, s, &mcp.Tool{
		Name:  "move_item",
		Title: "Move a file or folder",
		Description: "Move or rename a file or folder within its space, creating the folders on the way. OpenCloud moves " +
			"nothing from one space to another: copy_item into the other space, then delete_item." + inView,
		Annotations: changes("Move a file or folder"),
		Meta:        withView(browserView),
	}, t.moveItem)

	add(t, s, &mcp.Tool{
		Name:        "copy_item",
		Title:       "Copy a file or folder",
		Description: "Copy a file or folder, within its space or into another one, creating the folders on the way." + inView,
		Annotations: changes("Copy a file or folder"),
		Meta:        withView(browserView),
	}, t.copyItem)

	add(t, s, &mcp.Tool{
		Name:        "delete_item",
		Title:       "Delete a file or folder",
		Description: "Delete a file or folder into the trash of its space, from where restore_from_trash brings it back." + inView,
		Annotations: changes("Delete a file or folder"),
		Meta:        withView(browserView),
	}, t.deleteItem)

	add(t, s, &mcp.Tool{
		Name:        "add_favorite",
		Title:       "Add a favorite",
		Description: "Mark a file or folder as a favorite of the user.",
		Annotations: idempotent(adds("Add a favorite")),
	}, t.addFavorite)

	add(t, s, &mcp.Tool{
		Name:        "remove_favorite",
		Title:       "Remove a favorite",
		Description: "Unmark a file or folder as a favorite of the user.",
		Annotations: idempotent(changes("Remove a favorite")),
	}, t.removeFavorite)

	add(t, s, &mcp.Tool{
		Name:        "preview_image",
		Title:       "Preview an image",
		Description: "Show an image, or the thumbnail OpenCloud makes of a document, as an image.",
		Annotations: readOnly("Preview an image"),
		Meta:        withView(browserView),
	}, t.previewImage)

	add(t, s, &mcp.Tool{
		Name:        "list_favorites",
		Title:       "List the favorites",
		Description: "List the files and folders the user marked as favorites, in one space or in all of them." + inView,
		Annotations: readOnly("List the favorites"),
		Meta:        withView(browserView),
	}, t.listFavorites)
}

type (
	folder struct {
		Space string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path  string `json:"path,omitempty" jsonschema:"a folder of the space, like guides; empty for its top"`
	}

	// listing is a folder's content, with its space and path for the view's breadcrumb.
	listing struct {
		Space   opencloud.Space   `json:"space"`
		Path    string            `json:"path"`
		Entries []opencloud.Entry `json:"entries"`
		// Changed are the paths of the entries a change made or changed, for the view to mark.
		Changed []string `json:"changed,omitempty"`
	}

	file struct {
		Space string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path  string `json:"path" jsonschema:"the file's path in the space, like guides/restore.md"`
	}

	opening struct {
		Space   string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path    string `json:"path" jsonschema:"the document's path in the space, like guides/restore.md"`
		Heading string `json:"heading" jsonschema:"a heading of the document, like Restore a single file"`
	}

	note struct {
		Space   string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path    string `json:"path" jsonschema:"where the file goes in the space, like notes/case-123.md"`
		Content string `json:"content" jsonschema:"the file's text"`
	}

	item struct {
		Space string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path  string `json:"path" jsonschema:"a file or folder of the space, like guides/restore.md"`
	}

	locator struct {
		Space string `json:"space,omitempty" jsonschema:"the space, by its name or id as list_spaces gives it; not needed with id"`
		Path  string `json:"path,omitempty" jsonschema:"a file or folder of the space, like guides/restore.md"`
		ID    string `json:"id,omitempty" jsonschema:"the item's id, as search, a share or a notification names it; instead of space and path"`
	}

	relocation struct {
		Space     string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path      string `json:"path" jsonschema:"a file or folder of the space, like guides/restore.md"`
		To        string `json:"to" jsonschema:"the new path in the same space, like archive/2026/restore.md"`
		Overwrite bool   `json:"overwrite,omitempty" jsonschema:"replace what is at the new path; refused when left out"`
	}

	transfer struct {
		Space     string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path      string `json:"path" jsonschema:"a file or folder of the space, like guides/restore.md"`
		To        string `json:"to" jsonschema:"the new path, like archive/2026/restore.md"`
		ToSpace   string `json:"toSpace,omitempty" jsonschema:"the space it goes to, by its name or id; its own space when left out"`
		Overwrite bool   `json:"overwrite,omitempty" jsonschema:"replace what is at the new path; refused when left out"`
	}

	picture struct {
		Space string `json:"space" jsonschema:"the space, by its name or id as list_spaces gives it"`
		Path  string `json:"path" jsonschema:"an image or document of the space, like photos/team.jpg"`
		Size  int    `json:"size,omitempty" jsonschema:"the longer side in pixels, 32 to 1024; 512 when left out"`
	}
)

func (t *tools) listFolder(ctx context.Context, req *mcp.CallToolRequest, in folder) (*mcp.CallToolResult, listing, error) {
	c, err := t.client(ctx, req)
	if err != nil {
		return nil, listing{}, err
	}

	sp, err := files(ctx, c, in.Space)
	if err != nil {
		return nil, listing{}, err
	}

	dir, err := opencloud.Clean(in.Path)
	if err != nil {
		return nil, listing{}, err
	}

	entries, err := c.List(ctx, sp, dir)
	if err != nil {
		return nil, listing{}, err
	}

	var b strings.Builder

	for _, e := range entries {
		if e.Folder {
			fmt.Fprintf(&b, "%s/\n", e.Path)
		} else {
			fmt.Fprintf(&b, "%s (%d bytes)\n", e.Path, e.Size)
		}
	}

	if len(entries) == 0 {
		b.WriteString("The folder is empty.")
	}

	return text(b.String()), listing{Space: sp, Path: dir, Entries: entries}, nil
}

// reading is a document as the browser shows it: its text as cut for the model, without the
// outline the model gets beside it
type reading struct {
	Space    opencloud.Space `json:"space"`
	Path     string          `json:"path"`
	MIMEType string          `json:"mimeType,omitempty"`
	// Text is for a view alone, a client without one has it as the result's text.
	Text *string `json:"text,omitempty"`
	Link string  `json:"link,omitempty"`
	// Pictured says the result's image is a preview of the file, which the view shows for its text.
	Pictured bool `json:"pictured,omitempty"`
}

func (t *tools) readFile(ctx context.Context, req *mcp.CallToolRequest, in file) (*mcp.CallToolResult, reading, error) {
	r, body, err := t.read(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, reading{}, err
	}

	if t.viewedIn(req, browserView) {
		r.Text = new(clip(body))
	}

	return text(asRead(body)), r, nil
}

// asRead is a document's text as a read gives it: cut past maxText, a cut markdown document
// with its outline.
func asRead(body string) string {
	cut := clip(body)
	if outline := document.Outline(body); cut != body && len(outline) > 0 {
		cut += "\nIts outline: " + strings.Join(outline, "; ")
	}

	return cut
}

func (t *tools) readSection(ctx context.Context, req *mcp.CallToolRequest, in opening) (*mcp.CallToolResult, reading, error) {
	r, body, err := t.read(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, reading{}, err
	}

	section, ok := document.Section(body, in.Heading)
	if !ok {
		outline := document.Outline(body)
		if len(outline) == 0 {
			return nil, reading{}, fmt.Errorf("%s has no headings; read it whole with read_file", in.Path)
		}

		return nil, reading{}, fmt.Errorf("%s has no heading %q; its headings are: %s", in.Path, in.Heading, strings.Join(outline, "; "))
	}

	section = clip(section)
	if t.viewedIn(req, browserView) {
		r.Text = &section
	}

	return text(section), r, nil
}

func (t *tools) writeFile(ctx context.Context, req *mcp.CallToolRequest, in note) (*mcp.CallToolResult, listing, error) {
	c, err := t.client(ctx, req)
	if err != nil {
		return nil, listing{}, err
	}

	sp, err := files(ctx, c, in.Space)
	if err != nil {
		return nil, listing{}, err
	}

	if err := c.Write(ctx, sp, in.Path, []byte(in.Content)); err != nil {
		return nil, listing{}, err
	}

	p, err := opencloud.Clean(in.Path)
	if err != nil {
		return nil, listing{}, err
	}

	return t.folderShown(ctx, c, sp, parent(p), fmt.Sprintf("Wrote %s in %s (%d bytes).", p, sp.Name, len(in.Content)), p)
}

func (t *tools) addFavorite(ctx context.Context, req *mcp.CallToolRequest, in item) (*mcp.CallToolResult, any, error) {
	return t.favorite(ctx, req, in, true)
}

func (t *tools) removeFavorite(ctx context.Context, req *mcp.CallToolRequest, in item) (*mcp.CallToolResult, any, error) {
	return t.favorite(ctx, req, in, false)
}

func (t *tools) favorite(ctx context.Context, req *mcp.CallToolRequest, in item, on bool) (*mcp.CallToolResult, any, error) {
	c, err := t.client(ctx, req)
	if err != nil {
		return nil, nil, err
	}

	sp, err := files(ctx, c, in.Space)
	if err != nil {
		return nil, nil, err
	}

	if err := c.Favorite(ctx, sp, in.Path, on); err != nil {
		return nil, nil, err
	}

	p, err := opencloud.Clean(in.Path)
	if err != nil {
		return nil, nil, err
	}

	if on {
		return text(fmt.Sprintf("%s in %s is a favorite.", p, sp.Name)), nil, nil
	}

	return text(fmt.Sprintf("%s in %s is no favorite.", p, sp.Name)), nil, nil
}

func (t *tools) getItem(ctx context.Context, req *mcp.CallToolRequest, in locator) (*mcp.CallToolResult, opencloud.Item, error) {
	c, err := t.client(ctx, req)
	if err != nil {
		return nil, opencloud.Item{}, err
	}

	var it opencloud.Item

	switch {
	case in.ID != "":
		it, err = c.ItemByID(ctx, in.ID)
	case in.Space == "":
		return nil, opencloud.Item{}, errors.New("name the space and the path, or the id")
	default:
		var sp opencloud.Space
		if sp, err = files(ctx, c, in.Space); err == nil {
			it, err = c.Item(ctx, sp, in.Path)
		}
	}

	if err != nil {
		return nil, opencloud.Item{}, err
	}

	return text(describe(it)), it, nil
}

// describe is an item in lines a model reads.
func describe(it opencloud.Item) string {
	var b strings.Builder

	where := it.Path
	if where == "" {
		where = "the top"
	} else if it.Folder {
		where += "/"
	}

	fmt.Fprintf(&b, "%s in %s, id %s\n", where, cmp.Or(it.SpaceName, it.Space), it.ID)

	if it.Folder {
		b.WriteString("a folder")
	} else {
		fmt.Fprintf(&b, "%s, %d bytes", it.MIMEType, it.Size)
	}

	if !it.Modified.IsZero() {
		fmt.Fprintf(&b, ", changed %s", it.Modified.UTC().Format(time.RFC3339))
	}

	b.WriteString("\n")

	for _, l := range []struct {
		name   string
		values []string
	}{{"tags", it.Tags}, {"shared", it.Shared}, {"the user may", it.Permissions}} {
		if len(l.values) > 0 {
			fmt.Fprintf(&b, "%s: %s\n", l.name, strings.Join(l.values, ", "))
		}
	}

	if it.Favorite {
		b.WriteString("a favorite\n")
	}

	for _, f := range []struct {
		name  string
		set   bool
		facet any
	}{
		{"image", it.Image != nil, it.Image}, {"photo", it.Photo != nil, it.Photo}, {"audio", it.Audio != nil, it.Audio},
		{"video", it.Video != nil, it.Video}, {"location", it.Location != nil, it.Location},
	} {
		if f.set {
			j, _ := json.Marshal(f.facet) //nolint:errchkjson // a facet of plain numbers and strings
			fmt.Fprintf(&b, "%s: %s\n", f.name, j)
		}
	}

	if it.Link != "" {
		fmt.Fprintf(&b, "opens at %s\n", it.Link)
	}

	return b.String()
}

func (t *tools) createFolder(ctx context.Context, req *mcp.CallToolRequest, in item) (*mcp.CallToolResult, listing, error) {
	c, sp, p, err := t.at(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, listing{}, err
	}

	if err := c.MakeFolder(ctx, sp, p); err != nil {
		return nil, listing{}, err
	}

	return t.folderShown(ctx, c, sp, parent(p), fmt.Sprintf("%s is a folder in %s.", p, sp.Name), p)
}

func (t *tools) moveItem(ctx context.Context, req *mcp.CallToolRequest, in relocation) (*mcp.CallToolResult, listing, error) {
	c, sp, p, err := t.at(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, listing{}, err
	}

	to, err := opencloud.Clean(in.To)
	if err != nil {
		return nil, listing{}, err
	}

	if err := c.Move(ctx, sp, p, to, in.Overwrite); err != nil {
		return nil, listing{}, err
	}

	return t.folderShown(ctx, c, sp, parent(to), fmt.Sprintf("Moved %s to %s in %s.", p, to, sp.Name), to)
}

func (t *tools) copyItem(ctx context.Context, req *mcp.CallToolRequest, in transfer) (*mcp.CallToolResult, listing, error) {
	c, sp, p, err := t.at(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, listing{}, err
	}

	dst := sp
	if in.ToSpace != "" {
		if dst, err = files(ctx, c, in.ToSpace); err != nil {
			return nil, listing{}, err
		}
	}

	to, err := opencloud.Clean(in.To)
	if err != nil {
		return nil, listing{}, err
	}

	if err := c.Copy(ctx, sp, p, dst, to, in.Overwrite); err != nil {
		return nil, listing{}, err
	}

	return t.folderShown(ctx, c, dst, parent(to), fmt.Sprintf("Copied %s in %s to %s in %s.", p, sp.Name, to, dst.Name), to)
}

func (t *tools) deleteItem(ctx context.Context, req *mcp.CallToolRequest, in item) (*mcp.CallToolResult, listing, error) {
	c, sp, p, err := t.at(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, listing{}, err
	}

	if err := c.Delete(ctx, sp, p); err != nil {
		return nil, listing{}, err
	}

	return t.folderShown(ctx, c, sp, parent(p), fmt.Sprintf("Deleted %s from %s; it is in the trash of %s now.", p, sp.Name, sp.Name))
}

// parent is the folder the clean path p is in, empty for the top of the space.
func parent(p string) string {
	if dir := path.Dir(p); dir != "." {
		return dir
	}

	return ""
}

// folderShown is the result of a change in the folder dir of the space: the sentence, and the
// folder read again for the view, with the paths the change made or changed marked
func (t *tools) folderShown(ctx context.Context, c *opencloud.Client, sp opencloud.Space, dir, done string, changed ...string) (*mcp.CallToolResult, listing, error) {
	entries, err := c.List(ctx, sp, dir)
	if err != nil {
		// the change is done, failing the call would tell the model otherwise; the view shows less
		t.log.WarnContext(ctx, "reading the folder after a change", "space", sp.ID, "path", dir, "err", err)
	}

	// an empty list, not none, keeps the view on the folder page
	if entries == nil {
		entries = []opencloud.Entry{}
	}

	return text(done), listing{Space: sp, Path: dir, Entries: entries, Changed: changed}, nil
}

func (t *tools) previewImage(ctx context.Context, req *mcp.CallToolRequest, in picture) (*mcp.CallToolResult, reading, error) {
	size := cmp.Or(in.Size, 512)
	if size < 32 || size > 1024 {
		return nil, reading{}, fmt.Errorf("a preview is 32 to 1024 pixels, not %d", size)
	}

	c, sp, p, err := t.at(ctx, req, in.Space, in.Path)
	if err != nil {
		return nil, reading{}, err
	}

	b, kind, err := c.Preview(ctx, sp, p, size)
	if err != nil {
		return nil, reading{}, err
	}

	out := reading{Space: sp, Path: p, Pictured: true}

	// the view's name, type and link; the preview says none of them, and it is rendered without them
	if it, err := c.Item(ctx, sp, p); err != nil {
		t.log.WarnContext(ctx, "looking up the file previewed", "space", sp.ID, "path", p, "err", err)
	} else {
		out.Path, out.MIMEType, out.Link = it.Path, it.MIMEType, it.Link
	}

	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: b, MIMEType: kind}}}, out, nil
}

// at is the client, the space and the clean path a tool's input names, the space one whose files
// the tools can work with.
func (t *tools) at(ctx context.Context, req *mcp.CallToolRequest, space, p string) (*opencloud.Client, opencloud.Space, string, error) {
	c, err := t.client(ctx, req)
	if err != nil {
		return nil, opencloud.Space{}, "", err
	}

	sp, err := files(ctx, c, space)
	if err != nil {
		return nil, opencloud.Space{}, "", err
	}

	p, err = opencloud.Clean(p)
	if err != nil {
		return nil, opencloud.Space{}, "", err
	}

	return c, sp, p, nil
}

// space is the client and the space a tool's input names, a vault too.
func (t *tools) space(ctx context.Context, req *mcp.CallToolRequest, ref string) (*opencloud.Client, opencloud.Space, error) {
	c, err := t.client(ctx, req)
	if err != nil {
		return nil, opencloud.Space{}, err
	}

	sp, err := c.Space(ctx, ref)
	if err != nil {
		return nil, opencloud.Space{}, err
	}

	return c, sp, nil
}

// files is the space ref names, refused when its files reach this server encrypted.
func files(ctx context.Context, c *opencloud.Client, ref string) (opencloud.Space, error) {
	sp, err := c.Space(ctx, ref)
	if err != nil {
		return opencloud.Space{}, err
	}

	return sp, sp.Readable()
}

// read is a file of the space and its text.
func (t *tools) read(ctx context.Context, req *mcp.CallToolRequest, space, p string) (reading, string, error) {
	c, err := t.client(ctx, req)
	if err != nil {
		return reading{}, "", err
	}

	sp, err := files(ctx, c, space)
	if err != nil {
		return reading{}, "", err
	}

	return t.readIn(ctx, c, sp, p)
}

// readIn is read in a space already found.
func (t *tools) readIn(ctx context.Context, c *opencloud.Client, sp opencloud.Space, p string) (reading, string, error) {
	b, err := c.Read(ctx, sp, p)
	if err != nil {
		return reading{}, "", err
	}

	body, err := document.Text(p, b)
	if errors.Is(err, document.ErrNotText) {
		return reading{}, "", fmt.Errorf("%s is not a text file, PDF or office document", p)
	} else if err != nil {
		return reading{}, "", fmt.Errorf("%s cannot be read as text: %w", p, err)
	}

	out := reading{Space: sp, Path: p}

	// the view's type and link; the content alone says neither, and the text is read without them
	if it, err := c.Item(ctx, sp, p); err != nil {
		t.log.WarnContext(ctx, "looking up the file read", "space", sp.ID, "path", p, "err", err)
	} else {
		out.Path, out.MIMEType, out.Link = it.Path, it.MIMEType, it.Link
	}

	return out, body, nil
}

// clip cuts s past maxText characters, saying so.
func clip(s string) string {
	if r := []rune(s); len(r) > maxText {
		return string(r[:maxText]) + fmt.Sprintf("\n\n(Cut here: the first %d of %d characters.)", maxText, len(r))
	}

	return s
}

// listFolderDescription points to search for a whole tree: every list_folder opens a view of its own.
func (t *tools) listFolderDescription() string {
	d := "List the files and folders in a folder of a space, one level deep, with their sizes."
	if t.searches {
		d += " For every file of a space or of a folder and below, call search once with the space, the " +
			"folder and type file instead of a list_folder per folder."
	}

	return d + inView
}
