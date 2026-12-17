package report

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const dayLayout = "20060102"

func dayStart(t time.Time) time.Time {
	y, m, d := t.In(time.Local).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// dayFile is the stored statistics of one day.
type dayFile struct {
	Hash      string    `json:"hash"`
	Generated time.Time `json:"generated"`
	Summary   *Summary  `json:"summary"`
}

func readDay(path string) (*dayFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var df dayFile
	if err := json.NewDecoder(f).Decode(&df); err != nil {
		return nil, err
	}
	return &df, nil
}

// listDays returns the stored days of a log directory, oldest first.
func (g *Generator) listDays(logDir string) []string {
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return nil
	}
	var days []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, suffixDay) {
			continue
		}
		day := strings.TrimSuffix(name, suffixDay)
		if _, err := time.Parse(dayLayout, day); err == nil {
			days = append(days, day)
		}
	}
	sort.Strings(days)
	return days
}

// lineDay returns the day of an nginx log line from its "[02/Jan/2006:..."
// timestamp. cache maps the date text to the day.
func lineDay(line []byte, cache map[string]string) (string, bool) {
	i := bytes.IndexByte(line, '[')
	if i < 0 || len(line) < i+12 {
		return "", false
	}
	d := line[i+1 : i+12]
	if day, ok := cache[string(d)]; ok {
		return day, day != ""
	}
	day := ""
	if t, err := time.ParseInLocation("02/Jan/2006", string(d), time.Local); err == nil {
		day = t.Format(dayLayout)
	}
	if len(cache) > 4096 {
		clear(cache)
	}
	cache[string(d)] = day
	return day, day != ""
}

// splitByDay copies the lines of every wanted day into dir/<day>.part.log and
// returns those days in order. Lines without a timestamp follow the previous
// line's day.
func splitByDay(ctx context.Context, path, dir string, want func(day string) bool) ([]string, error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()

	var (
		cur    *os.File
		w      *bufio.Writer
		curDay string
		days   = map[string]bool{}
		cache  = map[string]string{}
	)
	closeCur := func() error {
		if cur == nil {
			return nil
		}
		err := w.Flush()
		if cerr := cur.Close(); err == nil {
			err = cerr
		}
		cur, w = nil, nil
		return err
	}
	use := func(day string) error {
		if day == curDay {
			return nil
		}
		if err := closeCur(); err != nil {
			return err
		}
		curDay = day
		if day == "" {
			return nil
		}
		f, err := os.OpenFile(filepath.Join(dir, day+suffixPart), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		cur, w = f, bufio.NewWriterSize(f, 64<<10)
		days[day] = true
		return nil
	}

	r := bufio.NewReaderSize(in, 256<<10)
	fresh := true // the next chunk starts a line
	for n := 0; ; n++ {
		if n%65536 == 0 && ctx.Err() != nil {
			_ = closeCur()
			return nil, ctx.Err()
		}
		chunk, more, err := r.ReadLine()
		if err != nil {
			break
		}
		if fresh {
			if day, ok := lineDay(chunk, cache); ok {
				target := ""
				if want(day) {
					target = day
				}
				if err := use(target); err != nil {
					_ = closeCur()
					return nil, err
				}
			}
		}
		if cur != nil {
			_, _ = w.Write(chunk)
			if !more {
				_ = w.WriteByte('\n')
			}
		}
		fresh = !more
	}
	if err := closeCur(); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(days))
	for d := range days {
		out = append(out, d)
	}
	sort.Strings(out)
	return out, nil
}

// ---------- merging ----------

// mergeSummaries combines daily summaries. Unique visitors are counted per day
// by goaccess, so they add up exactly. Panel rows are merged by key and cut to
// the same limits as a single report, so counts of rows beyond a day's top
// items are approximate.
func mergeSummaries(parts []*Summary) *Summary {
	out := &Summary{Panels: map[string]*Panel{}}
	if len(parts) == 0 {
		return out
	}
	g := &out.General
	var first, last time.Time
	for _, p := range parts {
		s := p.General
		g.TotalRequests += s.TotalRequests
		g.ValidRequests += s.ValidRequests
		g.FailedRequests += s.FailedRequests
		g.GenerationTime += s.GenerationTime
		g.UniqueVisitors += s.UniqueVisitors
		g.ExcludedHits += s.ExcludedHits
		g.LogSize += s.LogSize
		g.Bandwidth += s.Bandwidth
		g.UniqueFiles = max(g.UniqueFiles, s.UniqueFiles)
		g.UniqueReferrers = max(g.UniqueReferrers, s.UniqueReferrers)
		g.UniqueNotFound = max(g.UniqueNotFound, s.UniqueNotFound)
		g.UniqueStaticFiles = max(g.UniqueStaticFiles, s.UniqueStaticFiles)
		if s.DateTime > g.DateTime {
			g.DateTime = s.DateTime
		}
		for _, d := range []string{s.StartDate, s.EndDate} {
			t, err := time.Parse("02/Jan/2006", d)
			if err != nil {
				continue
			}
			if first.IsZero() || t.Before(first) {
				first = t
			}
			if t.After(last) {
				last = t
			}
		}
	}
	if !first.IsZero() {
		g.StartDate = first.Format("02/Jan/2006")
		g.EndDate = last.Format("02/Jan/2006")
	}

	for name, lim := range panelLimits {
		out.Panels[name] = mergePanel(name, lim.items, lim.children, parts, g)
	}
	for name := range out.Panels {
		if out.Panels[name] == nil {
			delete(out.Panels, name)
		}
	}
	raise := func(dst *uint64, panel string) {
		if p := out.Panels[panel]; p != nil && uint64(p.Total) > *dst {
			*dst = uint64(p.Total)
		}
	}
	raise(&g.UniqueFiles, "requests")
	raise(&g.UniqueStaticFiles, "static_requests")
	raise(&g.UniqueNotFound, "not_found")
	raise(&g.UniqueReferrers, "referrers")
	return out
}

func itemKey(it Item) string { return it.Method + "\x00" + it.Protocol + "\x00" + it.Data }

func mergePanel(name string, limit, childLimit int, parts []*Summary, total *General) *Panel {
	var rows []Item
	index := map[string]int{}
	maxTotal := 0
	seen := false
	for _, s := range parts {
		p := s.Panels[name]
		if p == nil {
			continue
		}
		seen = true
		maxTotal = max(maxTotal, p.Total)
		for _, it := range p.Items {
			k := itemKey(it)
			i, ok := index[k]
			if !ok {
				index[k] = len(rows)
				rows = append(rows, Item{Data: it.Data, Method: it.Method, Protocol: it.Protocol})
				i = len(rows) - 1
			}
			addItem(&rows[i], it)
		}
	}
	if !seen {
		return nil
	}
	for i := range rows {
		finish(&rows[i], total, childLimit)
	}
	switch name {
	case "visitors", "visit_time":
		sort.SliceStable(rows, func(i, j int) bool { return lessData(rows[i].Data, rows[j].Data) })
	default:
		sortByHits(rows)
	}
	all := len(rows)
	if len(rows) > limit {
		if name == "visitors" {
			rows = rows[len(rows)-limit:]
		} else {
			rows = rows[:limit]
		}
	}
	if rows == nil {
		rows = []Item{}
	}
	return &Panel{Total: max(maxTotal, all), Items: rows}
}

func addItem(dst *Item, src Item) {
	dst.Hits += src.Hits
	dst.Visitors += src.Visitors
	dst.Bytes += src.Bytes
	for _, c := range src.Children {
		found := false
		for i := range dst.Children {
			if dst.Children[i].Data == c.Data {
				addItem(&dst.Children[i], c)
				found = true
				break
			}
		}
		if !found {
			dst.Children = append(dst.Children, Item{Data: c.Data, Hits: c.Hits, Visitors: c.Visitors, Bytes: c.Bytes})
		}
	}
}

func finish(it *Item, total *General, childLimit int) {
	if total.ValidRequests > 0 {
		it.HitsPercent = float64(it.Hits) * 100 / float64(total.ValidRequests)
	}
	if total.UniqueVisitors > 0 {
		it.VisitorsPercent = float64(it.Visitors) * 100 / float64(total.UniqueVisitors)
	}
	sortByHits(it.Children)
	if len(it.Children) > childLimit {
		it.Children = it.Children[:childLimit]
	}
	for i := range it.Children {
		finish(&it.Children[i], total, 0)
	}
	if len(it.Children) == 0 {
		it.Children = nil
	}
}

func sortByHits(rows []Item) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Hits != b.Hits {
			return a.Hits > b.Hits
		}
		if a.Visitors != b.Visitors {
			return a.Visitors > b.Visitors
		}
		return a.Data < b.Data
	})
}

// lessData orders numbers numerically and anything else as text.
func lessData(a, b string) bool {
	x, errA := strconv.Atoi(a)
	y, errB := strconv.Atoi(b)
	if errA == nil && errB == nil {
		return x < y
	}
	return a < b
}
