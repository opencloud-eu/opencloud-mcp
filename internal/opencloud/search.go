package opencloud

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	libregraph "github.com/opencloud-eu/libre-graph-api-go"
)

// Hit is a file or folder a search found.
type Hit struct {
	// Space is the id of the hit's space as Spaces gives it, SpaceName its name.
	Space      string   `json:"space"`
	SpaceName  string   `json:"spaceName"`
	Path       string   `json:"path"`
	ID         string   `json:"id,omitempty"`
	Folder     bool     `json:"folder,omitempty"`
	Size       int64    `json:"size,omitempty"`
	MIMEType   string   `json:"mimeType,omitempty"`
	Modified   string   `json:"modified,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Favorite   bool     `json:"favorite,omitempty"`
	Score      float64  `json:"score,omitempty"`
	Highlights string   `json:"highlights,omitempty"`
	// The facets OpenCloud extracted from the file, where it has them.
	Audio    *libregraph.Audio          `json:"audio,omitempty"`
	Photo    *libregraph.Photo          `json:"photo,omitempty"`
	Image    *libregraph.Image          `json:"image,omitempty"`
	Location *libregraph.GeoCoordinates `json:"location,omitempty"`
	// Link opens it in OpenCloud's web UI.
	Link string `json:"link,omitempty"`
}

// Query is what a search asks for: the KQL, a page of the hits, their order and aggregations.
type Query struct {
	KQL string
	// From skips that many hits, Size is how many to return; 0 returns none, which serves a
	// query that is only after its aggregations.
	From, Size   int
	Sort         []Sort
	Aggregations []Aggregation
}

// Sort orders the hits by a field spelled like the property of a hit, like lastModifiedDateTime or audio.year.
type Sort struct {
	Field      string
	Descending bool
}

// Aggregation is a LibreGraph aggregationOption: the buckets of a field, the buckets of its
// ranges, or a metric over it, each with aggregations of its own below.
type Aggregation struct {
	Field        string
	Size         int
	SortBy       string
	Descending   bool
	MinimumCount int
	Ranges       []Range
	Metric       string
	Sub          []Aggregation
}

// Range is a bucket from one bound to the next, as numbers or RFC 3339 dates; an empty bound is open.
type Range struct {
	From, To string
}

// Result is what a search found: how many hits there are in all, the page asked for, and the aggregations.
type Result struct {
	Total        int64   `json:"total"`
	More         bool    `json:"more,omitempty"`
	Hits         []Hit   `json:"hits"`
	Aggregations []Facet `json:"aggregations,omitempty"`
}

// Facet is an aggregation's answer: a metric's value, or buckets, each with the facets below it.
type Facet struct {
	Field   string   `json:"field"`
	Metric  string   `json:"metric,omitempty"`
	Value   *float64 `json:"value,omitempty"`
	Buckets []Bucket `json:"buckets,omitempty"`
}

// Bucket is one key of a bucket aggregation with its count.
type Bucket struct {
	Key          string  `json:"key"`
	Count        int64   `json:"count"`
	Aggregations []Facet `json:"aggregations,omitempty"`
}

// Search asks OpenCloud's search what the query finds in the space, or in every space the user sees
// when sp is nil. It is LibreGraph's POST /v1beta1/search/query, the one the Photos app and the
// music server use, which hands the KQL to the search service with a scope term for the space, and
// answers the hits with their facets and the aggregations; a query the service refuses is ErrBadQuery,
// a request it refuses for anything else, like an aggregation's field, ErrBadSearch, an OpenCloud
// without the route, like 9.2.0, ErrNoGraphSearch.
func (c *Client) Search(ctx context.Context, sp *Space, q Query) (Result, error) {
	kql := strings.TrimSpace(q.KQL)
	if kql == "" {
		return Result{}, fail(ErrBadQuery, "the search has no query")
	}

	spaces, kql, err := c.scope(ctx, sp, kql)
	if err != nil {
		return Result{}, err
	}

	where := "every space"
	if sp != nil {
		where = "the space " + sp.Name
		kql = fmt.Sprintf("scope:%q AND (%s)", sp.ID, kql)
	}

	req := libregraph.SearchRequest{
		EntityTypes: []string{"driveItem"},
		Query:       libregraph.SearchQuery{QueryString: kql},
		Size:        new(clamp(q.Size)),
	}

	if q.From > 0 {
		req.From = new(clamp(q.From))
	}

	for _, s := range q.Sort {
		req.SortProperties = append(req.SortProperties, libregraph.SortProperty{Name: s.Field, IsDescending: new(s.Descending)})
	}

	for _, a := range q.Aggregations {
		req.Aggregations = append(req.Aggregations, option(a))
	}

	body := libregraph.SearchQueryRequest{Requests: []libregraph.SearchRequest{req}}

	answer, resp, err := c.graph.SearchApi.SearchQuery(ctx).SearchQueryRequest(body).Execute()
	if resp != nil {
		defer resp.Body.Close()
	}

	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}

		switch status {
		case http.StatusBadRequest:
			// the search service's refusal of the query starts with "error: bad request: ", Graph's own
			// of the request, like "unknown aggregation field", does not
			if why, ok := strings.CutPrefix(reason(err), "error: bad request: "); ok {
				return Result{}, fail(ErrBadQuery, "OpenCloud refused the query %s: %s", q.KQL, why)
			}

			return Result{}, fail(ErrBadSearch, "OpenCloud refused the search: %s", reason(err))
		case http.StatusNotImplemented:
			// an OpenCloud before opencloud-eu/opencloud#3298 answers "sortProperties is not supported yet"
			return Result{}, fail(ErrBadSearch, "OpenCloud refused the search: %s", reason(err))
		case http.StatusUnauthorized:
			return Result{}, c.refused()
		case http.StatusNotFound:
			// the route answers no 404 of its own, an unknown space is a scope that matches nothing
			return Result{}, fail(ErrNoGraphSearch, "this OpenCloud has no LibreGraph search, which came with 9.3.0")
		default:
			return Result{}, fmt.Errorf("searching %s: %w", where, err)
		}
	}

	var out Result

	if len(answer.Value) == 0 || len(answer.Value[0].HitsContainers) == 0 {
		out.Hits = []Hit{}

		return out, nil
	}

	container := answer.Value[0].HitsContainers[0]
	out.Total = container.GetTotal()
	out.More = container.GetMoreResultsAvailable()
	out.Aggregations = facets(container.Aggregations)
	out.Hits = make([]Hit, 0, len(container.Hits))
	web := c.Web(spaces)

	for _, h := range container.Hits {
		if hit, ok := hit(h, spaces); ok {
			hit.Link = link(web, hit.ID)
			out.Hits = append(out.Hits, hit)
		}
	}

	return out, nil
}

// scope is the spaces whose hits a search answers, the one of sp or every one that is no vault, and
// the query that leaves the vaults out, so that their hits, encrypted names, count in no limit,
// total or aggregation.
func (c *Client) scope(ctx context.Context, sp *Space, kql string) ([]Space, string, error) {
	if sp != nil {
		return []Space{*sp}, kql, sp.Readable()
	}

	all, err := c.Spaces(ctx)
	if err != nil {
		return nil, "", err
	}

	var not strings.Builder

	spaces := make([]Space, 0, len(all))

	for _, s := range all {
		if s.Vault {
			fmt.Fprintf(&not, " AND NOT rootid:%q", s.ID)
		} else {
			spaces = append(spaces, s)
		}
	}

	if not.Len() > 0 {
		kql = "(" + kql + ")" + not.String()
	}

	return spaces, kql, nil
}

// option is the aggregation as LibreGraph takes it: a metric, or buckets with their definition
// when one is asked for, and the aggregations below it.
func option(a Aggregation) libregraph.AggregationOption {
	o := libregraph.AggregationOption{Field: a.Field}

	if a.Size > 0 {
		o.Size = new(clamp(a.Size))
	}

	switch {
	case a.Metric != "":
		o.LibreGraphMetricDefinition = &libregraph.MetricDefinition{Kind: a.Metric}
	case a.SortBy != "" || a.Descending || a.MinimumCount > 0 || len(a.Ranges) > 0:
		bd := libregraph.BucketDefinition{SortBy: a.SortBy}

		// OpenCloud orders by count ascending once a definition names it; the most frequent first
		// is what it does without one
		if bd.SortBy == "" {
			bd.SortBy = "count"
			bd.IsDescending = new(true)
		} else if a.Descending {
			bd.IsDescending = new(true)
		}

		if a.MinimumCount > 0 {
			bd.MinimumCount = new(clamp(a.MinimumCount))
		}

		for _, r := range a.Ranges {
			var br libregraph.BucketAggregationRange
			if r.From != "" {
				br.From = new(r.From)
			}

			if r.To != "" {
				br.To = new(r.To)
			}

			bd.Ranges = append(bd.Ranges, br)
		}

		o.BucketDefinition = &bd
	}

	for _, s := range a.Sub {
		o.LibreGraphSubAggregations = append(o.LibreGraphSubAggregations, option(s))
	}

	return o
}

// clamp is n as the int32 LibreGraph takes, within its range; a page or bucket count never gets near it.
func clamp(n int) int32 {
	return int32(min(max(n, 0), math.MaxInt32))
}

// facets are the aggregations of an answer as Facets, buckets and metrics alike, to any depth.
func facets(in []libregraph.SearchAggregation) []Facet {
	if len(in) == 0 {
		return nil
	}

	out := make([]Facet, 0, len(in))

	for _, a := range in {
		f := Facet{Field: a.GetField()}

		if m, ok := a.GetLibreGraphMetricOk(); ok && m != nil {
			f.Metric = m.GetKind()
			if v, ok := m.GetValueOk(); ok && v != nil {
				value := *v
				f.Value = &value
			}
		}

		for _, b := range a.Buckets {
			f.Buckets = append(f.Buckets, Bucket{Key: b.GetKey(), Count: b.GetCount(), Aggregations: facets(b.LibreGraphSubAggregations)})
		}

		out = append(out, f)
	}

	return out
}

// hit is a result of the search as a Hit of one of the spaces; a result of none of them is not one.
func hit(h libregraph.SearchHit, spaces []Space) (Hit, bool) {
	r := h.Resource
	if r == nil {
		return Hit{}, false
	}

	ref := r.GetParentReference()

	var out Hit

	sp, p, ok := placed(spaces, ref.GetDriveId(), strings.TrimPrefix(path.Join(ref.GetPath(), r.GetName()), "/"), r.GetId())
	if !ok {
		return out, false
	}

	out = Hit{Space: sp.ID, SpaceName: sp.Name, Path: p}
	out.ID = r.GetId()
	out.Folder = r.Folder != nil
	out.Size = r.GetSize()
	if f := r.File; f != nil {
		out.MIMEType = f.GetMimeType()
	}

	out.Tags = r.LibreGraphTags
	out.Favorite = r.GetLibreGraphMeFollowing()
	out.Highlights = strings.TrimSpace(h.GetSummary())
	out.Score = float64(h.GetRank())
	out.Audio, out.Photo, out.Image, out.Location = r.Audio, r.Photo, r.Image, r.Location

	if t, ok := r.GetLastModifiedDateTimeOk(); ok && t != nil {
		out.Modified = t.UTC().Format(time.RFC3339)
	}

	return out, true
}

// reason is what LibreGraph says about a request it refused, the message of its OData error.
func reason(err error) string {
	var oerr *libregraph.GenericOpenAPIError
	if !errors.As(err, &oerr) {
		return err.Error()
	}

	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}

	if json.Unmarshal(oerr.Body(), &e) != nil || e.Error.Message == "" {
		return strings.TrimSpace(string(oerr.Body()))
	}

	return e.Error.Message
}

var message = regexp.MustCompile(`<s:message>([^<]*)</s:message>`)

// refusal is what OpenCloud says about a query it refused, like "the operator 'AND' is missing an
// operand".
func refusal(body io.Reader) string {
	b, err := io.ReadAll(io.LimitReader(body, 64<<10))
	if err != nil {
		return "the answer could not be read"
	}

	m := message.FindSubmatch(b)
	if m == nil {
		return "no reason given"
	}

	return strings.TrimPrefix(html.UnescapeString(string(m[1])), "error: bad request: ")
}

// multistatus is the part of a PROPFIND or search answer read here; tags without a namespace match any.
type multistatus struct {
	Responses []response `xml:"response"`
}

type response struct {
	Href     string `xml:"href"`
	Propstat []struct {
		Status string `xml:"status"`
		Prop   struct {
			FileID       string `xml:"fileid"`
			Length       string `xml:"getcontentlength"`
			Size         string `xml:"size"`
			ContentType  string `xml:"getcontenttype"`
			Modified     string `xml:"getlastmodified"`
			Tags         string `xml:"tags"`
			Favorite     string `xml:"favorite"`
			Score        string `xml:"score"`
			Highlights   string `xml:"highlights"`
			Location     string `xml:"trashbin-original-location"`
			Timestamp    string `xml:"trashbin-delete-timestamp"`
			ResourceType struct {
				Collection *struct{} `xml:"collection"`
			} `xml:"resourcetype"`
		} `xml:"prop"`
	} `xml:"propstat"`
}

// SearchDAV asks OpenCloud's search what the KQL query finds in the space, or in every space the
// user sees when sp is nil, by the WebDAV REPORT search-files the web client sends, for an
// OpenCloud without LibreGraph's search. It hands the query to the search service as it is; a
// query the service refuses is ErrBadQuery. It knows no order, no paging and no aggregations.
func (c *Client) SearchDAV(ctx context.Context, sp *Space, query string, limit int) ([]Hit, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fail(ErrBadQuery, "the search has no query")
	}

	spaces, kql, err := c.scope(ctx, sp, query)
	if err != nil {
		return nil, err
	}

	// a search below a mountpoint's id finds nothing, so every space's is held to the shared folder
	if sp != nil && sp.shared != nil {
		kql = below(*sp.shared, kql)
	}

	var body bytes.Buffer
	body.WriteString(`<?xml version="1.0" encoding="utf-8"?><oc:search-files xmlns:d="DAV:" xmlns:oc="http://owncloud.org/ns">`)
	body.WriteString(`<d:prop><oc:name/><oc:fileid/><d:getcontentlength/><oc:size/><d:resourcetype/><d:getcontenttype/>` +
		`<d:getlastmodified/><oc:tags/><oc:favorite/><oc:score/><oc:highlights/></d:prop><oc:search><oc:pattern>`)

	if err := xml.EscapeText(&body, []byte(kql)); err != nil {
		return nil, fmt.Errorf("writing the search: %w", err)
	}

	fmt.Fprintf(&body, `</oc:pattern><oc:limit>%d</oc:limit></oc:search></oc:search-files>`, limit)

	where, at := "every space", c.base+"/dav/spaces/"
	if sp != nil && sp.shared == nil {
		where, at = "the space "+sp.Name, c.spaceURL(*sp)
	}

	req, err := http.NewRequestWithContext(ctx, "REPORT", at, &body)
	if err != nil {
		return nil, fmt.Errorf("the search: %w", err)
	}

	req.Header.Set("Content-Type", "application/xml; charset=utf-8")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("searching %s: %w", where, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusMultiStatus:
	case http.StatusBadRequest:
		return nil, fail(ErrBadQuery, "OpenCloud refused the query %s: %s", query, refusal(resp.Body))
	case http.StatusUnauthorized:
		return nil, c.refused()
	case http.StatusNotFound:
		return nil, fail(ErrSpaceNotFound, "OpenCloud does not know %s", where)
	default:
		return nil, fmt.Errorf("OpenCloud's search answered %s", resp.Status)
	}

	var ms multistatus
	if err := xml.NewDecoder(io.LimitReader(resp.Body, MaxRead)).Decode(&ms); err != nil {
		return nil, fmt.Errorf("reading the search's answer: %w", err)
	}

	hits := make([]Hit, 0, len(ms.Responses))
	web := c.Web(spaces)

	for _, r := range ms.Responses {
		h, ok := davHit(r, spaces)
		if !ok {
			continue
		}

		h.Link = link(web, h.ID)
		hits = append(hits, h)
	}

	return hits, nil
}

// link opens the item of the id in the web UI at web, none without an id. The search gives no web
// URL; OpenCloud's LibreGraph makes it of the id the same way, the id's ! escaped, which JoinPath
// would leave.
func link(web, id string) string {
	if id == "" {
		return ""
	}

	return web + "/f/" + url.PathEscape(id)
}

// below is the query for what is in the shared folder alone, by its path in its owner's space, so
// that nothing else counts in the limit.
func below(f sharedFolder, kql string) string {
	// a KQL string holds no quote, the wildcard ? stands for it
	return fmt.Sprintf(`rootid:"%s" AND path:"./%s/*" AND (%s)`, f.drive, strings.ReplaceAll(f.path, `"`, "?"), kql)
}

// davHit is a result of the WebDAV search as a Hit of one of the spaces; a result of none of them is not one.
func davHit(r response, spaces []Space) (Hit, bool) {
	var h Hit

	for _, sp := range spaces {
		if p, ok := inSpace(r.Href, sp); ok {
			h = Hit{Space: sp.ID, SpaceName: sp.Name, Path: p}

			break
		}
	}

	if h.Space == "" {
		return h, false
	}

	for _, ps := range r.Propstat {
		if !strings.Contains(ps.Status, " 200 ") {
			continue
		}

		p := ps.Prop
		h.ID = strings.TrimSpace(p.FileID)
		h.Folder = p.ResourceType.Collection != nil
		h.MIMEType = strings.TrimSpace(p.ContentType)
		h.Favorite = strings.TrimSpace(p.Favorite) == "1"
		h.Highlights = strings.TrimSpace(p.Highlights)
		// a property missing from the answer leaves its field zero
		h.Size, _ = strconv.ParseInt(strings.TrimSpace(p.Length+p.Size), 10, 64)
		h.Score, _ = strconv.ParseFloat(strings.TrimSpace(p.Score), 64)

		if t, err := time.Parse(time.RFC1123, strings.TrimSpace(p.Modified)); err == nil {
			h.Modified = t.UTC().Format(time.RFC3339)
		}

		for t := range strings.SplitSeq(p.Tags, ",") {
			if t = strings.TrimSpace(t); t != "" {
				h.Tags = append(h.Tags, t)
			}
		}
	}

	return h, true
}

// inSpace is the path in the space of a result's href, /dav/spaces/<space id>/<path>, empty for the
// space itself; a result of any other space is not the space's. OpenCloud names a mountpoint
// <storage>$<space>!<share> in a href <storage>!<share>.
func inSpace(href string, sp Space) (string, bool) {
	u, err := url.Parse(href)
	if err != nil {
		return "", false
	}

	_, rest, ok := strings.Cut(u.Path, "/dav/spaces/")
	if !ok {
		return "", false
	}

	id, p, _ := strings.Cut(rest, "/")

	if sp.shared != nil {
		st, _, _ := strings.Cut(sp.ID, "$")
		_, share, _ := strings.Cut(sp.ID, "!")

		if id != st+"!"+share {
			return "", false
		}
	} else if storage(id) != storage(sp.ID) {
		return "", false
	}

	p, err = Clean(p)

	// an id with a node and no path is an item of the space, not the space
	return p, err == nil && (p != "" || sp.shared != nil || id == sp.ID)
}

// storage is a space id without the node it may name, <storage>$<space>.
func storage(id string) string {
	s, _, _ := strings.Cut(id, "!")

	return s
}
