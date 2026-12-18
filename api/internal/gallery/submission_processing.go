package gallery

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yueli-official/foundation/go/abuse"
	"github.com/yueli-official/gallery/api/internal/galleryabuse"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

func (s *Service) SubmissionPolicy(ctx context.Context) (model.SubmissionPolicy, error) {
	if s.store == nil {
		return model.SubmissionPolicy{}, galleryerr.NotInitialized("store")
	}
	return s.store.SubmissionPolicy(ctx)
}

func (s *Service) AdmitSubmission(
	ctx context.Context,
	subject model.Subject,
	ip string,
	attemptID string,
	proof string,
) (abuse.Admission, error) {
	if err := normalizeSubject(&subject); err != nil {
		return abuse.Admission{}, err
	}
	action := s.abuse.Member
	if subject.Kind == "guest" {
		action = s.abuse.Guest
	}
	if action == nil {
		return abuse.Admission{Disposition: abuse.DispositionAllow}, nil
	}
	network, err := galleryabuse.NetworkPrefix(ip)
	if err != nil {
		return abuse.Admission{}, err
	}
	input := abuse.Input{
		ID: abuse.AttemptID(attemptID),
		Signals: abuse.Signals{
			Network: network,
			Actor:   subject.Kind + ":" + subject.ID,
		},
	}
	if proof = strings.TrimSpace(proof); proof != "" {
		input.Proof = &abuse.Proof{Kind: "turnstile", Token: proof}
	}
	return action.Admit(ctx, input)
}

func (s *Service) ProcessQueuedSubmissions(ctx context.Context, limit int) (int, error) {
	store, ok := s.store.(SubmissionProcessingStore)
	if !ok || s.assets == nil {
		return 0, galleryerr.NotInitialized("submission_processor")
	}
	limit = bounded(limit, 1, 32, 8)
	claimed, err := store.ClaimSubmissionProcessing(ctx, limit)
	if err != nil || len(claimed) == 0 {
		return 0, err
	}
	ids := make([]string, 0, len(claimed))
	seen := make(map[string]bool, len(claimed))
	for _, check := range claimed {
		if !seen[check.AssetID] {
			ids = append(ids, check.AssetID)
			seen[check.AssetID] = true
		}
	}
	// The claim expires even if Asset is unreachable or this process stops.
	// A network failure is not a failed submission.
	lookup, cancel := context.WithTimeout(ctx, 10*time.Second)
	statuses, err := s.assets.PreviewStatuses(lookup, ids)
	cancel()
	if err != nil {
		return 0, err
	}
	var applyErr error
	for _, check := range claimed {
		if err := store.ApplySubmissionPreview(ctx, check, statuses[check.AssetID]); err != nil {
			applyErr = errors.Join(applyErr, err)
		}
	}
	return len(claimed), applyErr
}

// ReconcilePublishedImages backfills the Asset publication reference for
// images whose public renditions are not yet ready. The cursor keeps the sweep
// bounded and successful rows leave the candidate set.
func (s *Service) ReconcilePublishedImages(ctx context.Context, pageSize int) (int, error) {
	store, ok := s.store.(PublicationReconciliationStore)
	if !ok || s.assets == nil {
		return 0, galleryerr.NotInitialized("publication_reconciler")
	}
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 100
	}
	processed := 0
	afterID := ""
	for {
		items, err := store.PublishedImageCandidates(ctx, afterID, pageSize)
		if err != nil {
			return processed, err
		}
		for _, item := range items {
			if err := store.SynchronizeImagePublication(ctx, item, s.assets); err != nil {
				return processed, err
			}
			processed++
			afterID = item.ID
		}
		if len(items) < pageSize {
			return processed, nil
		}
	}
}

func (s *Service) SubmissionPreviewURL(ctx context.Context, rawID string) (string, error) {
	id, err := DatabaseID(rawID)
	if err != nil {
		return "", galleryerr.NotFound("submission", rawID)
	}
	store, ok := s.store.(SubmissionProcessingStore)
	if !ok || s.assets == nil {
		return "", galleryerr.NotInitialized("submission_preview")
	}
	assetID, err := store.SubmissionAssetID(ctx, id)
	if err != nil {
		return "", err
	}
	if assetID == "" {
		return "", galleryerr.NotFound("submission", rawID)
	}
	facts, err := s.assets.PrepareSubmission(ctx, assetID)
	if err != nil {
		return "", err
	}
	return facts.PreviewURL, nil
}

func (s *Service) ClaimGuestSubmissions(ctx context.Context, guestSubject, userID string) (int64, error) {
	guestSubject = strings.TrimSpace(guestSubject)
	userID = strings.TrimSpace(userID)
	if guestSubject == "" || userID == "" {
		return 0, galleryerr.Forbidden()
	}
	store, ok := s.store.(GuestClaimStore)
	if !ok {
		return 0, galleryerr.NotInitialized("guest claim store")
	}
	return store.ClaimGuestSubmissions(ctx, guestSubject, userID)
}
