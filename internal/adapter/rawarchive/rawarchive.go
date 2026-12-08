// Package rawarchive stores raw feed payloads as one zstd-compressed JSON
// Lines file per local day: <dir>/YYYY/MM/DD.jsonl.zst.
//
// A day file is written as a single zstd frame flushed after every record, so
// consecutive snapshots (which are very similar) compress well. After a
// restart the file is reopened in append mode and a new frame starts;
// concatenated frames are valid zstd. If the process dies, the last frame
// may be unterminated: Read tolerates it and returns every complete record.
package rawarchive

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Record is one archived payload.
type Record struct {
	Kind      string          `json:"kind"`
	FetchedAt time.Time       `json:"fetched_at"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	Text      string          `json:"payload_text,omitempty"` // when the payload was not valid JSON
}

// Writer appends records to the day file. It is safe for concurrent use.
type Writer struct {
	dir string
	loc *time.Location

	mu   sync.Mutex
	day  string
	file *os.File
	enc  *zstd.Encoder
}

// NewWriter archives into dir, splitting files on days of loc.
func NewWriter(dir string, loc *time.Location) *Writer {
	return &Writer{dir: dir, loc: loc}
}

// Path returns the file holding records of the local day of t.
func Path(dir string, t time.Time, loc *time.Location) string {
	return filepath.Join(dir, t.In(loc).Format("2006/01/02")+".jsonl.zst")
}

// Append writes one record and flushes it to disk.
func (w *Writer) Append(kind string, at time.Time, payload []byte) error {
	rec := Record{Kind: kind, FetchedAt: at.UTC()}
	if json.Valid(payload) {
		rec.Payload = payload
	} else {
		rec.Text = string(payload)
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.open(at); err != nil {
		return err
	}
	if _, err := w.enc.Write(line); err != nil {
		return err
	}
	if err := w.enc.Flush(); err != nil {
		return err
	}
	return w.file.Sync()
}

func (w *Writer) open(at time.Time) error {
	day := at.In(w.loc).Format("2006-01-02")
	if w.enc != nil && w.day == day {
		return nil
	}
	if err := w.closeLocked(); err != nil {
		return err
	}
	path := Path(w.dir, at, w.loc)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	enc, err := zstd.NewWriter(f,
		zstd.WithEncoderLevel(zstd.SpeedBetterCompression),
		zstd.WithWindowSize(8<<20), // spans many ~150 KiB snapshots
		zstd.WithEncoderConcurrency(1),
	)
	if err != nil {
		f.Close()
		return err
	}
	w.day, w.file, w.enc = day, f, enc
	return nil
}

// Close terminates the current frame and closes the file.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closeLocked()
}

func (w *Writer) closeLocked() error {
	if w.enc == nil {
		return nil
	}
	err := errors.Join(w.enc.Close(), w.file.Close())
	w.enc, w.file, w.day = nil, nil, ""
	return err
}

// Read calls fn for every complete record of a day file. A truncated tail
// (unterminated frame or partial line) is ignored.
func Read(path string, fn func(Record) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(64<<20))
	if err != nil {
		return err
	}
	defer dec.Close()

	r := bufio.NewReaderSize(dec, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			var rec Record
			if jerr := json.Unmarshal(line, &rec); jerr != nil {
				return fmt.Errorf("%s: %w", path, jerr)
			}
			if ferr := fn(rec); ferr != nil {
				return ferr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			// Unterminated frame after a crash: keep what was read.
			if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, zstd.ErrMagicMismatch) {
				return nil
			}
			return fmt.Errorf("%s: %w", path, err)
		}
	}
}

// Days lists the local days present in dir (YYYY-MM-DD), sorted.
func Days(dir string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*", "*", "*.jsonl.zst"))
	if err != nil {
		return nil, err
	}
	days := make([]string, 0, len(files))
	for _, f := range files {
		rel, err := filepath.Rel(dir, f)
		if err != nil {
			return nil, err
		}
		d := strings.TrimSuffix(filepath.ToSlash(rel), ".jsonl.zst") // YYYY/MM/DD
		days = append(days, strings.ReplaceAll(d, "/", "-"))
	}
	sort.Strings(days)
	return days, nil
}

// DayPath returns the file of a local day (YYYY-MM-DD).
func DayPath(dir, day string) string {
	return filepath.Join(dir, strings.ReplaceAll(day, "-", string(filepath.Separator))+".jsonl.zst")
}

// Reader reads an archive directory day by day.
type Reader struct{ Dir string }

// Days lists the archived local days.
func (r Reader) Days() ([]string, error) { return Days(r.Dir) }

// Read calls fn for every record of a local day.
func (r Reader) Read(day string, fn func(kind string, at time.Time, payload []byte) error) error {
	return Read(DayPath(r.Dir, day), func(rec Record) error {
		p := []byte(rec.Payload)
		if p == nil {
			p = []byte(rec.Text)
		}
		return fn(rec.Kind, rec.FetchedAt, p)
	})
}
