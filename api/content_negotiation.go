package api

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/forgego/forge/api/parsers"
	"github.com/forgego/forge/api/renderers"
)

// ContentNegotiator handles content negotiation
type ContentNegotiator struct {
	Renderers []renderers.Renderer
	Parsers   []parsers.Parser
}

// NewContentNegotiator creates a new content negotiator
func NewContentNegotiator(renderers []renderers.Renderer, parsers []parsers.Parser) *ContentNegotiator {
	return &ContentNegotiator{
		Renderers: renderers,
		Parsers:   parsers,
	}
}

type acceptRange struct {
	mediaType   string
	q           float64
	specificity int
	order       int
}

// SelectRenderer selects a renderer based on the ?format= query parameter or Accept header.
// Returns nil if no configured renderer matches.
func (cn *ContentNegotiator) SelectRenderer(r *http.Request) renderers.Renderer {
	if len(cn.Renderers) == 0 {
		return nil
	}
	if r == nil {
		return cn.Renderers[0]
	}

	if r.URL != nil {
		if format := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("format"))); format != "" {
			for _, renderer := range cn.Renderers {
				if strings.EqualFold(renderer.Format(), format) {
					return renderer
				}
			}
			return nil
		}
	}

	accept := strings.TrimSpace(r.Header.Get("Accept"))
	if accept == "" {
		return cn.Renderers[0]
	}

	ranges := parseAcceptRanges(accept)
	for _, rng := range ranges {
		if rng.mediaType == "*/*" {
			return cn.Renderers[0]
		}
		if strings.HasSuffix(rng.mediaType, "/*") {
			prefix := strings.TrimSuffix(rng.mediaType, "*")
			for _, renderer := range cn.Renderers {
				mt := normalizeMediaType(renderer.MediaType())
				if strings.HasPrefix(mt, prefix) {
					return renderer
				}
			}
			continue
		}
		for _, renderer := range cn.Renderers {
			if normalizeMediaType(renderer.MediaType()) == rng.mediaType {
				return renderer
			}
		}
	}

	return nil
}

// SelectParser selects a parser based on the Content-Type header.
// Empty Content-Type defaults to the JSON parser (or the first configured parser).
// Returns nil if Content-Type is present and no configured parser matches.
func (cn *ContentNegotiator) SelectParser(r *http.Request) parsers.Parser {
	if len(cn.Parsers) == 0 {
		return nil
	}

	contentType := ""
	if r != nil {
		contentType = strings.TrimSpace(r.Header.Get("Content-Type"))
	}
	if contentType == "" {
		for _, parser := range cn.Parsers {
			if strings.EqualFold(normalizeMediaType(parser.MediaType()), "application/json") {
				return parser
			}
		}
		return cn.Parsers[0]
	}

	mediaType := normalizeMediaType(contentType)
	for _, parser := range cn.Parsers {
		if normalizeMediaType(parser.MediaType()) == mediaType {
			return parser
		}
	}

	return nil
}

func normalizeMediaType(ct string) string {
	base, _, _ := strings.Cut(ct, ";")
	return strings.ToLower(strings.TrimSpace(base))
}

func parseAcceptRanges(accept string) []acceptRange {
	parts := strings.Split(accept, ",")
	ranges := make([]acceptRange, 0, len(parts))
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		segments := strings.Split(part, ";")
		mt := strings.ToLower(strings.TrimSpace(segments[0]))
		if mt == "" {
			continue
		}
		q := 1.0
		valid := true
		for _, param := range segments[1:] {
			k, v, ok := strings.Cut(param, "=")
			if !ok {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(k), "q") {
				parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
				if err != nil || parsed < 0 || parsed > 1 {
					valid = false
					break
				}
				q = parsed
			}
		}
		if !valid || q <= 0 {
			continue
		}
		spec := 2
		if mt == "*/*" {
			spec = 0
		} else if strings.HasSuffix(mt, "/*") {
			spec = 1
		}
		ranges = append(ranges, acceptRange{
			mediaType:   mt,
			q:           q,
			specificity: spec,
			order:       i,
		})
	}
	sort.SliceStable(ranges, func(i, j int) bool {
		if ranges[i].q != ranges[j].q {
			return ranges[i].q > ranges[j].q
		}
		if ranges[i].specificity != ranges[j].specificity {
			return ranges[i].specificity > ranges[j].specificity
		}
		return ranges[i].order < ranges[j].order
	})
	return ranges
}
