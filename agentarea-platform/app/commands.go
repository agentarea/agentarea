package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	kblob "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	kevents "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/gateway/storage"
	sandboxservice "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/profiles/cluster/events"
)

// command is an operator subcommand: it runs once and exits, and takes arguments.
type command struct {
	name    string
	summary string
	run     func(b *Build, ctx context.Context, args []string) error
}

func commands() []command {
	return []command{
		{name: "init-buckets", summary: "create the storage buckets and their browser CORS allowlist", run: (*Build).runInitBuckets},
		{name: "reconcile", summary: "make the platform registries what the manifest says and sync them: reconcile [--registries-config json] [--config-file path] [--source url]... [--force] [--workspace-registries]",
			run: (*Build).runReconcile},
		{name: "declare", summary: "reconcile the operator's resources from manifests once, without a cluster: declare -f <file|dir>... [--secrets-dir dir] [--namespace ns]",
			run: (*Build).runDeclare},
		{name: "dlq-replay", summary: "move dead letters back to the stream each came from: dlq-replay <dlq> [--start id] [--end id]",
			run: (*Build).runDLQReplay},
		{name: "check-migrations", summary: "report each migration set's applied and latest version; fail when one is behind",
			run: (*Build).runCheckMigrations},
		{name: "status", summary: "print the listen address, database and Temporal connection as configured",
			run: (*Build).runStatus},
		{name: "validate", summary: "load the configuration, reach the database and report whether migrations are at head",
			run: (*Build).runValidate},
		{name: "skills", summary: "skill package maintenance: skills <move-bodies-to-packages|move-own-copies-to-packages|delete-moved-own-copies|repin-catalog-installs|refresh-stub-installs> [--dry-run] [--min-age-hours n]",
			run: (*Build).runSkills},
		{name: "task-files", summary: "task file maintenance: task-files move-manifests-to-files [--dry-run]",
			run: (*Build).runTaskFiles},
		{name: "mcp-storage", summary: "MCP app storage maintenance: mcp-storage import-objects",
			run: (*Build).runMCPStorage},
		{name: "kratos-jwks", summary: "create the Secret with the key Kratos signs session JWTs with, once: kratos-jwks --secret name --kid id --namespace ns",
			run: (*Build).runKratosJWKS},
	}
}

// coreNames are the roles' and commands' names, which no extension may take.
func coreNames() []string {
	var out []string
	for _, r := range roles() {
		out = append(out, r.name)
	}
	for _, c := range commands() {
		out = append(out, c.name)
	}
	return out
}

// runInitBuckets is bucket_init.py: AGENTAREA_S3_BUCKETS each created (one already there is
// fine) and given AGENTAREA_S3_CORS_ORIGINS, so browsers can PUT presigned uploads.
func (b *Build) runInitBuckets(ctx context.Context, args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("%w: init-buckets takes no arguments", ErrUsage)
	}
	l := config.New(b.lookup)
	cfg := kblob.LoadConfig(l)
	buckets := l.ListEnv("AGENTAREA_S3_BUCKETS", nil)
	if len(buckets) == 0 {
		l.Fail("AGENTAREA_S3_BUCKETS", errors.New("names no bucket"))
	}
	origins := l.ListEnv("AGENTAREA_S3_CORS_ORIGINS", nil)
	if err := l.Err(); err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	if err := blob.New(cfg).InitBuckets(ctx, buckets, origins); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(b.stdout, "Buckets %v ready; browser uploads allowed from %v\n", buckets, origins)
	return nil
}

// runDLQReplay is `agentarea-api dlq-replay`: each dead letter with an id in [--start, --end]
// moved once back to its source stream or partition.
func (b *Build) runDLQReplay(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dlq-replay", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	start := fs.String("start", "-", "first message id to replay, inclusive ('-': oldest)")
	end := fs.String("end", "+", "last message id to replay, inclusive ('+': newest)")
	var positional []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return fmt.Errorf("%w: dlq-replay: %w", ErrUsage, err)
		}
		args = fs.Args()
		if len(args) > 0 {
			positional, args = append(positional, args[0]), args[1:]
		}
	}
	if len(positional) != 1 {
		return fmt.Errorf("%w: dlq-replay <dlq> [--start id] [--end id]", ErrUsage)
	}
	dlq := positional[0]
	l := config.New(b.lookup)
	common := config.LoadCommon(l)
	cfg := kevents.LoadConfig(l)
	if err := l.Err(); err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	routes, err := kevents.RoutesForDLQ(kevents.ConfiguredRoutes(cfg.Partitions), dlq)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}
	log := newLogger(b.stderr, common).With("component", "dlq-replay")
	client, err := events.NewClient(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer func() { _ = client.Close() }()
	broker, err := events.NewBroker(client, cfg.Namespace, log)
	if err != nil {
		return err
	}
	targets := make([]string, 0, len(routes))
	for _, r := range routes {
		targets = append(targets, r.Stream)
	}
	res, err := kevents.ReplayDeadLetters(ctx, broker, log, dlq, targets, *start, *end, 0)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(b.stdout, "Replayed %d dead letters from %s; %d left in place\n", res.Moved, dlq, res.Skipped)
	return nil
}

// ErrTaskFilesMoveFailed is a move that left some tasks unmoved.
var ErrTaskFilesMoveFailed = errors.New("some tasks were not moved")

// runTaskFiles gives tasks written in the manifest layout their files where
// the task file store reads them; safe to run before and after a deploy.
func (b *Build) runTaskFiles(ctx context.Context, args []string) error {
	usage := fmt.Errorf("%w: task-files move-manifests-to-files [--dry-run]", ErrUsage)
	if len(args) == 0 || args[0] != "move-manifests-to-files" {
		return usage
	}
	fs := flag.NewFlagSet("task-files", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dryRun := fs.Bool("dry-run", false, "count what would be copied; copy nothing")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
		return usage
	}
	l := config.New(b.lookup)
	cfg := kblob.LoadConfig(l)
	if err := l.Err(); err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	report, err := sandboxservice.MoveManifestsToFiles(ctx, blob.New(cfg).Artifacts(), *dryRun)
	if err != nil {
		return err
	}
	verb := "Copied"
	if *dryRun {
		verb = "Would copy"
	}
	_, _ = fmt.Fprintf(b.stdout, "%d tasks: %s %d files, %d already in place, %d skill copies left out\n",
		report.Tasks, verb, report.Copied, report.Present, report.SkillFiles)
	for _, f := range report.Failed {
		_, _ = fmt.Fprintln(b.stderr, "failed:", f)
	}
	if len(report.Failed) > 0 {
		return ErrTaskFilesMoveFailed
	}
	return nil
}

// runMCPStorage indexes the MCP app storage objects written before
// mcp_storage_objects existed; a second run adds nothing.
func (b *Build) runMCPStorage(ctx context.Context, args []string) error {
	if len(args) != 1 || args[0] != "import-objects" {
		return fmt.Errorf("%w: mcp-storage import-objects", ErrUsage)
	}
	l := config.New(b.lookup)
	common := config.LoadCommon(l)
	dbc := db.LoadConfig(l)
	cfg := kblob.LoadConfig(l)
	if err := l.Err(); err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	log := newLogger(b.stderr, common).With("component", "mcp-storage-import")
	pools, err := db.Open(ctx, dbc, log)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pools.Close()
	open := func(context.Context) (storage.ObjectStore, string, error) {
		objects, err := storage.NewObjectStore(cfg)
		return objects, cfg.ArtifactsBucket, err
	}
	return pools.Global().Write(ctx, func(ctx context.Context, q db.Querier) error {
		return storage.ImportObjects(ctx, q, open, log)
	})
}
