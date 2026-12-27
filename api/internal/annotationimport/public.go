package annotationimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yueli-official/gallery/api/internal/gallery"
)

// The operator sets both origins. Never send database credentials, follow a
// redirect, or fetch an arbitrary host supplied by an export or API response.
type PublicSource struct {
	Loopback bool
	Gallery  string
	Asset    string
}

type publicImage struct {
	ID, AssetID, PublicID, UpdatedAt string
	Width, Height                    int
	Delivery                         struct{ Renditions map[string]string }
}

func origin(raw string, local bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", errors.New("provide an absolute public origin without a path")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (local || net.ParseIP(u.Hostname()).IsLoopback() || u.Hostname() == "localhost")) {
		return "", errors.New("public origins require HTTPS or a local loopback address")
	}
	return u.Scheme + "://" + u.Host, nil
}

func readPublic(ctx context.Context, client *http.Client, target string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, errors.New("invalid public address")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("public request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("public request returned HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("invalid or oversized public response")
	}
	return b, nil
}

func listImages(ctx context.Context, client *http.Client, site string) (map[string]publicImage, error) {
	images := make(map[string]publicImage)
	total := -1
	for page := 1; ; page++ {
		data, err := readPublic(ctx, client, fmt.Sprintf("%s/api/v1/gallery/images?size=60&page=%d", site, page), 8<<20)
		if err != nil {
			return nil, fmt.Errorf("list page %d: %w", page, err)
		}
		var result struct {
			Items []publicImage
			Total *int
		}
		if json.Unmarshal(data, &result) != nil || result.Total == nil || *result.Total < 0 || (page > 1 && *result.Total != total) {
			return nil, errors.New("public catalog changed or returned an invalid count")
		}
		total = *result.Total
		for _, image := range result.Items {
			id, err := gallery.DatabaseID(image.ID)
			if _, seen := images[id]; err != nil || seen {
				return nil, errors.New("invalid or repeated image in public catalog")
			}
			images[id] = image
		}
		if len(images) == total {
			return images, nil
		}
		if len(result.Items) == 0 || len(images) > total {
			return nil, errors.New("public catalog changed while paging")
		}
	}
}

// VerifyPublic is used both when previewing and immediately before a CLI
// import. A failed request interrupts the run, a content mismatch skips only
// that image. No preview bytes or signed URLs are written to the report.
func (a *Archive) VerifyPublic(ctx context.Context, source PublicSource, report *Report) error {
	if report == nil || report.Batch != a.Digest || report.Vocabulary != a.Vocabulary.Version || len(report.Items) != len(a.Entries) {
		return errors.New("matching preview required")
	}
	site, err := origin(source.Gallery, source.Loopback)
	if err != nil {
		return err
	}
	asset, err := origin(source.Asset, source.Loopback)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if source.Loopback {
		// Development virtual hosts remain distinct for routing. Pin every
		// connection to this computer without consulting DNS or a proxy.
		client.Transport = &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			_, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
		}}
	}
	defer client.CloseIdleConnections()
	images, err := listImages(ctx, client, site)
	if err != nil {
		return err
	}
	for i, e := range a.Entries {
		item := &report.Items[i]
		if item.ID != e.ID {
			return errors.New("preview image sequence changed")
		}
		image, ok := images[e.ID]
		delete(images, e.ID)
		if item.Result != "new" && item.Result != "unchanged" {
			continue
		}
		if !ok {
			item.Result = "not_public"
			continue
		}
		current, err := gallery.DatabaseID(image.AssetID)
		if err != nil || current != e.AssetID || image.PublicID != e.PublicID || image.Width != e.Width || image.Height != e.Height || image.UpdatedAt != e.UpdatedAt {
			item.Result = "public_changed"
			continue
		}
		raw := image.Delivery.Renditions["masonry-sm"]
		if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
			raw = site + raw
		}
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || u.Fragment != "" || u.Scheme+"://"+u.Host != asset {
			return fmt.Errorf("unexpected masonry-sm origin at entry %d", i+1)
		}
		data, err := readPublic(ctx, client, raw, 16<<20)
		if err != nil {
			return fmt.Errorf("preview entry %d: %w", i+1, err)
		}
		if digest(data) != e.Preview {
			item.Result = "preview_changed"
		}
	}
	report.Additional = len(images)
	report.VerifiedAt = time.Now().UTC()
	return nil
}
