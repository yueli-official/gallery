package gallerycomments

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yueli-official/foundation/go/httpclient"
	"github.com/yueli-official/gallery/api/internal/gallery"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
)

// Center talks only to the private comment service. No browser headers, credentials,
// network addresses or private author fields cross this boundary.
type Center struct {
	base   string
	token  string
	client http.Client
}

func NewCenter(base, token string, client *http.Client) (*Center, error) {
	base, token = strings.TrimSpace(base), strings.TrimSpace(token)
	if base == "" && token == "" {
		return nil, nil
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || len(token) < 32 || strings.ContainsAny(token, " \t\r\n") {
		return nil, errors.New("invalid YUELI_COMMENTS_BASE or YUELI_COMMENTS_SITE_TOKEN")
	}
	c := &Center{base: strings.TrimRight(base, "/"), token: token}
	if client != nil {
		c.client = *client
	}
	c.client.Timeout = 5 * time.Second
	c.client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	return c, nil
}

// Explicit request/response schemas keep the site adapter independent from the
// Gallery public and PAT contracts.
type pageRequest struct {
	ResourceType string `json:"resourceType,omitempty"`
	ResourceID   string `json:"resourceId,omitempty"`
	Page         int    `json:"page"`
	Size         int    `json:"size"`
	SortOrder    string `json:"sortOrder"`
	Status       Status `json:"status,omitempty"`
	Keyword      string `json:"q,omitempty"`
}
type pageResponse struct {
	Closed    bool    `json:"closed"`
	Anonymous bool    `json:"anonymous"`
	Items     []entry `json:"items"`
	Total     int     `json:"total"`
	Page      int     `json:"page"`
	Size      int     `json:"size"`
}
type entry struct {
	Likes            int       `json:"likes"`
	Liked            bool      `json:"liked"`
	Own              bool      `json:"own"`
	Reported         bool      `json:"reported"`
	Site             string    `json:"site"`
	ID               string    `json:"id"`
	ResourceType     string    `json:"resourceType"`
	ResourceID       string    `json:"resourceId"`
	ResourceTitle    string    `json:"resourceTitle"`
	ParentID         string    `json:"parentId"`
	UserKey          string    `json:"userKey"`
	AuthorName       string    `json:"authorName"`
	Content          string    `json:"content"`
	Status           Status    `json:"status"`
	CreatedAt        time.Time `json:"createdAt"`
	Replies          []entry   `json:"replies"`
	ParentUserKey    string    `json:"parentUserKey"`
	ParentAuthorName string    `json:"parentAuthorName"`
	ParentContent    string    `json:"parentContent"`
}
type createRequest struct {
	ResourceType  string `json:"resourceType"`
	ResourceID    string `json:"resourceId"`
	ResourceTitle string `json:"resourceTitle"`
	ParentID      string `json:"parentId"`
	UserKey       string `json:"userKey"`
	AuthorName    string `json:"authorName"`
	Content       string `json:"content"`
	RequestID     string `json:"requestId"`
	Pending       bool   `json:"pending"`
}
type createResponse struct {
	Comment entry `json:"comment"`
	Pending bool  `json:"pending"`
}

func invalidResponse() error { return galleryerr.UpstreamFailed("comments.invalid_response") }

func canonicalID(value string) bool {
	id, err := gallery.DatabaseID(value)
	return err == nil && gallery.PublicID(id) == value
}

func (e entry) valid() bool {
	return e.Site == "gallery" && e.ResourceType == "image" && e.Likes >= 0 && canonicalID(e.ID) && canonicalID(e.ResourceID) && (e.ParentID == "" || (e.ParentID != e.ID && canonicalID(e.ParentID))) &&
		validStatus(e.Status) && !e.CreatedAt.IsZero() && e.Content != ""
}

func (e entry) comment() Comment {
	return Comment{ID: e.ID, ImageID: e.ResourceID, ParentID: e.ParentID, UserKey: e.UserKey, AuthorName: e.AuthorName, Content: e.Content, Status: e.Status, CreatedAt: e.CreatedAt, Likes: e.Likes, Liked: e.Liked, Own: e.Own, Reported: e.Reported}
}

func post[T any](ctx context.Context, c *Center, action, actor string, in any, want int) (T, error) {
	var zero T
	if c == nil {
		return zero, galleryerr.NotInitialized("comments")
	}
	body, err := json.Marshal(in)
	if err != nil {
		return zero, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/comments/"+action, bytes.NewReader(body))
	if err != nil {
		return zero, galleryerr.UpstreamFailed("comments.unavailable")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	if actor != "" {
		req.Header.Set("X-Comments-Actor", actor)
	}
	res, err := c.client.Do(req)
	if err != nil {
		return zero, galleryerr.UpstreamFailed("comments.unavailable")
	}
	defer res.Body.Close()
	value, err := httpclient.DecodeJSON[T](res, httpclient.Limits{SuccessBytes: 8 << 20})
	if err != nil {
		var remote *httpclient.RemoteError
		if !errors.As(err, &remote) {
			return zero, invalidResponse()
		}
		switch remote.Problem.Status {
		case 400:
			return zero, galleryerr.Validation("comment", "")
		case 401:
			if remote.Problem.Code == "comments.sign_in_required" {
				return zero, galleryerr.NotAuthenticated()
			}
			return zero, galleryerr.UpstreamFailed("comments.unavailable")
		case 403:
			return zero, galleryerr.Forbidden()
		case 404:
			return zero, galleryerr.NotFound("comment", "")
		case 409:
			return zero, galleryerr.Conflict("comment")
		case 429:
			return zero, galleryerr.RateLimited()
		default:
			return zero, galleryerr.UpstreamFailed("comments.unavailable")
		}
	}
	if res.StatusCode != want {
		return zero, invalidResponse()
	}
	return value, nil
}

func list(ctx context.Context, c *Center, action, actor string, req pageRequest) (pageResponse, error) {
	page, err := post[pageResponse](ctx, c, action, actor, req, http.StatusOK)
	if err != nil {
		return pageResponse{}, err
	}
	if page.Items == nil || len(page.Items) > req.Size || page.Total < len(page.Items) || page.Page != req.Page || page.Size != req.Size {
		return pageResponse{}, invalidResponse()
	}
	return page, nil
}
