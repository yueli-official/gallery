package annotationimport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yueli-official/foundation/go/identifier"
	"github.com/yueli-official/gallery/api/internal/annotations"
	"github.com/yueli-official/gallery/api/internal/gallery"
)

func TestVerifyPublicRequiresCurrentImageAndPreview(t *testing.T) {
	entry := Entry{ID: identifier.MustNew().String(), AssetID: identifier.MustNew().String(), PublicID: "DemoXYZ1", UpdatedAt: "2026-01-01 01:02:03", Width: 640, Height: 480, Preview: digest([]byte("fixture"))}
	a := Archive{Digest: "test", Vocabulary: &annotations.Vocabulary{Version: "v"}, Entries: []Entry{entry}}
	extra := gallery.PublicID(identifier.MustNew().String())
	for _, tc := range []struct {
		mode, want string
		reject     bool
	}{
		{"ok", "new", false}, {"changed", "public_changed", false}, {"missing", "not_public", false},
		{"digest", "preview_changed", false}, {"offsite", "", true}, {"redirect", "", true}, {"repeated", "", true},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/gallery/images":
					src := "/sample"
					if tc.mode == "offsite" {
						src = "https://untrusted.invalid/preview"
					}
					pic := publicImage{ID: gallery.PublicID(entry.ID), AssetID: gallery.PublicID(entry.AssetID), PublicID: entry.PublicID, Width: 640, Height: 480, UpdatedAt: entry.UpdatedAt}
					pic.Delivery.Renditions = map[string]string{"masonry-sm": src}
					if tc.mode == "changed" {
						pic.Width++
					}
					items := []publicImage{{ID: extra}}
					if tc.mode != "missing" {
						items = append(items, pic)
					}
					if tc.mode == "repeated" {
						items = append(items, pic)
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "total": len(items)})
				case "/sample":
					if tc.mode == "redirect" {
						http.Redirect(w, r, "/redirected", http.StatusFound)
						return
					}
					if tc.mode == "digest" {
						_, _ = w.Write([]byte("different"))
						return
					}
					_, _ = w.Write([]byte("fixture"))
				default:
					t.Error("unexpected request")
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			report := a.report()
			report.Items = append(report.Items, Item{ID: entry.ID, Result: "new"})
			local := strings.Replace(srv.URL, "127.0.0.1", "gallery.local.test", 1)
			err := a.VerifyPublic(context.Background(), PublicSource{Gallery: local, Asset: local, Loopback: true}, &report)
			if tc.reject {
				if err == nil || !report.VerifiedAt.IsZero() {
					t.Fatal("unsafe or incomplete public source accepted")
				}
				return
			}
			if err != nil || report.Additional != 1 || report.VerifiedAt.IsZero() || report.Items[0].Result != tc.want {
				t.Fatalf("got %+v, %v", report, err)
			}
		})
	}
}

func TestPublicOrigin(t *testing.T) {
	for _, value := range []string{"http://example.test", "https://example.test/path", "https://user@example.test", "https://example.test?data=1", "https://example.test#test", "file:///tmp/abc", "//example.test"} {
		if _, err := origin(value, false); err == nil {
			t.Errorf("accepted %s", value)
		}
	}
	for _, value := range []string{"https://example.test/", "http://127.0.0.1:4000", "http://[::1]:8000"} {
		if got, err := origin(value, false); err != nil || got != strings.TrimSuffix(value, "/") {
			t.Errorf("unexpected origin %s", value)
		}
	}
}
