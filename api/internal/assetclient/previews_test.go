package assetclient

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yueli-official/gallery/api/internal/model"
)

func previewClient(t *testing.T, handler http.HandlerFunc) (*HTTP, *atomic.Int32) {
	t.Helper()
	tokens := &atomic.Int32{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /oauth2/token", func(w http.ResponseWriter, _ *http.Request) {
		tokens.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"service-token","token_type":"Bearer","expires_in":600}`))
	})
	mux.HandleFunc("POST /api/v1/assets/preview-status", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer service-token" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("missing service authorization or JSON content type")
		}
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client, err := NewHTTP(Config{BaseURL: server.URL, TokenURL: server.URL + "/oauth2/token", ClientID: "gallery-asset-svc", ClientSecret: "secret", SiteKey: "gallery", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	return client, tokens
}

func TestPreviewBatchIsolatesUnusableImagesAndNeverSigns(t *testing.T) {
	ids := []string{"slow", "ready", "failed", "missing", "broken"}
	sha := strings.Repeat("AB", 32)
	client, tokens := previewClient(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []string `json:"assetIds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !slices.Equal(req.IDs, ids) {
			t.Errorf("unexpected batch %v: %v", req.IDs, err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []previewItem{
			{AssetID: "broken", State: "ready", Mime: "image/webp", Width: 1, Height: 2, ContentHash: strings.Repeat("Z", 64)},
			{AssetID: "failed", State: "failed"},
			{AssetID: "ready", State: "ready", Mime: "image/webp", Width: 320, Height: 180, ContentHash: sha},
			{AssetID: "slow", State: "processing", ContentHash: sha},
		}})
	})
	for range 2 {
		got, err := client.PreviewStatuses(t.Context(), ids)
		if err != nil || len(got) != len(ids) {
			t.Fatalf("lookup: %v, %v", got, err)
		}
		want := model.SubmissionAssetFacts{ContentHash: strings.ToLower(sha), Mime: "image/webp", Width: 320, Height: 180}
		if got["ready"].State != model.PreviewReady || got["ready"].Facts != want {
			t.Fatalf("ready image: %+v", got["ready"])
		}
		for id, state := range map[string]string{"slow": model.PreviewProcessing, "failed": model.PreviewFailed, "broken": model.PreviewUnavailable, "missing": model.PreviewUnavailable} {
			if got[id].State != state || got[id].Facts != (model.SubmissionAssetFacts{}) {
				t.Fatalf("unready %s: %+v", id, got[id])
			}
		}
	}
	if tokens.Load() != 1 {
		t.Fatalf("expected token reuse, requests = %d", tokens.Load())
	}
}

func TestPreviewBatchRejectsAmbiguousResponses(t *testing.T) {
	for _, test := range []struct {
		name, body string
		code       int
	}{
		{"unavailable", `{"items":[]}`, 503},
		{"invalid", `{`, 200},
		{"missing collection", `{}`, 200},
		{"unexpected ID", `{"items":[{"assetId":"other","state":"ready"}]}`, 200},
		{"duplicate ID", `{"items":[{"assetId":"a","state":"failed"},{"assetId":"a","state":"processing"}]}`, 200},
		{"unknown state", `{"items":[{"assetId":"a","state":"other"}]}`, 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, _ := previewClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.code)
				_, _ = w.Write([]byte(test.body))
			})
			if got, err := client.PreviewStatuses(t.Context(), []string{"a"}); err == nil || got != nil {
				t.Fatalf("bad response treated as a permanent decision: %+v, %v", got, err)
			}
		})
	}
}
