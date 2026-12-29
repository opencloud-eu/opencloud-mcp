package opencloudtest

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// maxAggregations and maxDepth are OpenCloud's limits of a request; a metric adds no level.
const (
	maxAggregations = 16
	maxDepth        = 3
)

// aggregation is a LibreGraph aggregationOption as the fake reads it.
type aggregation struct {
	Field  string `json:"field"`
	Size   int    `json:"size"`
	Metric *struct {
		Kind string `json:"kind"`
	} `json:"@libre.graph.metricDefinition"`
	Buckets *struct {
		SortBy     string            `json:"sortBy"`
		Descending bool              `json:"isDescending"`
		Ranges     []json.RawMessage `json:"ranges"`
	} `json:"bucketDefinition"`
	Sub []aggregation `json:"@libre.graph.subAggregations"`
}

// the kinds of a field: a metric takes a number, buckets by value anything but a date
const (
	fieldText = iota
	fieldNumber
	fieldDate
)

// facets are the facets' properties OpenCloud aggregates and orders by.
var facets = map[string]int{
	"audio.album":             fieldText,
	"audio.albumArtist":       fieldText,
	"audio.artist":            fieldText,
	"audio.composers":         fieldText,
	"audio.copyright":         fieldText,
	"audio.genre":             fieldText,
	"audio.hasDrm":            fieldText,
	"audio.isVariableBitrate": fieldText,
	"audio.title":             fieldText,
	"photo.cameraMake":        fieldText,
	"photo.cameraModel":       fieldText,

	"audio.bitrate":             fieldNumber,
	"audio.disc":                fieldNumber,
	"audio.discCount":           fieldNumber,
	"audio.duration":            fieldNumber,
	"audio.track":               fieldNumber,
	"audio.trackCount":          fieldNumber,
	"audio.year":                fieldNumber,
	"photo.exposureDenominator": fieldNumber,
	"photo.exposureNumerator":   fieldNumber,
	"photo.fNumber":             fieldNumber,
	"photo.focalLength":         fieldNumber,
	"photo.iso":                 fieldNumber,
	"photo.orientation":         fieldNumber,
	"image.height":              fieldNumber,
	"image.width":               fieldNumber,
	"location.altitude":         fieldNumber,
	"location.latitude":         fieldNumber,
	"location.longitude":        fieldNumber,

	"photo.takenDateTime": fieldDate,
}

// fieldKind is what a field spelled like the property of a hit holds, false for one OpenCloud does not know.
func fieldKind(field string) (int, bool) {
	switch field {
	case keyName, keyMIMEType, "@libre.graph.tags":
		return fieldText, true
	case keySize:
		return fieldNumber, true
	case "lastModifiedDateTime":
		return fieldDate, true
	}

	k, ok := facets[field]

	return k, ok
}

// shape is how many aggregations there are on all levels, and how deep their buckets nest.
func shape(aggs []aggregation) (count, depth int) {
	for _, a := range aggs {
		n, d := shape(a.Sub)
		if a.Metric == nil {
			d++
		}

		count += 1 + n
		depth = max(depth, d)
	}

	return count, depth
}

// refused is why Graph refuses the aggregations, empty when it takes them.
func refused(aggs []aggregation) string {
	for _, a := range aggs {
		k, ok := fieldKind(a.Field)

		switch {
		case !ok:
			return fmt.Sprintf("unknown aggregation field %q", a.Field)
		case a.Metric != nil && k != fieldNumber:
			return fmt.Sprintf("metric aggregation needs a numeric field, %q is none", a.Field)
		case a.Metric != nil && len(a.Sub) > 0:
			return fmt.Sprintf("metric aggregation on %q has no buckets to nest sub-aggregations in", a.Field)
		case a.Metric == nil && k == fieldDate && (a.Buckets == nil || len(a.Buckets.Ranges) == 0):
			return fmt.Sprintf("terms aggregation is not supported on date field %q; use bucketDefinition.ranges", a.Field)
		}

		if why := refused(a.Sub); why != "" {
			return why
		}
	}

	return ""
}

// aggregate answers the aggregations over the hits: buckets by name, type and size, and metrics of
// the size; ranges and any other field answer no buckets and no value.
func aggregate(aggs []aggregation, hits []result) []map[string]any {
	out := make([]map[string]any, 0, len(aggs))

	for _, a := range aggs {
		if a.Metric != nil {
			out = append(out, map[string]any{"field": a.Field, "@libre.graph.metric": measure(a, hits)})

			continue
		}

		within := map[string][]result{}

		for _, h := range hits {
			switch a.Field {
			case keyName:
				within[path.Base(h.path)] = append(within[path.Base(h.path)], h)
			case keyMIMEType:
				within[mimeType(h.path)] = append(within[mimeType(h.path)], h)
			case keySize:
				key := strconv.FormatInt(h.size, 10)
				within[key] = append(within[key], h)
			}
		}

		if a.Buckets != nil && len(a.Buckets.Ranges) > 0 {
			clear(within)
		}

		keys := slices.SortedFunc(maps.Keys(within), func(x, y string) int {
			switch {
			case a.Buckets == nil:
				return cmp.Or(cmp.Compare(len(within[y]), len(within[x])), strings.Compare(x, y))
			case a.Buckets.Descending:
				x, y = y, x
			}

			if a.Buckets.SortBy == "count" {
				return cmp.Or(cmp.Compare(len(within[x]), len(within[y])), strings.Compare(x, y))
			}

			return strings.Compare(x, y)
		})

		if a.Size > 0 && len(keys) > a.Size {
			keys = keys[:a.Size]
		}

		buckets := make([]map[string]any, 0, len(keys))

		for _, key := range keys {
			b := map[string]any{"key": key, "count": len(within[key])}
			if len(a.Sub) > 0 {
				b["@libre.graph.subAggregations"] = aggregate(a.Sub, within[key])
			}

			buckets = append(buckets, b)
		}

		out = append(out, map[string]any{"field": a.Field, "buckets": buckets})
	}

	return out
}

// measure is a metric of the hits' size; of any other field it has no value, as in OpenCloud when
// no hit has the field.
func measure(a aggregation, hits []result) map[string]any {
	out := map[string]any{"kind": a.Metric.Kind}
	if a.Field != keySize || len(hits) == 0 {
		return out
	}

	var sum int64

	least, most := hits[0].size, hits[0].size
	for _, h := range hits {
		sum += h.size
		least, most = min(least, h.size), max(most, h.size)
	}

	switch a.Metric.Kind {
	case "sum":
		out["value"] = sum
	case "avg":
		out["value"] = float64(sum) / float64(len(hits))
	case "min":
		out["value"] = least
	case "max":
		out["value"] = most
	}

	return out
}
