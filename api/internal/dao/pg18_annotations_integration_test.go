package dao_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/yueli-official/foundation/go/identifier"
	"github.com/yueli-official/gallery/api/internal/annotationimport"
	"github.com/yueli-official/gallery/api/internal/annotations"
	"github.com/yueli-official/gallery/api/internal/bootstrap"
	"github.com/yueli-official/gallery/api/internal/gallery"
	"github.com/yueli-official/gallery/api/internal/model"
)

func TestPostgreSQL18GameAndCharacter(t *testing.T) {
	f := newGalleryPG18Fixture(t)
	ctx := t.Context()
	if err := bootstrap.Reconcile(ctx, f.SQL); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap.Reconcile(ctx, f.SQL); err != nil {
		t.Fatal(err)
	}
	_, err := f.SQL.Exec(`
INSERT INTO gallery_facet_values (id,catalog_id,facet_id,parent_id,slug,name,status,first_activated_at)
SELECT vals.id::uuid,f.catalog_id,f.id,vals.parent::uuid,vals.slug,vals.name,'active',NOW()
FROM gallery_facets f CROSS JOIN (VALUES
('01990000-0000-7000-8300-000000000001',NULL,'blue','碧蓝档案'),
('01990000-0000-7000-8300-000000000002','01990000-0000-7000-8300-000000000001','plana','普拉娜'),
('01990000-0000-7000-8300-000000000003','01990000-0000-7000-8300-000000000001','koharu','小春'),
('01990000-0000-7000-8300-000000000004',NULL,'other','另一游戏')
) vals(id,parent,slug,name) WHERE f.slug='work';
INSERT INTO gallery_images (id, public_id, asset_id, title, alt_text, width, height, processing_state, review_state, publication_state, safety_state, public_rendition_ready, published_at)
SELECT ('01990000-0000-7000-8400-00000000000'||n)::uuid,'M8x5aBB'||n,uuidv7(),'无关标题','描述',1600,900,'ready','approved',
       CASE WHEN n=5 THEN 'hidden' ELSE 'published' END,'safe',true,now() FROM generate_series(1,5) n;
INSERT INTO gallery_image_facet_assignments(image_id,facet_value_id)
SELECT ('01990000-0000-7000-8400-00000000000'||n)::uuid,('01990000-0000-7000-8300-00000000000'||v)::uuid
FROM (VALUES(1,1),(2,2),(3,3),(4,4),(5,2)) vals(n,v);`)
	if err != nil {
		t.Fatal(err)
	}
	s := gallery.New(f.Store)
	for _, tc := range []struct {
		q       string
		facets  []string
		grouped bool
		want    int
	}{
		{"普拉娜", nil, false, 1}, {"碧蓝档案", nil, false, 3}, {"", []string{"work:blue"}, true, 3},
		{"", []string{"work:blue", "work:plana"}, true, 1}, {"", []string{"work:other", "work:plana"}, true, 0},
		{"", []string{"work:blue", "work:plana"}, false, 3}, {"", []string{"work:plana", "work:koharu"}, true, 2},
	} {
		page, err := s.Images(ctx, model.ImageQuery{Search: tc.q, FacetRefs: tc.facets, Grouped: tc.grouped})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != tc.want {
			t.Fatalf("search %q facets %v (grouped=%v): want %d, got %d", tc.q, tc.facets, tc.grouped, tc.want, page.Total)
		}
		if tc.grouped && tc.want == 1 {
			for _, facet := range page.Facets {
				for _, node := range facet.Values {
					if node.Slug == "blue" && node.Count != 1 {
						t.Fatalf("game count=%d", node.Count)
					}
				}
			}
		}
	}
}

func TestPostgreSQL18AnnotationExportRoundTrip(t *testing.T) {
	if os.Getenv("GALLERY_PACKAGE") == "" {
		t.Skip("requires the local final export")
	}
	a, err := annotationimport.Read(os.Getenv("GALLERY_PACKAGE"), os.Getenv("GALLERY_PACKAGE_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	f := newGalleryPG18Fixture(t)
	ctx := t.Context()
	if err := bootstrap.Reconcile(ctx, f.SQL); err != nil {
		t.Fatal(err)
	}
	// Substitute identities in the ephemeral database. No original media, title
	// or user data is needed for the query matrix.
	tx, err := f.SQL.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := range a.Entries {
		e := &a.Entries[i]
		e.ID = identifier.MustNew().String()
		e.AssetID = identifier.MustNew().String()
		e.PublicID = fmt.Sprintf("Abcd%d", 1111+i)
		for n := 0; n < 4; n++ {
			if e.PublicID[n+4] == '0' {
				e.PublicID = e.PublicID[:n+4] + "Z" + e.PublicID[n+5:]
			}
		}
		if _, err := tx.Exec(`INSERT INTO gallery_images(id,public_id,asset_id,title,alt_text,width,height,processing_state,review_state,publication_state,safety_state,public_rendition_ready,published_at)
VALUES($1,$2,$3,'fixture','fixture',$4,$5,'ready','approved','published','safe',true,now())`, e.ID, e.PublicID, e.AssetID, e.Width, e.Height); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s := gallery.New(f.Store)
	query := func(input model.ImageQuery, want int) *model.ImagePage {
		t.Helper()
		start := time.Now()
		page, err := s.Images(ctx, input)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != want {
			t.Fatalf("got %d want %d", page.Total, want)
		}
		buf, _ := json.Marshal(page)
		t.Logf("total %d choices %d bytes %d query %v", page.Total, len(page.Features), len(buf), time.Since(start))
		return page
	}
	query(model.ImageQuery{}, len(a.Entries))
	preview, err := a.Preview(ctx, f.SQL)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Totals()["new"] != len(a.Entries) {
		t.Fatal(preview.Totals())
	}
	var count int
	if err := f.SQL.QueryRow("SELECT count(*) FROM gallery_annotation_terms").Scan(&count); err != nil || count != 0 {
		t.Fatalf("preview wrote data: %v", err)
	}
	if _, err := f.SQL.Exec("UPDATE gallery_images SET updated_at=now() WHERE id=$1", a.Entries[0].ID); err != nil {
		t.Fatal(err)
	}
	applied, err := a.Apply(ctx, f.SQL, preview, "integration-test")
	if err != nil {
		t.Fatal(err)
	}
	if applied.Totals()["version_conflict"] != 1 || applied.Totals()["imported"] != len(a.Entries)-1 {
		t.Fatal(applied.Totals())
	}
	preview, err = a.Preview(ctx, f.SQL)
	if err != nil {
		t.Fatal(err)
	}
	applied, err = a.Apply(ctx, f.SQL, preview, "integration-test")
	if err != nil {
		t.Fatal(err)
	}
	if applied.Totals()["imported"] != 1 || applied.Totals()["unchanged"] != len(a.Entries)-1 {
		t.Fatal(applied.Totals())
	}
	preview, err = a.Preview(ctx, f.SQL)
	if err != nil || preview.Totals()["unchanged"] != len(a.Entries) {
		t.Fatalf("non-idempotent batch: %v %v", err, preview.Totals())
	}
	base := query(model.ImageQuery{}, len(a.Entries))
	if len(base.Features) != a.Used {
		t.Fatalf("expected %d used terms, got %d", a.Used, len(base.Features))
	}
	byName := map[string]model.FeatureOption{}
	for _, term := range base.Features {
		byName[term.Name] = term
	}
	if a.Dataset == "gallery-2026-12-13" {
		for _, tc := range []struct {
			words     []string
			all, same bool
			want      int
		}{
			{[]string{"全身", "半身"}, false, false, 288}, {[]string{"全身", "半身"}, true, false, 0},
			{[]string{"长袖", "短袖"}, false, false, 464}, {[]string{"长袖", "短袖"}, true, false, 2},
			{[]string{"双人", "蓝发", "女仆服"}, false, false, 2}, {[]string{"双人", "蓝发", "女仆服"}, false, true, 1},
			{[]string{"双人", "白发", "手持鞋"}, false, true, 1}, {[]string{"双人", "蓝发", "手持鞋"}, false, true, 0},
		} {
			q := model.ImageQuery{MatchAll: tc.all}
			q.SamePerson = tc.same
			for _, word := range tc.words {
				term := byName[word]
				if term.Key == "" {
					t.Fatalf("missing term %s", word)
				}
				q.Include = append(q.Include, term.Key)
			}
			page := query(q, tc.want)
			if tc.same && tc.want == 1 {
				detail, err := s.Image(ctx, page.Items[0].ID, "")
				if err != nil || len(detail.Annotations) != 3 {
					t.Fatalf("missing scene or person annotations: %v", err)
				}
			}
		}
		query(model.ImageQuery{Search: "女仆装"}, byName["女仆服"].Count)
		excluded := query(model.ImageQuery{FeatureFilter: model.FeatureFilter{Exclude: []string{byName["双人"].Key}}}, 631)
		hidden := 0
		for _, term := range excluded.Features {
			if term.Key == byName["双人"].Key {
				hidden = term.Count
			}
		}
		if hidden != 46 {
			t.Fatalf("excluded candidate count: got %d want 46", hidden)
		}
	}
	checkWithdrawal(t, ctx, f, a)
}

func checkWithdrawal(t *testing.T, ctx context.Context, f galleryPG18Fixture, a *annotationimport.Archive) {
	t.Helper()
	s, err := annotations.Load(ctx, f.SQL, a.Entries[0].ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = annotations.Edit(ctx, f.SQL, "test", "manual-change", s, s.Document); err != nil {
		t.Fatal(err)
	}
	if err = annotations.Edit(ctx, f.SQL, "test", "manual-change", s, s.Document); !errors.Is(err, annotations.ErrConflict) {
		t.Fatalf("stale edit: %v", err)
	}
	r, err := a.Withdraw(ctx, f.SQL, "integration-test")
	if err != nil {
		t.Fatal(err)
	}
	if r.Totals()["preserved"] != 1 || r.Totals()["withdrawn"] != len(a.Entries)-1 {
		t.Fatal(r.Totals())
	}
	var count int
	if err = f.SQL.QueryRow("SELECT count(DISTINCT image_id) FROM gallery_annotation_links").Scan(&count); err != nil || count != 1 {
		t.Fatalf("manual changes after withdrawal: %d %v", count, err)
	}
}

func TestPostgreSQL18AnnotationEditor(t *testing.T) {
	f := newGalleryPG18Fixture(t)
	ctx := t.Context()
	if err := bootstrap.Reconcile(ctx, f.SQL); err != nil {
		t.Fatal(err)
	}
	id := identifier.MustNew().String()
	asset := identifier.MustNew().String()
	if _, err := f.SQL.Exec(`INSERT INTO gallery_images(id,public_id,asset_id,title,alt_text,width,height,processing_state,review_state,publication_state,safety_state,public_rendition_ready,published_at)
VALUES($1,'QwerTYu1',$2,'demo','demo',640,480,'ready','approved','published','safe',true,now())`, id, asset); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SQL.Exec(`INSERT INTO gallery_annotation_terms(key,name,dimension,branch,definition,person,display_group,tier,ordinal,vocabulary_version)
VALUES('ylf-0001','蓝发','外观','发色','',true,'发色',1,1,repeat('a',64)),
      ('ylf-0002','双人','构图','人数','',false,'人数',1,2,repeat('a',64))`); err != nil {
		t.Fatal(err)
	}
	s := gallery.New(f.Store)
	key := gallery.PublicID(id)
	read := func() *model.AnnotationEditor {
		t.Helper()
		editor, err := s.AnnotationEditor(ctx, []string{key})
		if err != nil || len(editor.Items) != 1 || len(editor.Terms) != 2 {
			t.Fatalf("read: %v", err)
		}
		item := editor.Items[0]
		if item.ImageID != key || item.AssetID != gallery.PublicID(asset) || item.Document.Scene == nil || item.Document.Subjects == nil || editor.Terms[0].Aliases == nil {
			t.Fatal("missing fields in editor payload")
		}
		return editor
	}
	start := read()
	if start.Items[0].Revision != 0 || start.Items[0].Status != "unmarked" {
		t.Fatal("unexpected initial state")
	}
	apply := func(revision int64, doc annotations.Document) (bool, error) {
		r, err := s.EditAnnotations(ctx, "tester", model.AnnotationInput{Version: start.Version, Items: []model.AnnotationEdit{{ImageID: key, AssetID: gallery.PublicID(asset), Revision: revision, Document: &doc}}})
		if err != nil {
			return false, err
		}
		if len(r) != 1 || r[0].ImageID != key {
			return false, errors.New("missing item result")
		}
		return r[0].Success, r[0].Cause
	}
	doc := annotations.Document{Scene: []string{"ylf-0002"}, Subjects: []annotations.Subject{{Slot: 1, Position: "左", Observed: []string{"ylf-0001"}}}}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			ok, err := apply(0, doc)
			if !ok && err == nil {
				err = errors.New("empty failure")
			}
			results <- err
		}()
	}
	if a, b := <-results, <-results; (a == nil) == (b == nil) {
		t.Fatalf("expected one write and one conflict: %v %v", a, b)
	}
	now := read().Items[0]
	if now.Status != "edited" || now.Revision != 1 || len(now.Document.Subjects) != 1 {
		t.Fatalf("missing edit: %v", now)
	}
	if ok, err := apply(1, annotations.Document{Scene: []string{}, Subjects: []annotations.Subject{{Slot: 1, Position: "左", Observed: []string{"ylf-0002"}}}}); ok || err == nil {
		t.Fatal("scene assigned to subject")
	}
	for _, incomplete := range []annotations.Document{{}, {Scene: []string{}}, {Subjects: []annotations.Subject{}}} {
		if ok, err := apply(1, incomplete); ok || err == nil {
			t.Fatal("incomplete payload cleared annotations")
		}
	}
	if ok, err := apply(1, annotations.Document{Scene: []string{}, Subjects: []annotations.Subject{}}); !ok || err != nil {
		t.Fatalf("clear: %v", err)
	}
	now = read().Items[0]
	if now.Status != "unmarked" || now.Revision != 2 || len(now.Document.Subjects) != 0 {
		t.Fatal("clear not persisted")
	}
	if ok, err := apply(2, doc); !ok || err != nil {
		t.Fatal(err)
	}
	old := asset
	asset = identifier.MustNew().String()
	if _, err := f.SQL.Exec("UPDATE gallery_images SET asset_id=$2::uuid WHERE id=$1::uuid", id, asset); err != nil {
		t.Fatal(err)
	}
	now = read().Items[0]
	if now.Status != "unmarked" || len(now.Document.Scene) > 0 || len(now.Document.Subjects) > 0 {
		t.Fatal("a replacement asset inherited observations")
	}
	if err := annotations.Edit(ctx, f.SQL, "tester", "stale", annotations.State{ImageID: id, AssetID: old, Revision: 3, Version: start.Version}, doc); !errors.Is(err, annotations.ErrConflict) {
		t.Fatalf("stale asset: %v", err)
	}
	if ok, err := apply(now.Revision, doc); !ok || err != nil {
		t.Fatalf("mark new asset: %v", err)
	}
}
