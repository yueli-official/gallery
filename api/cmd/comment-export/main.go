// Command comment-export exports a private JSONL snapshot for the comment center.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	_ "github.com/lib/pq"
	"github.com/yueli-official/gallery/api/internal/commentexport"
)

func save(path string, stream func(io.Writer) (int, error)) (int, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return 0, err
	}
	n, err := stream(f)
	err = errors.Join(err, f.Close())
	if err != nil {
		return 0, errors.Join(err, os.Remove(path))
	}
	return n, nil
}

func run(ctx context.Context, dsn, path string) error {
	if dsn == "" || path == "" || path == "-" {
		return errors.New("set GALLERY_DATABASE_URL and specify -output with a new private file path")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return errors.New("cannot open Gallery database")
	}
	defer db.Close()
	n, err := save(path, func(out io.Writer) (int, error) { return commentexport.Export(ctx, db, out) })
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("output already exists")
		}
		// Never print the connection string, database error detail or a record.
		return errors.New("comment export failed; check the read-only connection, source schema and output path before retrying")
	}
	fmt.Printf("Exported %d Gallery comments.\n", n)
	return nil
}

func main() {
	path := flag.String("output", "", "new JSONL file path outside the source checkout")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Getenv("GALLERY_DATABASE_URL"), *path); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
