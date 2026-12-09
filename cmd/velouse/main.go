// Command velouse collects VélôToulouse station data and serves statistics.
//
//	velouse collect      poll the GBFS feed every minute (single DB writer)
//	velouse serve        HTTP API + site (read-only DB)
//	velouse backup       write a consistent copy of the database
//	velouse compact      build day series of complete days now (normally nightly)
//	velouse import-maxhalford  import the historical archive (Parquet)
//	velouse rebuild      regenerate live day series from the raw archive
//	velouse build-ride-matrix  station-to-station bike ride times from an OSRM server
//	velouse healthcheck  exit 0 if the local /healthz is OK (for Docker)
//	velouse version
package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	iofs "io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the runtime image has no zoneinfo

	"golang.org/x/crypto/bcrypt"
	_ "golang.org/x/crypto/x509roots/fallback" // the runtime image has no CA bundle
	"golang.org/x/term"

	"github.com/harzoglups/velouse/internal/adapter/gbfs"
	"github.com/harzoglups/velouse/internal/adapter/maxhalford"
	"github.com/harzoglups/velouse/internal/adapter/osrm"
	"github.com/harzoglups/velouse/internal/adapter/placesfile"
	"github.com/harzoglups/velouse/internal/adapter/rawarchive"
	"github.com/harzoglups/velouse/internal/adapter/ridefile"
	"github.com/harzoglups/velouse/internal/adapter/sqlite"
	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/httpapi"
	"github.com/harzoglups/velouse/internal/usecase/analytics"
	"github.com/harzoglups/velouse/internal/usecase/collect"
	"github.com/harzoglups/velouse/internal/usecase/compact"
	"github.com/harzoglups/velouse/internal/usecase/importer"
	"github.com/harzoglups/velouse/internal/usecase/rebuild"
	"github.com/harzoglups/velouse/internal/usecase/ride"
	"github.com/harzoglups/velouse/internal/usecase/search"
	"github.com/harzoglups/velouse/internal/usecase/stats"
	"github.com/harzoglups/velouse/internal/webui"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const timezone = "Europe/Paris"

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(log)

	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "collect":
		err = runCollect(args, log)
	case "serve":
		err = runServe(args, log)
	case "backup":
		err = runBackup(args)
	case "compact":
		err = runCompact(args, log)
	case "import-maxhalford":
		err = runImport(args, log)
	case "rebuild":
		err = runRebuild(args, log)
	case "build-ride-matrix":
		err = runBuildRideMatrix(args, log)
	case "hash-password":
		err = runHashPassword()
	case "healthcheck":
		err = runHealthcheck(args)
	case "version":
		fmt.Println(version)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		log.Error(cmd+" failed", "err", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: velouse <collect|serve|backup|compact|import-maxhalford|rebuild|build-ride-matrix|hash-password|healthcheck|version> [flags]")
}

func dbPath(dataDir string) string { return filepath.Join(dataDir, "velouse.db") }

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func runCollect(args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("collect", flag.ExitOnError)
	data := fs.String("data", "./data", "data directory")
	feed := fs.String("feed", gbfs.DefaultBaseURL, "GBFS v3 base URL")
	interval := fs.Duration("interval", time.Minute, "polling interval")
	fs.Parse(args)

	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*data, 0o755); err != nil {
		return err
	}
	store, err := sqlite.Open(dbPath(*data), false)
	if err != nil {
		return err
	}
	defer store.Close()
	archive := rawarchive.NewWriter(filepath.Join(*data, "raw"), loc)
	defer archive.Close()

	c := &collect.Collector{
		Feed:      gbfs.New(*feed, "velouse/"+version+" (+https://github.com/harzoglups/velouse)"),
		Archive:   archive,
		Store:     store,
		Compact:   &compact.Compactor{Store: store, Loc: loc, Log: log},
		Log:       log,
		Loc:       loc,
		Interval:  *interval,
		BackupDir: filepath.Join(*data, "backups"),
	}
	ctx, stop := signalContext()
	defer stop()
	return c.Run(ctx)
}

func runServe(args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	data := fs.String("data", "./data", "data directory")
	addr := fs.String("addr", ":8080", "listen address")
	tiles := fs.String("tiles", "", "map assets directory (default <data>/tiles)")
	fs.Parse(args)

	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return err
	}

	if *tiles == "" {
		*tiles = filepath.Join(*data, "tiles")
	}
	var places *search.Index
	if list, err := placesfile.Load(filepath.Join(*tiles, "places.json")); err == nil {
		places = search.NewIndex(list)
		log.Info("place index loaded", "places", places.Len())
	} else {
		log.Warn("no place index, /api/places disabled", "err", err)
	}
	var site iofs.FS
	if webui.Available() {
		site = webui.FS()
	}
	store, err := openReadOnly(dbPath(*data))
	if err != nil {
		return err
	}
	defer store.Close()

	// Anonymous audience measurement: its own database, written only here.
	aStore, err := sqlite.OpenAnalytics(filepath.Join(*data, "analytics.db"))
	if err != nil {
		return err
	}
	defer aStore.Close()
	recorder := &analytics.Recorder{Store: aStore, Loc: loc, Log: log}

	admin, err := adminFromEnv()
	if err != nil {
		return err
	}
	if admin == nil {
		log.Warn("ADMIN_USER / ADMIN_PASSWORD_HASH not set: /admin disabled")
	}

	srv := &http.Server{
		Addr: *addr,
		Handler: (&httpapi.Server{
			Status:       store,
			StationsRepo: store,
			Stats:        &stats.Service{Series: store},
			Loc:          loc,
			Log:          log,
			Version:      version,
			Site:         site,
			Places:       places,
			Rides:        &ridefile.Watcher{Path: ridePath(*data)},
			TilesDir:     *tiles,
			Analytics:    recorder,
			Admin:        admin,
			DataDir:      *data,
			DataRange:    store.DataRange,
		}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ctx, stop := signalContext()
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	flushed := make(chan struct{})
	go func() {
		recorder.Run(ctx, time.Minute)
		close(flushed)
	}()
	defer func() { <-flushed }() // last flush before exit
	log.Info("serving", "addr", *addr, "version", version)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// openReadOnly waits for the collector to create the database on first start.
func openReadOnly(path string) (*sqlite.Store, error) {
	for i := 0; ; i++ {
		if _, err := os.Stat(path); err == nil {
			return sqlite.Open(path, true)
		}
		if i == 60 {
			return nil, fmt.Errorf("database %s not found (is the collector running?)", path)
		}
		time.Sleep(time.Second)
	}
}

func runBackup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	data := fs.String("data", "./data", "data directory")
	out := fs.String("out", "", "destination file (must not exist)")
	fs.Parse(args)
	if *out == "" {
		return errors.New("-out is required")
	}
	return sqlite.BackupFile(context.Background(), dbPath(*data), *out)
}

func runHealthcheck(args []string) error {
	fs := flag.NewFlagSet("healthcheck", flag.ExitOnError)
	url := fs.String("url", "http://127.0.0.1:8080/healthz", "health endpoint")
	fs.Parse(args)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(*url)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health: HTTP %d", resp.StatusCode)
	}
	return nil
}

// openWriter opens the database for a one-off command. The collector may be
// running: SQLite serialises writers (busy timeout), transactions are short.
func openWriter(data string) (*sqlite.Store, *time.Location, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		return nil, nil, err
	}
	store, err := sqlite.Open(dbPath(data), false)
	return store, loc, err
}

func runCompact(args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("compact", flag.ExitOnError)
	data := fs.String("data", "./data", "data directory")
	fs.Parse(args)
	store, loc, err := openWriter(*data)
	if err != nil {
		return err
	}
	defer store.Close()
	n, err := (&compact.Compactor{Store: store, Loc: loc, Log: log}).Pending(context.Background(), time.Now())
	log.Info("compaction done", "days", n)
	return err
}

func runImport(args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("import-maxhalford", flag.ExitOnError)
	data := fs.String("data", "./data", "data directory")
	from := fs.String("from", "2023-08", "first month (YYYY-MM)")
	to := fs.String("to", time.Now().AddDate(0, -1, 0).Format("2006-01"), "last month (YYYY-MM)")
	base := fs.String("base", maxhalford.DefaultBaseURL, "base URL or local directory (<base>/<YYYY>/<Mon>.parquet)")
	maxGap := fs.Duration("max-median-gap", 20*time.Minute, "skip months sampled more sparsely")
	fs.Parse(args)

	first, err1 := time.Parse("2006-01", *from)
	last, err2 := time.Parse("2006-01", *to)
	if err1 != nil || err2 != nil || last.Before(first) {
		return errors.New("invalid -from/-to (YYYY-MM)")
	}
	store, loc, err := openWriter(*data)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, stop := signalContext()
	defer stop()
	im := &importer.Importer{
		Source: &maxhalford.Source{
			BaseURL:   *base,
			TempDir:   filepath.Join(*data, "tmp"),
			UserAgent: "velouse/" + version + " (+https://github.com/harzoglups/velouse)",
		},
		Store:        store,
		Loc:          loc,
		Log:          log,
		MaxMedianGap: *maxGap,
	}
	return im.Run(ctx, first, last)
}

func runRebuild(args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("rebuild", flag.ExitOnError)
	data := fs.String("data", "./data", "data directory")
	fs.Parse(args)
	store, loc, err := openWriter(*data)
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, stop := signalContext()
	defer stop()
	r := &rebuild.Rebuilder{
		Archive: rawarchive.Reader{Dir: filepath.Join(*data, "raw")},
		Parser:  gbfs.New(gbfs.DefaultBaseURL, ""),
		Store:   store,
		Loc:     loc,
		Log:     log,
	}
	n, err := r.Run(ctx, time.Now())
	log.Info("rebuild done", "days", n)
	return err
}

func ridePath(data string) string { return filepath.Join(data, "ride", "matrix.json") }

// runBuildRideMatrix asks an OSRM server (bicycle profile) for the ride time
// between every pair of stations and writes data/ride/matrix.json. The
// previous matrix is kept if anything looks wrong.
func runBuildRideMatrix(args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("build-ride-matrix", flag.ExitOnError)
	data := fs.String("data", "./data", "data directory")
	url := fs.String("osrm", "http://127.0.0.1:5000", "OSRM server URL")
	minRouted := fs.Float64("min-routed", 0.95, "minimal share of routed pairs to accept the result")
	fs.Parse(args)

	store, err := sqlite.Open(dbPath(*data), true)
	if err != nil {
		return err
	}
	stations, err := store.Stations(context.Background())
	store.Close()
	if err != nil {
		return err
	}
	if len(stations) < 2 {
		return errors.New("not enough stations")
	}
	pts := make([]osrm.Point, len(stations))
	m := &ride.Matrix{Generated: time.Now().UTC(), IDs: make([]domain.StationID, len(stations))}
	for i, s := range stations {
		pts[i] = osrm.Point{Lat: s.Lat, Lon: s.Lon}
		m.IDs[i] = s.ID
	}

	client := &osrm.Client{BaseURL: *url}
	ctx, stop := signalContext()
	defer stop()
	var table [][]*float64
	for attempt := 1; ; attempt++ { // the server may still be loading its data
		if table, err = client.Table(ctx, pts); err == nil {
			break
		}
		if attempt == 30 || ctx.Err() != nil {
			return err
		}
		log.Info("waiting for OSRM", "err", err)
		time.Sleep(5 * time.Second)
	}

	routed := 0
	m.Seconds = make([][]int32, len(table))
	for i, row := range table {
		m.Seconds[i] = make([]int32, len(row))
		for j, d := range row {
			if d == nil {
				m.Seconds[i][j] = -1
				continue
			}
			m.Seconds[i][j] = int32(*d + 0.5)
			routed++
		}
	}
	share := float64(routed) / float64(len(table)*len(table))
	if share < *minRouted {
		return fmt.Errorf("only %.1f%% of pairs routed, keeping the previous matrix", share*100)
	}
	if err := ridefile.Save(ridePath(*data), m); err != nil {
		return err
	}
	log.Info("ride matrix written", "stations", len(stations), "routed", fmt.Sprintf("%.1f%%", share*100))
	return nil
}

// adminFromEnv reads the /admin credentials: ADMIN_USER and
// ADMIN_PASSWORD_HASH (base64 bcrypt hash from `velouse hash-password`).
func adminFromEnv() (*httpapi.AdminAuth, error) {
	user, hash := os.Getenv("ADMIN_USER"), os.Getenv("ADMIN_PASSWORD_HASH")
	if user == "" || hash == "" {
		return nil, nil
	}
	h, err := httpapi.DecodeHash(hash)
	if err != nil {
		return nil, fmt.Errorf("ADMIN_PASSWORD_HASH: %w", err)
	}
	return &httpapi.AdminAuth{User: user, Hash: h}, nil
}

// runHashPassword asks for a password (hidden when typed in a terminal) and
// prints the line to put in the server's .env. The password itself is never
// stored anywhere.
func runHashPassword() error {
	read := func(prompt string) ([]byte, error) {
		fd := int(os.Stdin.Fd())
		if term.IsTerminal(fd) {
			fmt.Fprint(os.Stderr, prompt)
			b, err := term.ReadPassword(fd)
			fmt.Fprintln(os.Stderr)
			return b, err
		}
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		return []byte(strings.TrimRight(line, "\r\n")), err
	}
	pass, err := read("Mot de passe : ")
	if err != nil {
		return err
	}
	if len(pass) < 12 {
		return errors.New("12 caractères minimum")
	}
	if term.IsTerminal(int(os.Stdin.Fd())) {
		again, err := read("Confirmation : ")
		if err != nil {
			return err
		}
		if string(again) != string(pass) {
			return errors.New("les deux saisies diffèrent")
		}
	}
	hash, err := bcrypt.GenerateFromPassword(pass, 12)
	if err != nil {
		return err
	}
	fmt.Println("ADMIN_PASSWORD_HASH=" + base64.StdEncoding.EncodeToString(hash))
	return nil
}
