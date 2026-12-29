package tools

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/opencloud-eu/opencloud-mcp/internal/kql"
	"github.com/opencloud-eu/opencloud-mcp/internal/opencloud"
)

// maxHits bounds a search; maxExamples bounds the examples a refused query is answered with.
const (
	maxHits     = 200
	maxExamples = 8
)

// language is the query language as a resource, the examples of OpenCloud's parity report.
var language = &mcp.Resource{
	URI:   "opencloud:///search/kql",
	Name:  "kql",
	Title: "OpenCloud's search query language",
	Description: "How to write a query for search: every example ran against both of OpenCloud's search engines with the " +
		"same answer.",
	MIMEType: "text/markdown",
}

func (t *tools) searchTools(s *mcp.Server) {
	s.AddResource(language, readGuide)
	t.addBrowser(s)

	tool := &mcp.Tool{
		Name:  "search",
		Title: "Search",
		Description: "Search with OpenCloud's own search, in one space or in all of them: by words in the name or, where " +
			"the instance extracts it, the text; and by folder, tags, type, modification, size and favorites. " +
			"kql takes a query of OpenCloud's query language, like " + `tag:("invoice") AND NOT mediatype:pdf` + "; " +
			language.URI + " shows it by example. Gives each file's space and path, to read with read_file",
		Annotations: readOnly("Search"),
		Meta:        withView(browserView),
	}

	// an OpenCloud before 9.3.0 has no LibreGraph search and is searched by WebDAV, with the filters only
	if t.noGraphSearch {
		tool.Description += "." + inView
		add(t, s, tool, t.searchDAV)

		return
	}

	tool.Description += ", with the audio, photo, image and location facets OpenCloud extracted. sortBy orders the " +
		"hits by a field; aggregations count or measure over everything the query matches, like the songs per " +
		"artist with the sum of their duration, or the photos per month by ranges of photo.takenDateTime." + inView
	add(t, s, tool, t.search)
}

type (
	// filters are the inputs both searches take, the terms of the query.
	filters struct {
		Space          string   `json:"space,omitempty" jsonschema:"the space, by its name or id as list_spaces gives it; every space when left out"`
		Query          string   `json:"query,omitempty" jsonschema:"words to look for in names and text, each of them, like restore snapshot"`
		KQL            string   `json:"kql,omitempty" jsonschema:"a query of OpenCloud's query language, like tag:(\"invoice\") AND size>1000000"`
		Folder         string   `json:"folder,omitempty" jsonschema:"only in this folder of the space and below, like guides; needs the space"`
		Tags           []string `json:"tags,omitempty" jsonschema:"only what carries all of these tags"`
		Type           string   `json:"type,omitempty" jsonschema:"file, folder, document, spreadsheet, presentation, pdf, image, video, audio, archive, or a MIME type like text/markdown"`
		ModifiedAfter  string   `json:"modifiedAfter,omitempty" jsonschema:"only what changed after this, as 2026-01-31 or 2026-01-31T12:00:00Z; a date is midnight UTC"`
		ModifiedBefore string   `json:"modifiedBefore,omitempty" jsonschema:"only what changed before this, as 2026-01-31 or 2026-01-31T12:00:00Z"`
		LargerThan     int64    `json:"largerThan,omitempty" jsonschema:"only what is larger than this many bytes"`
		SmallerThan    int64    `json:"smallerThan,omitempty" jsonschema:"only what is smaller than this many bytes"`
		Favorites      bool     `json:"favorites,omitempty" jsonschema:"only the user's favorites"`
	}

	// query is the search by LibreGraph: the filters, a page of the hits in an order, and aggregations.
	query struct {
		filters
		Limit        int           `json:"limit,omitempty" jsonschema:"how many results to return, 1 to 200; 20 when left out, and none when aggregations are asked for"`
		Offset       int           `json:"offset,omitempty" jsonschema:"skip this many results first, for the next page"`
		SortBy       string        `json:"sortBy,omitempty" jsonschema:"order the results by this field, spelled like the property of a hit (not like the query's field): name, size, mimeType, lastModifiedDateTime, or any single-valued property of a facet as facet.property, like photo.takenDateTime, audio.year or image.width; by relevance when left out"`
		Descending   bool          `json:"descending,omitempty" jsonschema:"the largest or latest first"`
		Aggregations []aggregation `json:"aggregations,omitempty" jsonschema:"counts the files per value of a field, over what the query matches or, with no query, over every file; songs per artist is [{field: audio.artist}], no metric; also measures a number field (sum, avg, min, max), buckets by ranges, and nests, like the albums of each artist with the sum of their duration"`
	}

	// davQuery is the search by WebDAV, for an OpenCloud without LibreGraph's search: the filters and how many.
	davQuery struct {
		filters
		Limit int `json:"limit,omitempty" jsonschema:"how many results to return, 1 to 200; 20 when left out"`
	}

	// aggregation, inner and leaf are one aggregation three levels deep, as far as the server nests
	// them: artist, then album, then the sum of the duration.
	aggregation struct {
		Field           string  `json:"field" jsonschema:"the field to group by or to measure, spelled like the property of a hit (not like the query's field): name, size, mimeType, @libre.graph.tags, or any property of a facet as facet.property, like audio.artist, audio.album, audio.genre, audio.year, photo.cameraModel or image.width; a date field, lastModifiedDateTime or photo.takenDateTime, only with ranges"`
		Metric          string  `json:"metric,omitempty" jsonschema:"leave out to count the files per value; only sum, avg, min or max, to measure a number field instead of counting (count is not a metric); audio.duration is milliseconds, size bytes"`
		Size            int     `json:"size,omitempty" jsonschema:"how many buckets at most; 10 when left out, and every range of ranges"`
		SortBy          string  `json:"sortBy,omitempty" jsonschema:"count, keyAsString or keyAsNumber; the most frequent first when left out"`
		Descending      bool    `json:"descending,omitempty" jsonschema:"the largest first"`
		MinimumCount    int     `json:"minimumCount,omitempty" jsonschema:"leave out buckets with fewer matches"`
		Ranges          []span  `json:"ranges,omitempty" jsonschema:"buckets by ranges of a number or date field instead of by value, like the months of photo.takenDateTime"`
		SubAggregations []inner `json:"subAggregations,omitempty" jsonschema:"aggregations within each bucket, like the albums of each artist"`
	}

	inner struct {
		Field           string `json:"field"`
		Metric          string `json:"metric,omitempty" jsonschema:"sum, avg, min or max of a number field, instead of buckets"`
		Size            int    `json:"size,omitempty"`
		SortBy          string `json:"sortBy,omitempty" jsonschema:"count, keyAsString or keyAsNumber"`
		Descending      bool   `json:"descending,omitempty"`
		MinimumCount    int    `json:"minimumCount,omitempty"`
		Ranges          []span `json:"ranges,omitempty"`
		SubAggregations []leaf `json:"subAggregations,omitempty" jsonschema:"aggregations within each bucket, like the sum of the duration of each album"`
	}

	leaf struct {
		Field        string `json:"field"`
		Metric       string `json:"metric,omitempty" jsonschema:"sum, avg, min or max of a number field, instead of buckets"`
		Size         int    `json:"size,omitempty"`
		SortBy       string `json:"sortBy,omitempty" jsonschema:"count, keyAsString or keyAsNumber"`
		Descending   bool   `json:"descending,omitempty"`
		MinimumCount int    `json:"minimumCount,omitempty"`
		Ranges       []span `json:"ranges,omitempty"`
	}

	// span is a range, from inclusive to exclusive.
	span struct {
		From string `json:"from,omitempty" jsonschema:"a number or an RFC 3339 date like 2026-01-01T00:00:00Z; open when left out"`
		To   string `json:"to,omitempty" jsonschema:"a number or an RFC 3339 date; open when left out"`
	}

	favorites struct {
		Space string `json:"space,omitempty" jsonschema:"the space, by its name or id as list_spaces gives it; every space when left out"`
		Limit int    `json:"limit,omitempty" jsonschema:"how many favorites to return, 1 to 200; 200 when left out"`
	}

	// found is the structured answer; the aggregations nest to any depth, which an output schema
	// cannot say, so they go as they are. A field of any needs its description: without one its
	// schema is true, and clients on the TypeScript SDK drop every tool over it.
	found struct {
		Query        string          `json:"query"`
		Total        int64           `json:"total"`
		Filter       any             `json:"filter,omitempty" jsonschema:"what search was asked, for the view to search again with a filter changed"`
		Hits         []opencloud.Hit `json:"hits"`
		Aggregations any             `json:"aggregations,omitempty" jsonschema:"the buckets and metrics of the aggregations asked for"`
	}
)

func (t *tools) search(ctx context.Context, req *mcp.CallToolRequest, in query) (*mcp.CallToolResult, found, error) {
	f, err := in.filter()
	if err != nil {
		return nil, found{}, err
	}

	page := opencloud.Query{From: in.Offset, Size: in.Limit}
	if in.SortBy != "" {
		page.Sort = []opencloud.Sort{{Field: in.SortBy, Descending: in.Descending}}
	}

	for _, a := range in.Aggregations {
		page.Aggregations = append(page.Aggregations, a.option())
	}

	otherwise := 20
	if len(page.Aggregations) > 0 {
		otherwise = 0
	}

	res, out, err := t.find(ctx, req, in.Space, f, page, otherwise)
	if err != nil {
		return nil, found{}, err
	}

	out.Filter = &in

	return res, out, nil
}

func (t *tools) searchDAV(ctx context.Context, req *mcp.CallToolRequest, in davQuery) (*mcp.CallToolResult, found, error) {
	f, err := in.filter()
	if err != nil {
		return nil, found{}, err
	}

	res, out, err := t.find(ctx, req, in.Space, f, opencloud.Query{Size: in.Limit}, 20)
	if err != nil {
		return nil, found{}, err
	}

	out.Filter = &in

	return res, out, nil
}

// filter is the inputs as the terms of a query.
func (in filters) filter() (kql.Filter, error) {
	f := kql.Filter{Words: in.Query, Query: in.KQL, Tags: in.Tags, Type: in.Type, Larger: in.LargerThan, Smaller: in.SmallerThan, Favorites: in.Favorites}

	var err error

	if f.After, err = moment(in.ModifiedAfter); err != nil {
		return f, err
	}

	if f.Before, err = moment(in.ModifiedBefore); err != nil {
		return f, err
	}

	if in.Folder != "" {
		if in.Space == "" {
			return f, errors.New("a folder needs its space")
		}

		if f.Folder, err = opencloud.Clean(in.Folder); err != nil {
			return f, err
		}
	}

	return f, nil
}

func (a aggregation) option() opencloud.Aggregation {
	o := opencloud.Aggregation{Field: a.Field, Size: buckets(a.Size, a.Ranges, a.Metric), SortBy: a.SortBy, Descending: a.Descending, MinimumCount: a.MinimumCount, Ranges: spans(a.Ranges), Metric: a.Metric}
	for _, s := range a.SubAggregations {
		o.Sub = append(o.Sub, s.option())
	}

	return o
}

func (a inner) option() opencloud.Aggregation {
	o := opencloud.Aggregation{Field: a.Field, Size: buckets(a.Size, a.Ranges, a.Metric), SortBy: a.SortBy, Descending: a.Descending, MinimumCount: a.MinimumCount, Ranges: spans(a.Ranges), Metric: a.Metric}
	for _, s := range a.SubAggregations {
		o.Sub = append(o.Sub, s.option())
	}

	return o
}

func (a leaf) option() opencloud.Aggregation {
	return opencloud.Aggregation{Field: a.Field, Size: buckets(a.Size, a.Ranges, a.Metric), SortBy: a.SortBy, Descending: a.Descending, MinimumCount: a.MinimumCount, Ranges: spans(a.Ranges), Metric: a.Metric}
}

// buckets is how many buckets to ask for: OpenCloud answers all of them when none is named, so
// the buckets by value are held to 10; ranges and a metric are as many as they are.
func buckets(size int, ranges []span, metric string) int {
	if size <= 0 && len(ranges) == 0 && metric == "" {
		return 10
	}

	return size
}

func spans(in []span) []opencloud.Range {
	out := make([]opencloud.Range, 0, len(in))
	for _, r := range in {
		out = append(out, opencloud.Range{From: r.From, To: r.To})
	}

	return out
}

func (t *tools) listFavorites(ctx context.Context, req *mcp.CallToolRequest, in favorites) (*mcp.CallToolResult, found, error) {
	return t.find(ctx, req, in.Space, kql.Filter{Favorites: true}, opencloud.Query{Size: in.Limit}, maxHits)
}

// find runs the filter's query in the space, or in every space when it is empty; page says which
// hits, in what order, and what to aggregate. A size left at 0 is otherwise.
func (t *tools) find(ctx context.Context, req *mcp.CallToolRequest, space string, f kql.Filter, page opencloud.Query, otherwise int) (*mcp.CallToolResult, found, error) {
	q, err := f.KQL()
	if errors.Is(err, kql.ErrNothing) && len(page.Aggregations) > 0 {
		// only aggregations asked for: they are over every file the user sees, folders left out
		q, err = "mediatype:file", nil
	}

	if err != nil {
		return nil, found{}, err
	}

	if err := kql.Check(q); err != nil {
		return nil, found{}, withExamples(err, q)
	}

	c, err := t.client(ctx, req)
	if err != nil {
		return nil, found{}, err
	}

	var in *opencloud.Space

	if space != "" {
		sp, err := files(ctx, c, space)
		if err != nil {
			return nil, found{}, err
		}

		in = &sp
	}

	if page.Size <= 0 {
		page.Size = otherwise
	}

	page.KQL = q
	page.Size = min(page.Size, maxHits)

	res, err := t.run(ctx, c, in, page)
	switch {
	case errors.Is(err, opencloud.ErrBadQuery):
		return nil, found{}, withExamples(err, q)
	case errors.Is(err, opencloud.ErrBadSearch) && len(page.Aggregations) > 0:
		return nil, found{}, fmt.Errorf("%w. %s", err, aggregationFields)
	case errors.Is(err, opencloud.ErrNoGraphSearch):
		return nil, found{}, fmt.Errorf("%w; the MCP server is to be started with --no-graph-search for it", err)
	case err != nil:
		return nil, found{}, err
	}

	hits := res.Hits

	var b strings.Builder

	for _, h := range hits {
		if in == nil {
			b.WriteString(h.SpaceName + ": ")
		}

		b.WriteString(h.Path)

		if h.Folder {
			b.WriteString("/")
		}

		if len(h.Tags) > 0 {
			fmt.Fprintf(&b, " [%s]", strings.Join(h.Tags, ", "))
		}

		if h.Highlights != "" {
			b.WriteString(": " + h.Highlights)
		}

		b.WriteString("\n")
	}

	if len(hits) == 0 && res.Total == 0 {
		where := "any space"
		if in != nil {
			where = in.Name
		}

		fmt.Fprintf(&b, "Nothing in %s matches %s.", where, q)

		for _, d := range kql.Doubts(q) {
			b.WriteString(" " + d + ".")
		}
	}

	if len(res.Aggregations) > 0 {
		fmt.Fprintf(&b, "%d matches in all.\n", res.Total)
		facets(&b, res.Aggregations, "")
	}

	out := found{Query: q, Total: res.Total, Hits: hits}
	if len(res.Aggregations) > 0 {
		out.Aggregations = res.Aggregations
	}

	return text(b.String()), out, nil
}

// run is the search by LibreGraph, or by WebDAV with noGraphSearch, which counts only the hits it returns.
func (t *tools) run(ctx context.Context, c *opencloud.Client, in *opencloud.Space, page opencloud.Query) (opencloud.Result, error) {
	if !t.noGraphSearch {
		return c.Search(ctx, in, page)
	}

	hits, err := c.SearchDAV(ctx, in, page.KQL, page.Size)

	return opencloud.Result{Total: int64(len(hits)), Hits: hits}, err
}

// facets writes the aggregations as an outline: a metric as one line, buckets as a line each,
// with what is aggregated within a bucket indented below it.
func facets(b *strings.Builder, in []opencloud.Facet, indent string) {
	for _, f := range in {
		if f.Metric != "" {
			value := "no value"
			if f.Value != nil {
				value = strconv.FormatFloat(*f.Value, 'f', -1, 64)
			}

			fmt.Fprintf(b, "%s%s of %s: %s\n", indent, f.Metric, f.Field, value)

			continue
		}

		fmt.Fprintf(b, "%s%s:\n", indent, f.Field)

		for _, bk := range f.Buckets {
			fmt.Fprintf(b, "%s  %s: %d\n", indent, bk.Key, bk.Count)
			facets(b, bk.Aggregations, indent+"    ")
		}
	}
}

const aggregationFields = "An aggregation's field is spelled like the property of a hit: name, size, mimeType, " +
	"lastModifiedDateTime, @libre.graph.tags, or any property of a facet as facet.property, like audio.artist or photo.cameraModel; " +
	"a date field like lastModifiedDateTime or photo.takenDateTime takes ranges"

// withExamples is a refused query's error with the report's examples of the fields it uses.
func withExamples(err error, q string) error {
	var b strings.Builder

	b.WriteString(err.Error())
	b.WriteString(". Queries of these fields that work:")

	for _, c := range kql.Examples(q, maxExamples) {
		b.WriteString("\n" + c.Line())
	}

	fmt.Fprintf(&b, "\nMore in %s.", language.URI)

	return errors.New(b.String())
}

// moment is a time as a date or RFC 3339; the zero time for none.
func moment(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}

	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t, nil
	}

	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is no date like 2026-01-31 and no time like 2026-01-31T12:00:00Z", s)
	}

	return t, nil
}

func readGuide(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: language.URI, MIMEType: language.MIMEType, Text: kql.Guide()}}}, nil
}
