package dao_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/lib/pq"

	"github.com/yueli-official/asset/referencesync"
	"github.com/yueli-official/foundation/go/identifier"
	"github.com/yueli-official/gallery/api/internal/dao"
	"github.com/yueli-official/gallery/api/internal/imagekeys"
)

type galleryPG18Fixture struct {
	Handle     gdb.DB
	SQL        *sql.DB
	Store      *dao.PG
	References *referencesync.Module
}

type referenceRemote struct{}

func (referenceRemote) PrepareObject(_ context.Context, _ string, set referencesync.ObjectSet) (referencesync.ObjectSet, error) {
	set.Handoff = &referencesync.Handoff{SessionID: identifier.MustNew().String(), Ticket: identifier.MustNew().String()}
	return set, nil
}
func (referenceRemote) AbortHandoff(context.Context, referencesync.Handoff) error { return nil }
func (referenceRemote) ReplaceObject(_ context.Context, set referencesync.ObjectSet) (referencesync.ObjectResult, error) {
	return referencesync.ObjectResult{Version: set.Version, References: len(set.Assets), Applied: true}, nil
}

func galleryDatabase(t *testing.T) (gdb.DB, *sql.DB) {
	t.Helper()
	host := os.Getenv("GALLERY_PG_HOST")
	if host == "" {
		t.Skip("set GALLERY_PG_HOST/USER/PASS to run the Gallery PostgreSQL 18.4 tests")
	}
	user, pass, port := os.Getenv("GALLERY_PG_USER"), os.Getenv("GALLERY_PG_PASS"), os.Getenv("GALLERY_PG_PORT")
	if user == "" {
		user = "postgres"
	}
	if port == "" {
		port = "5432"
	}
	dsn := url.URL{
		Scheme: "postgres", Host: net.JoinHostPort(host, port), User: url.UserPassword(user, pass),
		Path: "/postgres", RawQuery: "sslmode=disable",
	}
	admin, err := sql.Open("postgres", dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := admin.Close(); err != nil {
			t.Error(err)
		}
	})
	name := "gallery_test_" + strings.ToLower(rand.Text())
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+pq.QuoteIdentifier(name)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP DATABASE "+pq.QuoteIdentifier(name)); err != nil {
			t.Error(err)
		}
	})
	db, err := gdb.New(gdb.ConfigNode{Type: "pgsql", Host: host, Port: port, User: user, Pass: pass, Name: name})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	raw, err := db.Master()
	if err != nil {
		t.Fatal(err)
	}
	var serverVersion int
	if err := raw.QueryRowContext(t.Context(), `SELECT current_setting('server_version_num')::int`).Scan(&serverVersion); err != nil {
		t.Fatal(err)
	}
	if serverVersion < 180004 {
		t.Fatalf("PostgreSQL %d is too old; Gallery requires 18.4", serverVersion)
	}
	paths, err := filepath.Glob("../../manifest/sql/migrations/*.up.sql")
	if err != nil || len(paths) == 0 {
		t.Fatalf("find Gallery migrations: %v", err)
	}
	for _, path := range paths {
		migration, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := raw.ExecContext(t.Context(), string(migration)); err != nil {
			t.Fatalf("apply migration %s: %v", filepath.Base(path), err)
		}
	}
	// The API requires public IDs to be sealed after the SQL migrations.
	if _, err := imagekeys.Backfill(t.Context(), raw); err != nil {
		t.Fatal(err)
	}
	return db, raw
}

func newGalleryPG18Fixture(t *testing.T) galleryPG18Fixture {
	t.Helper()
	databaseHandle, sqlDB := galleryDatabase(t)
	module, _, err := referencesync.NewPostgres(t.Context(), sqlDB, "gallery:asset-references", referenceRemote{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := dao.NewPG(databaseHandle).WithAssetReferences(module, "https://gallery.example.test")
	if err != nil {
		t.Fatal(err)
	}
	return galleryPG18Fixture{Handle: databaseHandle, SQL: sqlDB, Store: store, References: module}
}
