package runtime

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/yueli-official/foundation/go/diagnostics"
	goframeapi "github.com/yueli-official/foundation/go/goframe/api"
	"github.com/yueli-official/foundation/go/goframe/ratelimit"
	"github.com/yueli-official/gallery/api/internal/galleryerr"
)

const defaultRateLimitPerMinute = 600

func MustAPIMiddleware(limiter *ratelimit.Limiter) *goframeapi.Middleware {
	recorder, err := diagnostics.NewRecorder("gallery", os.Getenv("SERVICE_VERSION"), slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err != nil {
		panic(err)
	}
	options := goframeapi.Options{
		TraceHeader: traceHeader,
		RateLimited: galleryerr.DescriptorRateLimited,
		Validation:  galleryerr.DescriptorValidation,
		Internal:    galleryerr.DescriptorInternal,
		Diagnostics: recorder,
		OperationID: func(request *ghttp.Request) string {
			return request.Header.Get(diagnostics.OperationHeader)
		},
	}
	if limiter != nil {
		options.Limiter = limiter
		options.ClientKey = goframeapi.ForwardedClientIPKey
	}
	middleware, err := goframeapi.New(options)
	if err != nil {
		panic(err)
	}
	return middleware
}

func MustRateLimiterFromEnvironment() *ratelimit.Limiter {
	limit := defaultRateLimitPerMinute
	if raw := os.Getenv("GALLERY_RATE_LIMIT_PER_MINUTE"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			panic(fmt.Errorf("GALLERY_RATE_LIMIT_PER_MINUTE must be a non-negative integer"))
		}
		limit = parsed
	}
	return ratelimit.MustNew(ratelimit.Policy{Limit: limit, Window: time.Minute})
}

func TraceRouteMiddleware(request *ghttp.Request) {
	goframeapi.TraceRoute(request)
}
