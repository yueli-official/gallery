// Command annotations inspects and imports the reviewed Gallery export.
// The default mode reads only the local ZIP. Mutating modes require a
// preallocated report, an explicit operator, and a matching archive.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	_ "github.com/lib/pq"
	"github.com/yueli-official/gallery/api/internal/annotationimport"
)

type options struct {
	action, file, sha, preview, operator, out string
	public                                    annotationimport.PublicSource
}

func main() {
	var o options
	flag.StringVar(&o.action, "action", "inspect", "inspect, preview, apply, withdraw")
	flag.StringVar(&o.file, "file", "", "reviewed ZIP")
	flag.StringVar(&o.sha, "sha256", "", "approved SHA-256 of the ZIP")
	flag.StringVar(&o.preview, "preview", "", "report produced by preview")
	flag.StringVar(&o.out, "out", "", "new private report file")
	flag.StringVar(&o.operator, "operator", "", "operator ID for the audit record")
	flag.StringVar(&o.public.Gallery, "gallery-origin", "", "public gallery origin for checking image versions")
	flag.StringVar(&o.public.Asset, "asset-origin", "", "allowed origin of public masonry-sm previews")
	flag.BoolVar(&o.public.Loopback, "loopback", false, "connect only to 127.0.0.1 for local Gallery and Asset virtual hosts")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, o, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func readReport(path string) (annotationimport.Report, error) {
	var report annotationimport.Report
	f, err := os.Open(path)
	if err != nil {
		return report, errors.New("cannot read preview file")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 32<<20+1))
	if err != nil || len(raw) > 32<<20 || json.Unmarshal(raw, &report) != nil || report.VerifiedAt.IsZero() {
		return report, errors.New("expected a complete, verified preview file")
	}
	return report, nil
}

func run(ctx context.Context, o options, w io.Writer) error {
	switch o.action {
	case "inspect", "preview", "apply", "withdraw":
	default:
		return errors.New("unknown action")
	}
	o.operator = strings.TrimSpace(o.operator)
	if (o.action == "apply" || o.action == "withdraw") && o.operator == "" {
		return errors.New("an operator is required for changes")
	}
	if o.action == "apply" && o.preview == "" {
		return errors.New("apply requires a verified preview report")
	}
	if o.action != "inspect" && o.out == "" {
		return errors.New("a new report file is required")
	}
	if o.file == "" || o.sha == "" {
		return errors.New("file and sha256 are required")
	}
	a, err := annotationimport.Read(o.file, o.sha)
	if err != nil {
		return fmt.Errorf("invalid archive: %w", err)
	}
	if o.action == "inspect" {
		review := 0
		for _, e := range a.Entries {
			if e.Review {
				review++
			}
		}
		_, err = fmt.Fprintf(w, "images=%d subjects=%d terms=%d used=%d direct=%d inferred=%d review=%d\n",
			len(a.Entries), a.Subjects, len(a.Vocabulary.Terms), a.Used, a.Direct, a.Inferred, review)
		return err
	}
	var result annotationimport.Report
	if o.action == "apply" {
		result, err = readReport(o.preview)
		if err != nil {
			return err
		}
	}
	dsn := os.Getenv("GALLERY_DATABASE_URL")
	if dsn == "" {
		return errors.New("GALLERY_DATABASE_URL is required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer db.Close()
	if db.PingContext(ctx) != nil {
		return errors.New("cannot connect to Gallery database")
	}
	out, err := os.OpenFile(o.out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("cannot create a new private report file")
	}
	defer out.Close()
	if o.action == "preview" {
		result, err = a.Preview(ctx, db)
		if err != nil {
			return fmt.Errorf("database preview: %w", err)
		}
	}
	if o.action != "withdraw" {
		if err = a.VerifyPublic(ctx, o.public, &result); err != nil {
			return err
		}
	}
	switch o.action {
	case "apply":
		result, err = a.Apply(ctx, db, result, o.operator)
	case "withdraw":
		result, err = a.Withdraw(ctx, db, o.operator)
	}
	if writeErr := json.NewEncoder(out).Encode(result); writeErr != nil || out.Sync() != nil {
		return errors.New("could not persist report, verify database state before retrying")
	}
	if err != nil {
		return fmt.Errorf("incomplete operation, check the report before retrying: %w", err)
	}
	_, err = fmt.Fprintf(w, "%s %v additional=%d\n", o.action, result.Totals(), result.Additional)
	return err
}
