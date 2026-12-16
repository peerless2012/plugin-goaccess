package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Summary is the compact statistics served to the browser. It keeps the top
// items of each panel only, so large logs do not produce large responses.
type Summary struct {
	Site    string            `json:"site"`
	General General           `json:"general"`
	Panels  map[string]*Panel `json:"panels"`
}

// General holds the overall numbers of goaccess's "general" object.
type General struct {
	StartDate         string `json:"start_date"`
	EndDate           string `json:"end_date"`
	DateTime          string `json:"date_time"`
	TotalRequests     uint64 `json:"total_requests"`
	ValidRequests     uint64 `json:"valid_requests"`
	FailedRequests    uint64 `json:"failed_requests"`
	GenerationTime    uint64 `json:"generation_time"`
	UniqueVisitors    uint64 `json:"unique_visitors"`
	UniqueFiles       uint64 `json:"unique_files"`
	ExcludedHits      uint64 `json:"excluded_hits"`
	UniqueReferrers   uint64 `json:"unique_referrers"`
	UniqueNotFound    uint64 `json:"unique_not_found"`
	UniqueStaticFiles uint64 `json:"unique_static_files"`
	LogSize           uint64 `json:"log_size"`
	Bandwidth         uint64 `json:"bandwidth"`
}

// Panel is one goaccess module, such as requests or browsers.
type Panel struct {
	Total int    `json:"total"`
	Items []Item `json:"items"`
}

// Item is one row of a panel.
type Item struct {
	Data            string  `json:"data"`
	Hits            uint64  `json:"hits"`
	HitsPercent     float64 `json:"hits_percent"`
	Visitors        uint64  `json:"visitors"`
	VisitorsPercent float64 `json:"visitors_percent"`
	Bytes           uint64  `json:"bytes"`
	Method          string  `json:"method,omitempty"`
	Protocol        string  `json:"protocol,omitempty"`
	Children        []Item  `json:"children,omitempty"`
}

// panelLimits lists the panels kept and how many items of each.
var panelLimits = map[string]struct{ items, children int }{
	"visitors":        {400, 0},
	"visit_time":      {48, 0},
	"requests":        {50, 0},
	"static_requests": {50, 0},
	"not_found":       {50, 0},
	"hosts":           {50, 0},
	"os":              {20, 10},
	"browsers":        {20, 10},
	"referring_sites": {50, 0},
	"referrers":       {50, 0},
	"status_codes":    {20, 20},
}

// flexNum accepts a JSON number or a number in a string: goaccess writes
// percentages as strings such as "25.76", and versions differ.
type flexNum float64

func (n *flexNum) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" || s == `""` {
		*n = 0
		return nil
	}
	s = strings.Trim(s, `"`)
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return fmt.Errorf("not a number")
	}
	*n = flexNum(v)
	return nil
}

func (n flexNum) uint() uint64 {
	if n < 0 {
		return 0
	}
	return uint64(n)
}

type rawCount struct {
	Count   flexNum `json:"count"`
	Percent flexNum `json:"percent"`
}

// flexStr accepts a JSON string or number.
type flexStr string

func (s *flexStr) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = flexStr(v)
		return nil
	}
	if string(b) == "null" {
		*s = ""
		return nil
	}
	*s = flexStr(strings.TrimSpace(string(b)))
	return nil
}

type rawItem struct {
	Data     flexStr    `json:"data"`
	Hits     rawCount   `json:"hits"`
	Visitors rawCount   `json:"visitors"`
	Bytes    rawCount   `json:"bytes"`
	Method   string     `json:"method"`
	Protocol string     `json:"protocol"`
	Items    []rawChild `json:"items"`
}

// rawChild accepts sub items; host panels put strings here, which are skipped.
type rawChild struct{ item *rawItem }

func (c *rawChild) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '{' {
		var it rawItem
		if err := json.Unmarshal(b, &it); err != nil {
			return err
		}
		c.item = &it
	}
	return nil
}

type rawPanel struct {
	Metadata rawMetadata `json:"metadata"`
	Data     []rawItem   `json:"data"`
}

// rawMetadata reads metadata.data.unique and ignores the rest, whose shape
// differs between goaccess versions.
type rawMetadata struct{ unique int }

func (m *rawMetadata) UnmarshalJSON(b []byte) error {
	var v struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(b, &v) != nil || len(v.Data) == 0 || v.Data[0] != '{' {
		return nil
	}
	var d struct {
		Unique flexNum `json:"unique"`
	}
	if json.Unmarshal(v.Data, &d) == nil {
		m.unique = int(d.Unique)
	}
	return nil
}

// SummarizeFile reads a goaccess JSON report and keeps what the page shows.
func SummarizeFile(path string) (*Summary, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var top map[string]json.RawMessage
	if err := json.NewDecoder(f).Decode(&top); err != nil {
		return nil, err
	}
	genRaw, ok := top["general"]
	if !ok {
		return nil, errors.New("report has no general section")
	}
	sum := &Summary{Panels: map[string]*Panel{}}
	if err := json.Unmarshal(genRaw, &sum.General); err != nil {
		return nil, err
	}
	for name, lim := range panelLimits {
		raw, ok := top[name]
		if !ok {
			continue
		}
		var rp rawPanel
		if err := json.Unmarshal(raw, &rp); err != nil {
			// The error names types and fields only, never log content.
			log.Printf("goaccess: skipping panel %s: %v", name, err)
			continue
		}
		p := &Panel{Total: rp.Metadata.unique, Items: []Item{}}
		if p.Total == 0 {
			p.Total = len(rp.Data)
		}
		items := rp.Data
		if name == "visitors" {
			// goaccess sorts by hits; the chart needs dates in order.
			sort.SliceStable(items, func(i, j int) bool { return items[i].Data < items[j].Data })
			if len(items) > lim.items {
				items = items[len(items)-lim.items:]
			}
		} else if len(items) > lim.items {
			items = items[:lim.items]
		}
		for _, it := range items {
			p.Items = append(p.Items, convert(it, lim.children))
		}
		sum.Panels[name] = p
	}
	return sum, nil
}

func convert(it rawItem, children int) Item {
	out := Item{
		Data:            string(it.Data),
		Hits:            it.Hits.Count.uint(),
		HitsPercent:     float64(it.Hits.Percent),
		Visitors:        it.Visitors.Count.uint(),
		VisitorsPercent: float64(it.Visitors.Percent),
		Bytes:           it.Bytes.Count.uint(),
		Method:          it.Method,
		Protocol:        it.Protocol,
	}
	for _, c := range it.Items {
		if c.item == nil || len(out.Children) >= children {
			continue
		}
		out.Children = append(out.Children, convert(*c.item, 0))
	}
	return out
}
