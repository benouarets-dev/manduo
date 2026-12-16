// Command manduo startet die API oder führt Migrationen aus.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/alerts"
	"github.com/benouarets-dev/manduo/api/internal/assistant"
	"github.com/benouarets-dev/manduo/api/internal/automations"
	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/blobs"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/config"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/httpapi"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/jobs"
	"github.com/benouarets-dev/manduo/api/internal/manduomcp"
	"github.com/benouarets-dev/manduo/api/internal/mcpoauth"
	"github.com/benouarets-dev/manduo/api/internal/opngw"
	"github.com/benouarets-dev/manduo/api/internal/outlook"
	"github.com/benouarets-dev/manduo/api/internal/printing"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
	"github.com/benouarets-dev/manduo/api/internal/stalwart"
	"github.com/benouarets-dev/manduo/api/internal/syncer"
	"github.com/benouarets-dev/manduo/api/internal/telemetry"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch {
	case len(os.Args) == 2 && os.Args[1] == "serve":
		err = serve(ctx)
	case len(os.Args) == 2 && os.Args[1] == "mcp":
		err = manduomcp.Stdio(ctx, os.Getenv("MANDUO_MCP_URL"), os.Getenv("MANDUO_MCP_API_KEY"), os.Getenv("MANDUO_MCP_TENANT"))
	case len(os.Args) == 2 && os.Args[1] == "worker":
		err = worker(ctx)
	case len(os.Args) == 2 && os.Args[1] == "migrate":
		err = database.Migrate(ctx, os.Getenv("MANDUO_OWNER_DATABASE_URL"))
	case len(os.Args) == 4 && os.Args[1] == "link-organization":
		err = linkOrganization(ctx, os.Args[2], os.Args[3])
	case len(os.Args) == 4 && os.Args[1] == "create-tenant":
		err = createTenant(ctx, os.Args[2], os.Args[3])
	case len(os.Args) == 5 && os.Args[1] == "add-owner":
		err = addOwner(ctx, os.Args[2], os.Args[3], os.Args[4])
	case len(os.Args) == 4 && os.Args[1] == "export-tenant":
		err = exportTenant(ctx, os.Args[2], os.Args[3])
	case len(os.Args) == 3 && os.Args[1] == "import-tenant":
		err = importTenant(ctx, os.Args[2])
	case len(os.Args) == 4 && os.Args[1] == "reissue-invoice":
		err = reissueInvoice(ctx, os.Args[2], os.Args[3])
	case len(os.Args) == 2 && os.Args[1] == "sync-organizations":
		err = syncOrganizations(ctx, false)
	case len(os.Args) == 3 && os.Args[1] == "sync-organizations" && os.Args[2] == "--all":
		err = syncOrganizations(ctx, true)
	default:
		var handled bool
		handled, err = runDevelopmentCommand(ctx, os.Args[1:])
		if !handled {
			err = errors.New("usage: manduo serve|mcp|worker|migrate|create-tenant <slug> <name>|add-owner <tenant-slug> <subject> <email>|sync-organizations [--all]|export-tenant <tenant-slug> <file>|import-tenant <file>|reissue-invoice <tenant-slug> <invoice-number>|link-organization <tenant-slug> <organization-uuid>" + devUsage)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// useObjectStorage richtet den Bucket ein, wenn opngw einen bereitstellt (S3_BUCKET); ohne ihn
// bleiben Dateien in PostgreSQL.
func useObjectStorage() error {
	store, err := blobs.FromEnv()
	if err != nil {
		return err
	}
	if store != nil {
		blobs.Use(store)
	}
	return nil
}

func serve(ctx context.Context) error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	box, err := secrets.New(cfg.SecretKey)
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	collab.ClamAV = cfg.ClamAV
	if err := useObjectStorage(); err != nil {
		return err
	}
	var auth identity.Authenticator
	if cfg.Auth == "opngw" {
		var gateway *identity.Opngw
		gateway, err = identity.NewOpngw(cfg.OpngwJWKS, cfg.OpngwPool, cfg.OIDCIssuer, cfg.OpngwCAFile)
		if err == nil {
			gateway.ConfigurePortalEmail(os.Getenv("OIDC_CLIENT_ID"))
		}
		auth = gateway
	} else {
		auth, err = newDevAuthenticator()
	}
	if err != nil {
		return err
	}
	mcpConfig := mcpoauth.Config{
		Origin: os.Getenv("MANDUO_MCP_ORIGIN"), ConsentOrigin: os.Getenv("MANDUO_MCP_CONSENT_ORIGIN"),
		Development: os.Getenv("MANDUO_ENV") == "development",
	}
	if err := mcpConfig.Validate(); err != nil {
		return err
	}
	handler, printGRPC := httpapi.NewWithPrintGateway(pool, auth, box, log, webhookSender(), mcpConfig)
	// Optional: Druck-Gateways per gRPC (HTTP/2) auf eigenem Port; der WebSocket läuft immer mit.
	if addr := os.Getenv("MANDUO_PRINT_GRPC_LISTEN"); addr != "" {
		lis, err := net.Listen("tcp", addr)
		if err != nil {
			return fmt.Errorf("print gateway gRPC: %w", err)
		}
		go func() {
			if err := printGRPC.Serve(lis); err != nil {
				log.Error("print gateway gRPC stopped", "err", err)
			}
		}()
		defer printGRPC.GracefulStop()
		log.Info("print gateway gRPC listening", "listen", addr)
	}
	if addr := os.Getenv("MANDUO_METRICS_LISTEN"); addr != "" {
		registry := telemetry.Registry()
		handler = telemetry.InstrumentHTTP(registry, handler)
		stop, err := telemetry.Listen(addr, registry, log)
		if err != nil {
			return fmt.Errorf("start API metrics: %w", err)
		}
		defer stop()
	}
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	log.Info("authentication configured", "mode", cfg.Auth, "listen", cfg.Listen)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

// worker braucht keine Anmeldung und prüft deshalb nicht den Entwicklungsmodus.
func worker(ctx context.Context) error {
	box, err := secrets.New(os.Getenv("MANDUO_SECRET_KEY"))
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, os.Getenv("MANDUO_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := useObjectStorage(); err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	var metrics *telemetry.Worker
	if addr := os.Getenv("MANDUO_METRICS_LISTEN"); addr != "" {
		registry := telemetry.Registry()
		metrics = telemetry.NewWorker(registry)
		registry.MustRegister(telemetry.NewWebhookBacklog(func(ctx context.Context) (int64, float64, error) {
			return webhooks.Backlog(ctx, pool)
		}))
		stop, err := telemetry.Listen(addr, registry, log)
		if err != nil {
			return fmt.Errorf("start worker metrics: %w", err)
		}
		defer stop()
	}
	s := syncer.Syncer{
		Pool:    pool,
		Box:     box,
		Log:     log,
		Metrics: metrics,
		Client:  func(token string) *sevdesk.Client { return sevdesk.New(sevdesk.BaseURL, token) },
	}
	deliveries := webhooks.Worker{Pool: pool, Box: box, Log: log, Sender: webhookSender(), Metrics: metrics}
	flowRuns := automations.Worker{Pool: pool, Log: log, Metrics: metrics,
		Service: automations.NewService(automations.NewRegistry(webhookSender()), box)}
	queue := jobs.Worker{Pool: pool, Log: log, Metrics: metrics}
	recurring := billing.RecurringWorker{Pool: pool, Log: log}
	cards := billing.CardCollectionWorker{Pool: pool, Box: box, Log: log}
	mail := stalwart.SyncWorker{Pool: pool, Box: box, Log: log}
	prints := printing.Worker{Pool: pool, Log: log}
	inboxes := outlook.InboxWorker{Pool: pool, Box: box, Log: log}
	notices := alerts.Worker{Pool: pool, Mailer: outlook.Mailer{Pool: pool, Box: box}, Log: log, WebURL: os.Getenv("MANDUO_WEB_URL")}
	mgmt, err := config.LoadOpngwManagement()
	if err != nil {
		return err
	}
	var opngwClient *opngw.Client
	if mgmt != nil {
		opngwClient, err = opngw.NewClient(mgmt.ControlURL, mgmt.TenantID, mgmt.RealmID, mgmt.Token, mgmt.CAFile)
		if err != nil {
			return err
		}
		queue.Register(opngw.JobKindSyncOrg, opngw.SyncHandler(opngwClient, mgmt.OIDCIssuer, log))
		log.Info("opngw organization sync configured", "control_url", mgmt.ControlURL, "realm_id", mgmt.RealmID.String())
	}
	ctx, cancel := context.WithCancel(ctx)
	var tasks sync.WaitGroup
	tasks.Go(func() { deliveries.Run(ctx) })
	tasks.Go(func() { queue.Run(ctx) })
	tasks.Go(func() { recurring.Run(ctx) })
	tasks.Go(func() { cards.Run(ctx) })
	tasks.Go(func() { mail.Run(ctx) })
	tasks.Go(func() { prints.Run(ctx) })
	tasks.Go(func() { inboxes.Run(ctx) })
	tasks.Go(func() { blobs.Worker{Pool: pool, Log: log}.Run(ctx) })
	tasks.Go(func() { notices.Run(ctx) })
	tasks.Go(func() { flowRuns.Run(ctx) })
	// KI-Assistent: nur mit KI-Dienst (opngw-Binding `ai`, MANDUO_AI_URL).
	if model := assistant.GatewayFromEnv(); model != nil {
		agent := assistant.Runner{Pool: pool, Log: log, Model: model, Call: httpapi.NewAssistantCaller(pool, box, log, webhookSender())}
		tasks.Go(func() { agent.Run(ctx) })
	}
	if opngwClient != nil {
		tasks.Go(func() { opngw.ReconcileLoop(ctx, opngwClient, pool, log, time.Minute) })
	}
	// Ohne MANDUO_SEVDESK_ENABLED ruht der sevDesk-Abgleich; die übrigen Worker laufen weiter.
	if httpapi.SevdeskEnabled() {
		err = s.Run(ctx)
	} else {
		log.Info("sevdesk sync disabled")
		<-ctx.Done()
	}
	cancel()
	tasks.Wait()
	return err
}

func webhookSender() *webhooks.Sender {
	return webhooks.NewSender(os.Getenv("MANDUO_ENV") == "development")
}
