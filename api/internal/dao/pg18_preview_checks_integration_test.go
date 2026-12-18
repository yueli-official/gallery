package dao_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yueli-official/foundation/go/identifier"
	"github.com/yueli-official/foundation/go/problem"
	"github.com/yueli-official/gallery/api/internal/gallery"
	"github.com/yueli-official/gallery/api/internal/model"
)

type previewFeed struct {
	gallery.AssetReferencePort
	items map[string]model.PreviewStatus
	err   error
	calls int
}

func (p *previewFeed) PreviewStatuses(_ context.Context, ids []string) (map[string]model.PreviewStatus, error) {
	p.calls++
	return p.items, p.err
}

func TestPostgreSQL18SubmissionPreviewChecks(t *testing.T) {
	f := newGalleryPG18Fixture(t)
	ctx := t.Context()
	if _, err := f.SQL.Exec(`INSERT INTO gallery_classification_catalogs(id,catalog_key) VALUES ('01990000-0000-7000-8000-000000000001','gallery')`); err != nil {
		t.Fatal(err)
	}
	subject := model.Subject{Kind: "user", ID: "preview-test"}
	submit := func(title, review string) *model.Submission {
		t.Helper()
		input := model.SubmissionInput{AssetID: identifier.MustNew().String(), Title: title, AltText: title}
		input.Classification.CatalogRevision = 1
		item, err := f.Store.CreateSubmission(ctx, subject, input, review, 20)
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	slow, fast := submit("slow", "not_required"), submit("fast", "pending")
	withdraw, missing := submit("withdraw", "pending"), submit("missing", "pending")
	status := func(item *model.Submission, state, outcome, code string) {
		t.Helper()
		var gotState, gotOutcome, gotCode string
		var ready bool
		if err := f.SQL.QueryRow("SELECT processing_state,outcome,failure_code,public_rendition_ready FROM gallery_submissions WHERE id=$1", item.ID).Scan(&gotState, &gotOutcome, &gotCode, &ready); err != nil {
			t.Fatal(err)
		}
		if gotState != state || gotOutcome != outcome || gotCode != code || ready != (state == "ready") {
			t.Fatalf("%s: state %q outcome %q code %q ready %v", item.Title, gotState, gotOutcome, gotCode, ready)
		}
	}
	due := func() {
		t.Helper()
		if _, err := f.SQL.Exec("UPDATE gallery_submissions SET preview_check_at=now()"); err != nil {
			t.Fatal(err)
		}
	}
	overview := func(pending, failed int) {
		t.Helper()
		got, err := f.Store.AdminOverview(ctx, 7)
		if err != nil {
			t.Fatal(err)
		}
		if got.PendingSubmissions != pending || got.FailedProcessing != failed {
			t.Fatalf("overview pending/failed %d/%d, want %d/%d", got.PendingSubmissions, got.FailedProcessing, pending, failed)
		}
	}
	approve := func(item *model.Submission, want bool) {
		t.Helper()
		result, err := f.Store.ReviewSubmission(ctx, "reviewer", item.ID, model.SubmissionReviewInput{Decision: "approve"})
		if err != nil || (result != nil && result.ImageID != "") != want {
			t.Fatalf("approval %s: %+v %v", item.Title, result, err)
		}
	}
	ready := model.PreviewStatus{State: model.PreviewReady, Facts: model.SubmissionAssetFacts{Width: 500, Height: 250, Mime: "image/webp", ContentHash: strings.Repeat("ab", 32)}}
	feed := &previewFeed{items: map[string]model.PreviewStatus{
		slow.AssetID: {State: model.PreviewProcessing}, fast.AssetID: ready, withdraw.AssetID: {State: model.PreviewProcessing},
		missing.AssetID: {State: model.PreviewUnavailable},
	}}
	service := gallery.New(f.Store)
	service.SetAssetReferencePort(feed)
	process := func(want int) {
		t.Helper()
		if n, err := service.ProcessQueuedSubmissions(ctx, 32); err != nil || n != want {
			t.Fatalf("processed %d, want %d: %v", n, want, err)
		}
	}
	process(4)
	process(0)
	if feed.calls != 1 {
		t.Fatal("expected one batched status lookup, no tight polling")
	}
	status(slow, "processing", "pending", "")
	status(fast, "ready", "pending", "")
	status(missing, "failed", "failed", "asset_processing_failed")
	overview(1, 1)
	approve(slow, false)
	due()
	old, err := f.Store.ClaimSubmissionProcessing(ctx, 32)
	if err != nil || len(old) != 2 {
		t.Fatalf("lease: %v %v", old, err)
	}
	if _, err := f.Store.WithdrawSubmission(ctx, subject, withdraw.ID); err != nil {
		t.Fatal(err)
	}
	// Simulate a process restart, then an unreachable provider.
	due()
	feed.err = errors.New("offline")
	if _, err := service.ProcessQueuedSubmissions(ctx, 32); err == nil {
		t.Fatal("expected network error")
	}
	feed.err = nil
	process(0)
	status(slow, "processing", "pending", "")
	due()
	feed.items[slow.AssetID] = model.PreviewStatus{State: model.PreviewFailed}
	process(1)
	for _, stale := range old {
		if err := f.Store.ApplySubmissionPreview(ctx, stale, ready); err != nil {
			t.Fatal(err)
		}
	}
	status(withdraw, "processing", "withdrawn", "")
	status(slow, "failed", "pending", "preview_generation_failed")
	overview(1, 2)
	approve(slow, false)
	process(0)
	due()
	feed.items[slow.AssetID] = model.PreviewStatus{State: model.PreviewProcessing}
	process(1)
	status(slow, "processing", "pending", "")
	due()
	feed.items[slow.AssetID] = ready
	process(1)
	status(slow, "ready", "pending", "")
	// The account-level exemption cannot strand content of unknown safety.
	overview(2, 1)
	approve(slow, true)
	process(0)

	blocked := submit("blocked", "not_required")
	if _, err := f.SQL.Exec("UPDATE gallery_submissions SET safety_state='blocked' WHERE id=$1", blocked.ID); err != nil {
		t.Fatal(err)
	}
	feed.items[blocked.AssetID] = ready
	process(1)
	var safety, review string
	if err := f.SQL.QueryRow("SELECT safety_state,review_state FROM gallery_submissions WHERE id=$1", blocked.ID).Scan(&safety, &review); err != nil {
		t.Fatal(err)
	}
	if safety != "blocked" || review != "not_required" {
		t.Fatalf("preview changed a safety decision: %s/%s", safety, review)
	}
	approve(blocked, false)
}

func TestPostgreSQL18SubmissionConflictsPreserveUnsavedFiles(t *testing.T) {
	f := newGalleryPG18Fixture(t)
	ctx := t.Context()
	if _, err := f.SQL.Exec(`INSERT INTO gallery_classification_catalogs(id,catalog_key) VALUES ('01990000-0000-7000-8000-000000000001','gallery')`); err != nil {
		t.Fatal(err)
	}
	subject := model.Subject{Kind: "user", ID: "submission-conflict"}
	input := model.SubmissionInput{AssetID: identifier.MustNew().String(), Title: "sample", AltText: "sample"}
	conflict := func(resource string) {
		t.Helper()
		_, err := f.Store.CreateSubmission(ctx, subject, input, "pending", 20)
		p, ok, resolveErr := problem.FromError(err, strings.Repeat("1", 32))
		if !ok || resolveErr != nil || p.Code != "gallery.conflict" || p.Params["resource"] != resource {
			t.Fatalf("expected conflict for %s, got %s %v (%v, %v)", resource, p.Code, p.Params, err, resolveErr)
		}
	}
	conflict("classification_revision")
	input.Classification.CatalogRevision = 1
	proposal := model.TagProposalInput{LookupKey: "example", DisplayValue: "Example"}
	input.Classification.TagProposals = []model.TagProposalInput{proposal, proposal}
	conflict("submission_fields")
	input.Classification.TagProposals = nil
	if _, err := f.Store.CreateSubmission(ctx, subject, input, "pending", 20); err != nil {
		t.Fatal(err)
	}
	conflict("submission")
}
