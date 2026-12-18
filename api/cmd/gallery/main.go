package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/yueli-official/gallery/api/internal/assetreferences"
	"github.com/yueli-official/notification/review"
	"os"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	foundationabuse "github.com/yueli-official/foundation/go/abuse"
	"github.com/yueli-official/foundation/go/abuse/turnstile"
	foundationauth "github.com/yueli-official/foundation/go/auth"
	"github.com/yueli-official/foundation/go/authorization"
	authorizationpostgres "github.com/yueli-official/foundation/go/authorization/postgres"
	"github.com/yueli-official/foundation/go/work"
	workpostgres "github.com/yueli-official/foundation/go/work/postgres"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"

	"github.com/yueli-official/gallery/api/internal/appconfig"
	"github.com/yueli-official/gallery/api/internal/assetclient"
	"github.com/yueli-official/gallery/api/internal/commentguard"
	"github.com/yueli-official/gallery/api/internal/dao"
	galleryservice "github.com/yueli-official/gallery/api/internal/gallery"
	"github.com/yueli-official/gallery/api/internal/galleryabuse"
	"github.com/yueli-official/gallery/api/internal/galleryauthz"
	"github.com/yueli-official/gallery/api/internal/gallerycomments"
	"github.com/yueli-official/gallery/api/internal/gallerywebhook"
	"github.com/yueli-official/gallery/api/internal/identityclient"
	"github.com/yueli-official/gallery/api/internal/imagekeys"
	"github.com/yueli-official/gallery/api/internal/runtime"
	"github.com/yueli-official/gallery/api/internal/server"
)

func main() {
	if err := runtime.EnableEnvironmentConfig(); err != nil {
		panic(err)
	}
	ctx := gctx.New()
	shutdown, err := runtime.StartTelemetry(ctx, "gallery-api")
	if err != nil {
		panic(err)
	}
	defer runtime.ShutdownTelemetry(shutdown)

	httpServer := g.Server()
	authorizationDefinition, err := authorization.Compile(galleryauthz.Definition())
	if err != nil {
		panic(err)
	}
	if runtime.OpenAPIRequested() {
		authz, err := authorization.NewMemory(authorizationDefinition, authorization.MemoryOptions{
			RootScopeID: galleryauthz.RootScopeID,
			ProtectedSubjects: []authorization.SubjectRef{{
				Kind: authorization.SubjectUser, ID: "openapi-export-admin",
			}},
			Predicates: galleryauthz.PredicateEvaluators(),
		})
		if err != nil {
			panic(err)
		}
		server.Configure(httpServer, server.Deps{
			Gallery: galleryservice.New(nil), Authorization: galleryauthz.New(authz),
			Comments: gallerycomments.New(nil, nil, nil, nil),
		})
		if handled, exportErr := runtime.ExportOpenAPIIfRequested(httpServer); handled {
			if exportErr != nil {
				panic(exportErr)
			}
			return
		}
	}

	workDB, err := runtime.OpenDefaultPostgres(ctx)
	if err != nil {
		panic(err)
	}
	defer workDB.Close()
	if err := imagekeys.Verify(ctx, workDB); err != nil {
		panic(err)
	}
	bootstrapSubs := appconfig.BootstrapAdministratorSubs(ctx)
	protected := make([]authorization.SubjectRef, 0, len(bootstrapSubs))
	for _, sub := range bootstrapSubs {
		if sub != "" {
			protected = append(protected, authorization.SubjectRef{
				Kind: authorization.SubjectUser, ID: sub,
			})
		}
	}
	authz, err := authorizationpostgres.New(ctx, authorizationDefinition, authorizationpostgres.Options{
		DB: workDB, InstanceKey: "gallery:" + appconfig.SiteSlug(ctx),
		Memory: authorization.MemoryOptions{
			RootScopeID:       galleryauthz.RootScopeID,
			ProtectedSubjects: protected,
			AllowUnclaimed:    len(protected) == 0,
			Predicates:        galleryauthz.PredicateEvaluators(),
		},
	})
	if err != nil {
		panic(err)
	}
	authorizationService := galleryauthz.New(authz)
	reviewQueue, err := review.New(workDB, authz, "gallery", "gallery:"+appconfig.SiteSlug(ctx))
	if err != nil {
		panic(err)
	}
	workCatalog, err := work.Compile(galleryservice.WorkDefinition())
	if err != nil {
		panic(err)
	}
	workAdapter, err := workpostgres.New(ctx, workCatalog, workpostgres.Options{
		DB: workDB, InstanceKey: "gallery:" + appconfig.SiteSlug(ctx),
	})
	if err != nil {
		panic(err)
	}
	store := dao.NewPG(g.DB(), workAdapter)
	refModule, refRunner, err := assetreferences.New(ctx, workDB)
	if err != nil {
		panic(err)
	}
	if _, err = store.WithAssetReferences(refModule, g.Cfg().MustGet(ctx, "gallery.siteUrl").String(), os.Getenv("ASSET_PUBLIC_ORIGIN")); err != nil {
		panic(err)
	}
	var webhookRuntime *runtime.WebhookRuntime
	if g.Cfg().MustGet(ctx, "gallery.webhook.enabled").Bool() {
		masterKey, err := runtime.DecodeWebhookMasterKey(
			g.Cfg().MustGet(ctx, "gallery.webhook.masterKey").String(),
		)
		if err != nil {
			panic(err)
		}
		webhookWorkerID := "gallery-webhook-worker"
		if hostname, hostErr := os.Hostname(); hostErr == nil && hostname != "" {
			webhookWorkerID += ":" + hostname
		}
		webhookRuntime, err = runtime.NewWebhook(ctx, runtime.WebhookOptions{
			DB: workDB, InstanceKey: "gallery:" + appconfig.SiteSlug(ctx) + ":webhook",
			Definition: gallerywebhook.Definition(appconfig.SiteSlug(ctx)),
			MasterKey:  masterKey, WorkerID: webhookWorkerID,
			OnError: func(runErr error) {
				g.Log().Warning(ctx, "gallery webhook runner error", "error", runErr)
			},
		})
		if err != nil {
			panic(err)
		}
		store.SetWebhook(webhookRuntime.Hooks)
	}
	service := galleryservice.New(store)
	var (
		abuseChallenge *foundationabuse.ChallengeDefinition
		abuseVerifiers map[foundationabuse.ChallengeKind]foundationabuse.ChallengeVerifier
	)
	if secret := g.Cfg().MustGet(ctx, "gallery.abuse.turnstile.secret").String(); secret != "" {
		hostnames := g.Cfg().MustGet(ctx, "gallery.abuse.turnstile.hostnames").Strings()
		if len(hostnames) == 0 {
			panic("gallery.abuse.turnstile.hostnames is required when Turnstile is enabled")
		}
		challengeVerifier, err := turnstile.New(turnstile.Options{
			Secret:   secret,
			Endpoint: g.Cfg().MustGet(ctx, "gallery.abuse.turnstile.endpoint").String(),
		})
		if err != nil {
			panic(err)
		}
		abuseChallenge = &foundationabuse.ChallengeDefinition{
			Kind: "turnstile", ExpectedAction: "gallery-submission",
			AllowedHosts: hostnames,
		}
		abuseVerifiers = map[foundationabuse.ChallengeKind]foundationabuse.ChallengeVerifier{
			"turnstile": challengeVerifier,
		}
	}
	abuseCatalog := foundationabuse.MustCompile(galleryabuse.Definition(galleryabuse.Policy{
		Challenge: abuseChallenge,
	}))
	abuseModule, err := foundationabuse.NewPostgres(ctx, abuseCatalog, foundationabuse.PostgresOptions{
		DB: workDB, InstanceKey: "gallery:" + appconfig.SiteSlug(ctx),
		Verifiers: abuseVerifiers,
	})
	if err != nil {
		panic(err)
	}
	if err := service.SetAbuse(abuseModule); err != nil {
		panic(err)
	}
	abuseActions, err := galleryabuse.Bind(abuseModule)
	if err != nil {
		panic(err)
	}
	commentProfiles := identityclient.NewComments(
		appconfig.IdentityBaseURL(ctx),
		runtime.TelemetryHTTPClient(nil),
	)
	center, err := gallerycomments.NewCenter(os.Getenv("YUELI_COMMENTS_BASE"), os.Getenv("YUELI_COMMENTS_SITE_TOKEN"), runtime.TelemetryHTTPClient(nil))
	if err != nil {
		g.Log().Error(ctx, "gallery comments unavailable", "error", err)
	}
	comments := gallerycomments.New(store, center, commentProfiles, commentguard.New(abuseActions))
	assetCfg := appconfig.LoadAssetClient(ctx)
	assetPort, err := assetclient.NewHTTP(assetclient.Config{
		BaseURL: assetCfg.BaseURL, TokenURL: assetCfg.TokenURL, ClientID: assetCfg.ClientID,
		ClientSecret: assetCfg.ClientSecret, Scope: assetCfg.Scope, SiteKey: appconfig.AssetNamespace(ctx),
		HTTPClient: runtime.TelemetryHTTPClient(nil),
	})
	if err != nil {
		panic(fmt.Sprintf("gallery asset client: %v", err))
	}
	service.SetAssetReferencePort(assetPort)
	deliveryMode := g.Cfg().MustGet(ctx, "gallery.asset.deliveryMode", "public").String()
	switch deliveryMode {
	case "public":
	case "signed":
		service.SetMediaAuthorizationPort(assetPort)
	default:
		panic("gallery.asset.deliveryMode must be public or signed")
	}
	workerID := "gallery-worker"
	if hostname, err := os.Hostname(); err == nil && hostname != "" {
		workerID += ":" + hostname
	}
	runner, err := work.NewRunner(workCatalog, workAdapter, map[work.Kind]work.Handler{
		galleryservice.ClassificationRefreshKind: service.ClassificationRefreshHandler(),
	}, work.RunnerOptions{
		WorkerID: workerID, PollInterval: time.Second,
		OnError: func(err error) {
			g.Log().Warning(ctx, "gallery work runner error", "error", err)
		},
	})
	if err != nil {
		panic(err)
	}
	jwks := appconfig.LoadJWKS(ctx)
	verifier, err := runtime.NewRemoteVerifier(runtime.RemoteVerifierConfig{
		JWKSURL: jwks.URL, Issuer: jwks.Issuer, Audience: jwks.Audience,
		AllowLoopbackHTTP: jwks.AllowLoopbackHTTP,
	})
	if err != nil {
		panic(err)
	}
	personalToken := appconfig.LoadPersonalToken(ctx)
	var personalVerifier *foundationauth.PersonalTokenVerifier
	if personalToken.SiteID != "" {
		if personalToken.VerifyURL == "" {
			panic("gallery.personalToken.verifyUrl is required when Gallery PAT is enabled")
		}
		personalVerifier, err = foundationauth.NewPersonalTokenVerifier(
			personalToken.VerifyURL,
			personalToken.SiteID,
			nil,
			foundationauth.PersonalTransportOptions{AllowHTTP: personalToken.AllowHTTP},
		)
		if err != nil {
			panic(err)
		}
	}
	server.Configure(httpServer, server.Deps{ReviewQueue: reviewQueue,
		AssetReferences: refModule,
		Gallery:         service, Verifier: verifier, PersonalVerifier: personalVerifier,
		PersonalSite: personalToken.SiteID, Authorization: authorizationService, Comments: comments,
	})

	workerCtx, stopWorkers := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer workers.Wait()
	defer stopWorkers()
	if reviewQueue != nil {
		workers.Go(func() { reviewQueue.Run(workerCtx) })
	}
	if webhookRuntime != nil {
		workers.Go(func() {
			if runErr := webhookRuntime.Runner.Run(workerCtx); runErr != nil && !errors.Is(runErr, context.Canceled) {
				g.Log().Error(ctx, "gallery webhook runner stopped", "error", runErr)
			}
		})
	}
	workers.Go(func() {
		if err := refRunner.Run(workerCtx); err != nil && !errors.Is(err, context.Canceled) {
			g.Log().Error(ctx, "asset reference worker stopped:", err)
		}
	})
	workers.Go(func() { runSubmissionProcessor(workerCtx, service) })
	workers.Go(func() {
		if err := runner.Run(workerCtx); err != nil && !errors.Is(err, context.Canceled) {
			g.Log().Error(ctx, "gallery work runner stopped", "error", err)
		}
	})
	g.Log().Info(ctx, "gallery service starting")
	httpServer.Run()
}

func runSubmissionProcessor(ctx context.Context, service *galleryservice.Service) {
	const batchSize = 32
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		processed, err := service.ProcessQueuedSubmissions(ctx, batchSize)
		if err != nil && ctx.Err() == nil {
			g.Log().Warning(ctx, "gallery submission processing batch failed", "error", err)
		}
		if err == nil && processed >= batchSize {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
