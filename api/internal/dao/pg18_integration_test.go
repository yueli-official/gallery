package dao_test

import (
	"context"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"

	"github.com/yueli-official/foundation/go/classification"
)

func TestPostgreSQL18ClassificationGovernanceRoundTrip(t *testing.T) {
	fixture := newGalleryPG18Fixture(t)
	sqlDB, store := fixture.SQL, fixture.Store

	var catalogID, categoryID string
	if err := sqlDB.QueryRow(`INSERT INTO gallery_classification_catalogs (id, catalog_key) VALUES ($1::uuid, 'gallery') RETURNING id::text`,
		fixtureIdentifier("classification-catalog", 1)).Scan(&catalogID); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRow(`
INSERT INTO gallery_categories (id, catalog_id, slug, name, status, first_activated_at)
VALUES ($1::uuid, $2::uuid, 'wallpaper', '壁纸', 'active', NOW())
RETURNING id::text`, fixtureIdentifier("category", 1), catalogID).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`
INSERT INTO gallery_classification_policy_profiles (catalog_id, policy_key, schema_version, policy_revision, document)
VALUES ($1::uuid, 'gallery.image.public', 1, 1, '{"category":{},"facets":[],"tags":{"unknown":"propose"},"discovery":{"defaultSort":"editorial"}}'::jsonb)`, catalogID); err != nil {
		t.Fatal(err)
	}

	snapshot, err := store.ClassificationSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	compiled := classification.Compile(snapshot)
	if compiled.Outcome != classification.OutcomeAccepted {
		t.Fatalf("compile = %#v", compiled)
	}
	preparation := compiled.Catalog.Govern(classification.GovernRequest{
		PolicyKey: "gallery.image.public",
		Command: classification.GovernCommand{
			Operation: classification.GovernSetStatus,
			Kind:      classification.GovernCategory,
			ID:        categoryID,
			Status:    classification.StatusInactive,
		},
	})
	factRequest := preparation.FactRequest()
	impacts, impactToken, err := store.ClassificationGovernanceImpacts(context.Background(), factRequest.Impacts)
	if err != nil {
		t.Fatal(err)
	}
	result := preparation.Complete(classification.GovernFacts{
		CatalogRevision: factRequest.CatalogRevision,
		RequestToken:    factRequest.RequestToken,
		FreshnessToken:  impactToken,
		Impacts:         impacts,
	})
	if result.Outcome != classification.OutcomePlanned {
		t.Fatalf("governance result = %#v", result)
	}

	connection := fixture.Handle.GetConfig()
	endpoint := url.URL{
		Scheme: "postgres", Host: net.JoinHostPort(connection.Host, connection.Port),
		User: url.UserPassword(connection.User, connection.Pass), Path: "/" + connection.Name, RawQuery: "sslmode=disable",
	}
	listener := pq.NewListener(endpoint.String(), 100*time.Millisecond, time.Second, nil)
	defer listener.Close()
	if err := listener.Listen("classification_catalog_changed"); err != nil {
		t.Fatal(err)
	}
	revision, err := store.ExecuteClassificationGovernance(context.Background(), "integration-test", factRequest, result.Plan)
	if err != nil {
		t.Fatal(err)
	}
	if revision != 2 {
		t.Fatalf("revision = %d, want 2", revision)
	}
	select {
	case notification := <-listener.Notify:
		if notification == nil || strings.TrimSpace(notification.Extra) != "gallery:2" {
			t.Fatalf("notification = %#v", notification)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for classification revision notification")
	}
	var status string
	if err := sqlDB.QueryRow(`SELECT status FROM gallery_categories WHERE id = $1::uuid`, categoryID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "inactive" {
		t.Fatalf("category status = %q", status)
	}
	var outboxCount int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM gallery_classification_outbox WHERE revision = 2`).Scan(&outboxCount); err != nil {
		t.Fatal(err)
	}
	if outboxCount != 1 {
		t.Fatalf("outbox count = %d", outboxCount)
	}
}
