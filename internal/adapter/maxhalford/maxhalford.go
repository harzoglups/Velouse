// Package maxhalford reads the monthly Parquet history published by
// https://github.com/MaxHalford/bike-sharing-history (MIT).
package maxhalford

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/parquet-go/parquet-go"

	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/importer"
)

// DefaultBaseURL is the public bucket holding Toulouse history.
const DefaultBaseURL = "https://storage.googleapis.com/bike-sharing-history/stations-v3/toulouse/jcdecaux"

// Source downloads (or opens) one month at a time.
type Source struct {
	BaseURL   string // http(s) URL or local directory; files are <base>/<YYYY>/<Mon>.parquet
	TempDir   string // where downloads are written (deleted after reading)
	UserAgent string
	HTTP      *http.Client
}

// row is the subset of columns we use. Older files have no scraped_at_utc
// and a null station_id.
type row struct {
	StationID *string    `parquet:"station_id,optional"`
	Name      *string    `parquet:"name,optional"`
	Bikes     *int64     `parquet:"num_bikes_available,optional"`
	Docks     *int64     `parquet:"num_docks_available,optional"`
	Status    *string    `parquet:"status,optional"`
	Scraped   *time.Time `parquet:"scraped_at_utc,optional,timestamp(microsecond)"`
	Committed *time.Time `parquet:"committed_at_utc,optional,timestamp(microsecond)"`
}

// Month implements importer.Source.
func (s *Source) Month(ctx context.Context, start time.Time) (importer.Month, error) {
	rel := fmt.Sprintf("%d/%s.parquet", start.Year(), start.Format("Jan"))
	path, cleanup, err := s.fetch(ctx, rel)
	if err != nil {
		return importer.Month{}, err
	}
	defer cleanup()
	return ReadFile(path)
}

func (s *Source) fetch(ctx context.Context, rel string) (string, func(), error) {
	noop := func() {}
	if !strings.HasPrefix(s.BaseURL, "http") {
		path := strings.TrimSuffix(s.BaseURL, "/") + "/" + rel
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return "", noop, importer.ErrMonthMissing
		}
		return path, noop, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(s.BaseURL, "/")+"/"+rel, nil)
	if err != nil {
		return "", noop, err
	}
	req.Header.Set("User-Agent", s.UserAgent)
	client := s.HTTP
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", noop, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden {
		return "", noop, importer.ErrMonthMissing
	}
	if resp.StatusCode != http.StatusOK {
		return "", noop, fmt.Errorf("GET %s: HTTP %d", rel, resp.StatusCode)
	}
	if err := os.MkdirAll(s.TempDir, 0o755); err != nil {
		return "", noop, err
	}
	f, err := os.CreateTemp(s.TempDir, "maxhalford-*.parquet")
	if err != nil {
		return "", noop, err
	}
	cleanup := func() { os.Remove(f.Name()) }
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		cleanup()
		return "", noop, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", noop, err
	}
	return f.Name(), cleanup, nil
}

var idPrefix = regexp.MustCompile(`^\s*0*(\d+)\s*-`)

// StationID returns the station identifier of a row: the station_id column,
// or the number prefix of the name ("00158 - URSS - MARAN" → "158").
func StationID(id, name *string) domain.StationID {
	if id != nil && *id != "" {
		return domain.StationID(strings.TrimLeft(*id, "0"))
	}
	if name != nil {
		if m := idPrefix.FindStringSubmatch(*name); m != nil {
			return domain.StationID(m[1])
		}
	}
	return ""
}

// ReadFile reads a monthly Parquet file.
func ReadFile(path string) (importer.Month, error) {
	f, err := os.Open(path)
	if err != nil {
		return importer.Month{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return importer.Month{}, err
	}
	pf, err := parquet.OpenFile(f, st.Size())
	if err != nil {
		return importer.Month{}, fmt.Errorf("%s: %w", path, err)
	}
	r := parquet.NewGenericReader[row](pf)
	defer r.Close()

	out := importer.Month{Samples: map[domain.StationID][]domain.Sample{}}
	polls := map[int64]bool{}
	buf := make([]row, 8192)
	for {
		n, err := r.Read(buf)
		for _, x := range buf[:n] {
			at := x.Scraped
			if at == nil {
				at = x.Committed
			}
			id := StationID(x.StationID, x.Name)
			if at == nil || id == "" || x.Bikes == nil || x.Docks == nil {
				continue
			}
			// Snapshot times are identical for all rows of one scrape;
			// truncate to the second so both time columns agree.
			t := at.Truncate(time.Second)
			polls[t.Unix()] = true
			s := domain.Status{Mech: int(*x.Bikes), Docks: int(*x.Docks), Installed: true, Connected: true}
			if x.Status == nil || strings.EqualFold(*x.Status, "OPEN") {
				s.Renting, s.Returning = true, true
			}
			out.Samples[id] = append(out.Samples[id], domain.Sample{At: t, Status: s})
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return importer.Month{}, fmt.Errorf("%s: %w", path, err)
		}
	}
	for id := range out.Samples {
		ss := out.Samples[id]
		sort.Slice(ss, func(i, j int) bool { return ss[i].At.Before(ss[j].At) })
	}
	out.Polls = make([]time.Time, 0, len(polls))
	for ts := range polls {
		out.Polls = append(out.Polls, time.Unix(ts, 0))
	}
	sort.Slice(out.Polls, func(i, j int) bool { return out.Polls[i].Before(out.Polls[j]) })
	return out, nil
}
