package assetclient

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	foundationhttpclient "github.com/yueli-official/foundation/go/httpclient"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
	"github.com/yueli-official/gallery/api/internal/model"
)

type previewItem struct {
	AssetID     string `json:"assetId"`
	State       string `json:"state"`
	ContentHash string `json:"contentHash"`
	Mime        string `json:"mime"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

func imageFacts(hash, mime string, width, height int) (model.SubmissionAssetFacts, bool) {
	if len(hash) != 64 || !strings.HasPrefix(mime, "image/") || width <= 0 || height <= 0 {
		return model.SubmissionAssetFacts{}, false
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return model.SubmissionAssetFacts{}, false
	}
	return model.SubmissionAssetFacts{ContentHash: strings.ToLower(hash), Mime: mime, Width: width, Height: height}, true
}

// PreviewStatuses reads only the readiness projection. Requesting a signed
// thumbnail is reserved for someone actually looking at a private submission.
func (c *HTTP) PreviewStatuses(ctx context.Context, ids []string) (map[string]model.PreviewStatus, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, galleryerr.UpstreamFailed("asset.token_unavailable")
	}
	body, err := json.Marshal(map[string][]string{"assetIds": ids})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/assets/preview-status", bytes.NewReader(body))
	if err != nil {
		return nil, galleryerr.UpstreamFailed("asset.unreachable")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(req)
	if err != nil {
		return nil, galleryerr.UpstreamFailed("asset.unreachable")
	}
	defer response.Body.Close()
	data, err := foundationhttpclient.DecodeJSON[struct {
		Items []previewItem `json:"items"`
	}](response, foundationhttpclient.Limits{})
	if err != nil {
		return nil, galleryerr.UpstreamFailed(remoteCode(err))
	}
	if data.Items == nil {
		return nil, galleryerr.UpstreamFailed("asset.invalid_media_facts")
	}
	requested := make(map[string]bool, len(ids))
	for _, id := range ids {
		requested[id] = true
	}
	statuses := make(map[string]model.PreviewStatus, len(ids))
	for _, item := range data.Items {
		if !requested[item.AssetID] {
			return nil, galleryerr.UpstreamFailed("asset.invalid_media_facts")
		}
		delete(requested, item.AssetID)
		status := model.PreviewStatus{State: item.State}
		switch item.State {
		case model.PreviewReady:
			facts, valid := imageFacts(item.ContentHash, item.Mime, item.Width, item.Height)
			if !valid {
				// A broken master must not starve unrelated jobs in this batch.
				status.State = model.PreviewUnavailable
			} else {
				status.Facts = facts
			}
		case model.PreviewProcessing, model.PreviewFailed:
		default:
			return nil, galleryerr.UpstreamFailed("asset.invalid_media_facts")
		}
		statuses[item.AssetID] = status
	}
	for id := range requested {
		statuses[id] = model.PreviewStatus{State: model.PreviewUnavailable}
	}
	return statuses, nil
}

// ReadyImage validates immediate uses, such as classification covers and imports.
func (c *HTTP) ReadyImage(ctx context.Context, id string) (model.SubmissionAssetFacts, error) {
	items, err := c.PreviewStatuses(ctx, []string{id})
	if err != nil {
		return model.SubmissionAssetFacts{}, err
	}
	item, ok := items[id]
	if !ok || item.State != model.PreviewReady {
		return model.SubmissionAssetFacts{}, galleryerr.UpstreamFailed("asset.preview.not_ready")
	}
	return item.Facts, nil
}
