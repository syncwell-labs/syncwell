// Command syncwell runs the collaboration engine: a websocket sync endpoint at
// /ws plus an optional static file server for the demo app. It compiles to a
// single self-contained binary with no runtime dependencies.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"filippo.io/age"
	"github.com/redis/go-redis/v9"

	"syncwell/internal/server"
	"syncwell/internal/store"
	"syncwell/internal/version"
)

// envKeysSeen records the environment variables consulted for flag defaults,
// so -help can annotate each flag with its real env equivalent.
var envKeysSeen = map[string]bool{}

type repeatedString []string

func (s *repeatedString) String() string     { return strings.Join(*s, ",") }
func (s *repeatedString) Set(v string) error { *s = append(*s, strings.TrimSpace(v)); return nil }

func loadAgeIdentities(path string) ([]age.Identity, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return age.ParseIdentities(f)
}

func noteEnv(key string) { envKeysSeen[key] = true }

func parseNodeAdvertise(values []string) (map[string]string, error) {
	out := make(map[string]string, len(values))
	for _, value := range values {
		id, endpoint, ok := strings.Cut(strings.TrimSpace(value), "=")
		id, endpoint = strings.TrimSpace(id), strings.TrimSpace(endpoint)
		if !ok || !validAdvertiseNodeID(id) {
			return nil, fmt.Errorf("invalid -node-advertise %q: expected id=wss://host[/ws]", value)
		}
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "wss" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("invalid -node-advertise %q: expected an absolute wss URL without credentials, query, or fragment", value)
		}
		if _, exists := out[id]; exists {
			return nil, fmt.Errorf("duplicate -node-advertise node %q", id)
		}
		out[id] = strings.TrimRight(endpoint, "/")
	}
	return out, nil
}

func validAdvertiseNodeID(id string) bool {
	if len(id) == 0 || len(id) > 128 {
		return false
	}
	for _, ch := range id {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '.' || ch == '_' || ch == '-') {
			return false
		}
	}
	return true
}

func isLoopbackHost(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	if strings.EqualFold(strings.Trim(host, "[]"), "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func verifyRedisDurability(ctx context.Context, client *redis.Client) error {
	appendOnly, err := client.ConfigGet(ctx, "appendonly").Result()
	if err != nil {
		return fmt.Errorf("could not verify appendonly/appendfsync settings: %w", err)
	}
	appendFsync, err := client.ConfigGet(ctx, "appendfsync").Result()
	if err != nil {
		return fmt.Errorf("could not verify appendonly/appendfsync settings: %w", err)
	}
	if appendOnly["appendonly"] != "yes" || appendFsync["appendfsync"] != "everysec" {
		return fmt.Errorf("requires appendonly=yes and appendfsync=everysec")
	}
	return nil
}

// flagGroups orders -help output by task instead of alphabetically.
var flagGroups = []struct {
	title string
	names []string
}{
	{"Core / server", []string{"addr", "data", "origins", "require-origins", "allow-any-origin", "insecure", "require-auth", "static", "sdk", "version"}},
	{"Auth & room tokens", []string{"secret", "secret-previous", "admin-token", "revoked-jtis", "allow-query-token", "oidc-issuer", "oidc-audience", "oidc-jwks", "oidc-room-claim", "oidc-caps-claim", "oidc-refresh"}},
	{"Rate limits & network trust", []string{"admin-rate", "admin-burst", "admin-max-failures", "admin-lockout", "admin-allowlist", "ws-rate", "cluster-rate", "cluster-allowlist", "trust-proxy", "proxy-hops"}},
	{"Capacity limits", []string{"max-conns", "max-clients", "max-rooms", "idle-room-ttl", "max-message-bytes", "max-room-id-bytes", "max-key-bytes", "max-node-bytes", "max-value-bytes", "max-presence-bytes", "max-state-entries", "max-messages-per-second", "max-doc-entries", "max-doc-bytes", "max-send-bytes", "compact"}},
	{"Durability & backup", []string{"fsync", "fsync-interval", "max-log-bytes", "migrate-legacy-v1", "backup", "restore", "verify-backup", "backup-recipient", "restore-identity", "backup-plaintext"}},
	{"Operations", []string{"audit-log", "retention", "retention-dry-run", "shutdown-timeout"}},
	{"Clustering", []string{"cluster-mode", "redis-url", "node-advertise", "node-id", "node-peers", "cluster-peers", "cluster-path", "cluster-insecure", "anti-entropy"}},
	{"Webhooks & tracing", []string{"webhook-urls", "webhook-secret", "webhook-timeout", "webhook-queue", "webhook-allow-private", "otel-endpoint", "otel-insecure", "otel-headers", "otel-sample-rate", "otel-service-name"}},
	{"Token minting (prints a token and exits)", []string{"mint", "mint-sub", "mint-caps", "mint-jti", "mint-iat", "mint-nbf", "ttl"}},
}

// usage replaces the stock flag dump with a grouped help screen that leads
// with the quickstart and shows env equivalents.
func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprint(out, `syncwell — real-time collaboration server

Usage:
  syncwell [flags]               start the server
  syncwell -secret S -mint ROOM  print a room token and exit

Quickstart:
  syncwell -addr 127.0.0.1:8080  run the demo at http://localhost:8080
                                 (loopback bind = no credentials needed)

Flags marked (env NAME) can also be set through that environment variable.

`)
	seen := map[string]bool{}
	for _, g := range flagGroups {
		var flags []*flag.Flag
		for _, name := range g.names {
			if f := flag.CommandLine.Lookup(name); f != nil {
				flags = append(flags, f)
				seen[name] = true
			}
		}
		if len(flags) == 0 {
			continue
		}
		fmt.Fprintf(out, "%s:\n", g.title)
		for _, f := range flags {
			printFlag(out, f)
		}
		fmt.Fprintln(out)
	}
	var rest []*flag.Flag
	flag.CommandLine.VisitAll(func(f *flag.Flag) {
		if !seen[f.Name] {
			rest = append(rest, f)
		}
	})
	if len(rest) > 0 {
		fmt.Fprintf(out, "Other flags:\n")
		for _, f := range rest {
			printFlag(out, f)
		}
	}
}

func printFlag(out io.Writer, f *flag.Flag) {
	typ, usageStr := flag.UnquoteUsage(f)
	if env := envVarForFlag(f.Name); env != "" {
		usageStr += " (env " + env + ")"
	}
	if def := defaultSuffix(f.DefValue); def != "" {
		usageStr += def
	}
	if typ != "" && typ != "bool" {
		fmt.Fprintf(out, "  -%s %s\n      %s\n", f.Name, typ, usageStr)
	} else {
		fmt.Fprintf(out, "  -%s\n      %s\n", f.Name, usageStr)
	}
}

// envVarForFlag derives the SYNCWELL_* name by convention and confirms the
// flag actually consults it (the env helpers register every key they read).
func envVarForFlag(name string) string {
	key := "SYNCWELL_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
	if envKeysSeen[key] {
		return key
	}
	return ""
}

func parseTLSMinVersion(s string) (uint16, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1.2":
		return tls.VersionTLS12, nil
	case "1.3":
		return tls.VersionTLS13, nil
	default:
		return 0, fmt.Errorf("unsupported TLS version %q", s)
	}
}

func auditUnsafeStartup(auditLogger *server.AuditLogger, insecure, allowAnyOrigin bool) error {
	if insecure {
		if err := auditLogger.Record(server.AuditEvent{Action: "server.start.insecure", Actor: "local-process", IP: "local", Result: "ok"}); err != nil {
			return err
		}
	}
	if allowAnyOrigin {
		if err := auditLogger.Record(server.AuditEvent{Action: "server.start.allow_any_origin", Actor: "local-process", IP: "local", Result: "ok"}); err != nil {
			return err
		}
	}
	return nil
}

func defaultSuffix(def string) string {
	if def == "" || def == "false" || def == "0" || def == "0s" {
		return ""
	}
	return " (default " + def + ")"
}

func main() {
	flag.Usage = usage
	var env envLoader
	addr := flag.String("addr", envOr("SYNCWELL_ADDR", ":"+envOr("PORT", "8080")), "listen address")
	static := flag.String("static", envOr("SYNCWELL_STATIC", "examples/demos"), "directory of static files to serve at / (skipped if missing)")
	sdk := flag.String("sdk", envOr("SYNCWELL_SDK", "clients/javascript"), "directory of the client SDK to serve at /sdk/ (skipped if missing)")
	data := flag.String("data", envOr("SYNCWELL_DATA", ""), "data directory for persistence (empty = in-memory)")
	fsyncMode := flag.String("fsync", envOr("SYNCWELL_FSYNC", "batch"), "durability: os (fastest), batch (default), every (power-loss safe)")
	fsyncInterval := flag.Duration("fsync-interval", env.Duration("SYNCWELL_FSYNC_INTERVAL", 5*time.Millisecond), "batch fsync interval")
	maxLogBytes := flag.Int64("max-log-bytes", env.Int64("SYNCWELL_MAX_LOG_BYTES", 64<<20), "compact a room log once it reaches this many bytes (0 = unlimited)")
	migrateLegacyV1 := flag.Bool("migrate-legacy-v1", env.Bool("SYNCWELL_MIGRATE_LEGACY_V1", false), "import the ambiguous v1 sanitized room-file layout after verifying it is safe")
	backupDir := flag.String("backup", "", "copy -data into this directory with a checksummed manifest and exit")
	restoreDir := flag.String("restore", "", "verify this backup directory and restore it into -data, then exit")
	verifyBackupDir := flag.String("verify-backup", "", "verify a backup directory and exit")
	var backupRecipientValues repeatedString
	flag.Var(&backupRecipientValues, "backup-recipient", "age recipient public key; repeat for additional recipients")
	restoreIdentity := flag.String("restore-identity", "", "age identity file used to verify or restore encrypted backups")
	backupPlaintext := flag.Bool("backup-plaintext", false, "write an unencrypted backup (migration only)")
	compact := flag.Int("compact", env.Int("SYNCWELL_COMPACT", 256), "winning writes between maintenance passes (tombstone GC + compaction)")
	secret := flag.String("secret", envOr("SYNCWELL_SECRET", ""), "HMAC secret for room tokens (empty on a public bind = generated once)")
	secretPrevious := flag.String("secret-previous", envOr("SYNCWELL_SECRET_PREVIOUS", ""), "comma-separated old secrets still accepted for token verification (rotation)")
	allowQueryToken := flag.Bool("allow-query-token", env.Bool("SYNCWELL_ALLOW_QUERY_TOKEN", false), "accept legacy ?token= query parameter on /ws (deprecated; leaks tokens in logs)")
	adminToken := flag.String("admin-token", envOr("SYNCWELL_ADMIN_TOKEN", ""), "bearer token for operational endpoints like /stats (empty on a public bind = generated once)")
	oidcIssuer := flag.String("oidc-issuer", envOr("SYNCWELL_OIDC_ISSUER", ""), "OIDC issuer URL; enables external JWT room/admin auth")
	oidcAudience := flag.String("oidc-audience", envOr("SYNCWELL_OIDC_AUDIENCE", ""), "required aud claim when set")
	oidcJWKS := flag.String("oidc-jwks", envOr("SYNCWELL_OIDC_JWKS", ""), "JWKS URL (empty = discover from the issuer)")
	oidcRoomClaim := flag.String("oidc-room-claim", envOr("SYNCWELL_OIDC_ROOM_CLAIM", "syncwell_room"), "JWT claim holding the allowed room (or *)")
	oidcCapsClaim := flag.String("oidc-caps-claim", envOr("SYNCWELL_OIDC_CAPS_CLAIM", "syncwell_caps"), "JWT claim holding space/comma-separated capabilities")
	oidcRefresh := flag.Duration("oidc-refresh", env.Duration("SYNCWELL_OIDC_REFRESH", 15*time.Minute), "how often to refresh JWKS signing keys")
	otelEndpoint := flag.String("otel-endpoint", envOr("SYNCWELL_OTEL_ENDPOINT", ""), "OTLP/HTTP trace endpoint (e.g. http://localhost:4318); empty = tracing disabled")
	otelInsecure := flag.Bool("otel-insecure", env.Bool("SYNCWELL_OTEL_INSECURE", false), "send OTLP over plaintext (implied by an http:// endpoint)")
	otelHeaders := flag.String("otel-headers", envOr("SYNCWELL_OTEL_HEADERS", ""), "comma-separated key=value headers for the OTLP exporter")
	otelSample := flag.Float64("otel-sample-rate", env.Float("SYNCWELL_OTEL_SAMPLE_RATE", 0.1), "fraction of traces to sample (0..1)")
	otelService := flag.String("otel-service-name", envOr("SYNCWELL_OTEL_SERVICE_NAME", "syncwell"), "service.name resource attribute")
	insecure := flag.Bool("insecure", env.Bool("SYNCWELL_INSECURE", false), "allow a public bind without generating credentials (loudly unsafe)")
	requireAuth := flag.Bool("require-auth", env.Bool("SYNCWELL_REQUIRE_AUTH", false), "refuse to start without room auth (-secret/SYNCWELL_SECRET or OIDC)")
	origins := flag.String("origins", envOr("SYNCWELL_ORIGINS", ""), "comma-separated allowed Origins (scheme://host, exact match)")
	requireOrigins := flag.Bool("require-origins", env.Bool("SYNCWELL_REQUIRE_ORIGINS", false), "reject websocket upgrades without a configured, matching Origin (implied on public non-insecure binds)")
	allowAnyOrigin := flag.Bool("allow-any-origin", env.Bool("SYNCWELL_ALLOW_ANY_ORIGIN", false), "explicitly allow any browser Origin (unsafe for cookie-based auth; non-browser clients usually omit Origin)")
	adminRate := flag.Int("admin-rate", env.Int("SYNCWELL_ADMIN_RATE", 0), "max admin requests/min per IP (0 = default 120, negative = unlimited)")
	wsRate := flag.Int("ws-rate", env.Int("SYNCWELL_WS_RATE", 0), "max websocket upgrade attempts/min per IP (0 = default 300, negative = unlimited)")
	adminBurst := flag.Int("admin-burst", env.Int("SYNCWELL_ADMIN_BURST", 0), "admin burst per IP (0 = default 30)")
	adminMaxFailures := flag.Int("admin-max-failures", env.Int("SYNCWELL_ADMIN_MAX_FAILURES", 0), "admin auth failures before lockout (0 = default 10)")
	adminLockout := flag.Duration("admin-lockout", env.Duration("SYNCWELL_ADMIN_LOCKOUT", 0), "lockout after repeated admin auth failures (0 = default 5m)")
	adminAllowlist := flag.String("admin-allowlist", envOr("SYNCWELL_ADMIN_ALLOWLIST", ""), "comma-separated CIDRs allowed to reach /stats and /metrics (empty = any)")
	clusterRate := flag.Int("cluster-rate", env.Int("SYNCWELL_CLUSTER_RATE", 0), "max cluster relay requests/min per IP (0 = default 6000, negative = unlimited)")
	clusterAllowlist := flag.String("cluster-allowlist", envOr("SYNCWELL_CLUSTER_ALLOWLIST", ""), "comma-separated CIDRs allowed to reach /cluster/event (empty = any)")
	trustProxy := flag.Bool("trust-proxy", env.Bool("SYNCWELL_TRUST_PROXY", false), "use X-Forwarded-For for rate limits (only behind a trusted proxy)")
	proxyHops := flag.Int("proxy-hops", env.Int("SYNCWELL_PROXY_HOPS", 1), "number of trusted proxies in front of us; X-Forwarded-For is parsed right-to-left by this count")
	maxClients := flag.Int("max-clients", env.Int("SYNCWELL_MAX_CLIENTS", server.DefaultMaxClients), "max clients per room (0 = unlimited, negative = default 256)")
	maxConns := flag.Int64("max-conns", env.Int64("SYNCWELL_MAX_CONNS", server.DefaultMaxConns), "max concurrent WebSocket connections per process (0 = unlimited, negative = default 4096)")
	maxRooms := flag.Int("max-rooms", env.Int("SYNCWELL_MAX_ROOMS", server.DefaultMaxRooms), "max live rooms before new rooms are refused (0 = unlimited, negative = default 10000)")
	idleRoomTTL := flag.Duration("idle-room-ttl", env.Duration("SYNCWELL_IDLE_ROOM_TTL", 0), "evict empty rooms after this idle period (0 = default 60s, negative = disabled)")
	retention := flag.Duration("retention", env.Duration("SYNCWELL_RETENTION", 0), "purge rooms older than this duration (0 = disabled)")
	retentionDryRun := flag.Bool("retention-dry-run", env.Bool("SYNCWELL_RETENTION_DRY_RUN", false), "log retention candidates without deleting them")
	shutdownTimeout := flag.Duration("shutdown-timeout", env.Duration("SYNCWELL_SHUTDOWN_TIMEOUT", 30*time.Second), "maximum graceful shutdown and room flush time")
	maxMessageBytes := flag.Int("max-message-bytes", env.Int("SYNCWELL_MAX_MESSAGE_BYTES", 0), "max websocket message bytes (0 = default)")
	maxRoomIDBytes := flag.Int("max-room-id-bytes", env.Int("SYNCWELL_MAX_ROOM_ID_BYTES", 0), "max room id bytes (0 = default)")
	maxKeyBytes := flag.Int("max-key-bytes", env.Int("SYNCWELL_MAX_KEY_BYTES", 0), "max document key bytes (0 = default)")
	maxNodeBytes := flag.Int("max-node-bytes", env.Int("SYNCWELL_MAX_NODE_BYTES", 0), "max client node id bytes (0 = default)")
	maxValueBytes := flag.Int("max-value-bytes", env.Int("SYNCWELL_MAX_VALUE_BYTES", 0), "max register JSON value bytes (0 = default)")
	maxPresenceBytes := flag.Int("max-presence-bytes", env.Int("SYNCWELL_MAX_PRESENCE_BYTES", 0), "max presence JSON bytes (0 = default)")
	maxStateEntries := flag.Int("max-state-entries", env.Int("SYNCWELL_MAX_STATE_ENTRIES", 0), "max registers accepted in one merge frame (0 = default)")
	maxMessagesPerSecond := flag.Int("max-messages-per-second", env.Int("SYNCWELL_MAX_MESSAGES_PER_SECOND", 0), "max websocket messages per client per second (0 = default)")
	maxDocEntries := flag.Int("max-doc-entries", env.Int("SYNCWELL_MAX_DOC_ENTRIES", 0), "max registers (including tombstones) per room (0 = default 100000)")
	maxDocBytes := flag.Int64("max-doc-bytes", env.Int64("SYNCWELL_MAX_DOC_BYTES", 0), "approx max in-memory document bytes per room (0 = default 16 MiB)")
	maxSendBytes := flag.Int64("max-send-bytes", env.Int64("SYNCWELL_MAX_SEND_BYTES", 0), "max queued outbound bytes per client (0 = default 4 MiB)")
	nodeID := flag.String("node-id", envOr("SYNCWELL_NODE_ID", ""), "unique node id (required when clustering)")
	clusterMode := flag.String("cluster-mode", envOr("SYNCWELL_CLUSTER_MODE", "relay"), "cluster transport mode: relay (default) or redis")
	redisURL := flag.String("redis-url", envOr("SYNCWELL_REDIS_URL", ""), "Redis URL for -cluster-mode=redis (use rediss:// outside local development; never logged)")
	advertiseValues := repeatedString(splitList(envOr("SYNCWELL_NODE_ADVERTISE", "")))
	flag.Var(&advertiseValues, "node-advertise", "public WebSocket URL in id=wss://host form; repeat for each node")
	nodePeers := flag.String("node-peers", envOr("SYNCWELL_NODE_PEERS", ""), "comma-separated peer node ids for room placement")
	clusterPeers := flag.String("cluster-peers", envOr("SYNCWELL_CLUSTER_PEERS", ""), "comma-separated peer base URLs (absolute https; http requires -cluster-insecure)")
	clusterPath := flag.String("cluster-path", envOr("SYNCWELL_CLUSTER_PATH", "/cluster/event"), "HTTP path for cluster event posts")
	clusterInsecure := flag.Bool("cluster-insecure", env.Bool("SYNCWELL_CLUSTER_INSECURE", false), "allow plaintext http cluster peers on a trusted private network (admin tokens cross the wire)")
	antiEntropy := flag.Duration("anti-entropy", env.Duration("SYNCWELL_ANTI_ENTROPY", 30*time.Second), "how often to push full room state to peers (0 = disabled)")
	webhookURLs := flag.String("webhook-urls", envOr("SYNCWELL_WEBHOOK_URLS", ""), "comma-separated HTTP endpoints for room milestone webhooks")
	webhookSecret := flag.String("webhook-secret", envOr("SYNCWELL_WEBHOOK_SECRET", ""), "HMAC-SHA256 secret used to sign webhook bodies")
	webhookTimeout := flag.Duration("webhook-timeout", env.Duration("SYNCWELL_WEBHOOK_TIMEOUT", 5*time.Second), "webhook delivery timeout")
	webhookQueue := flag.Int("webhook-queue", env.Int("SYNCWELL_WEBHOOK_QUEUE", 0), "webhook queue size (0 = default 256)")
	webhookAllowPrivate := flag.Bool("webhook-allow-private", env.Bool("SYNCWELL_WEBHOOK_ALLOW_PRIVATE", false), "allow webhook destinations in private/loopback ranges (SSRF risk; trusted local receivers only)")
	auditLogPath := flag.String("audit-log", envOr("SYNCWELL_AUDIT_LOG", ""), "append privileged audit events to this mode-0600 file (stderr is always used)")
	tlsCert := flag.String("tls-cert", envOr("SYNCWELL_TLS_CERT", ""), "TLS certificate file (requires -tls-key)")
	tlsKey := flag.String("tls-key", envOr("SYNCWELL_TLS_KEY", ""), "TLS private key file (requires -tls-cert)")
	tlsMin := flag.String("tls-min", envOr("SYNCWELL_TLS_MIN", "1.3"), "Minimum TLS version (1.2 or 1.3; default 1.3)")
	showVersion := flag.Bool("version", false, "print version and exit")
	mint := flag.String("mint", "", "issue a token for this room and exit (requires -secret)")
	mintSub := flag.String("mint-sub", "", "optional subject/principal id for -mint")
	mintCaps := flag.String("mint-caps", "read,write,presence", "comma-separated capabilities for -mint")
	mintJTI := flag.String("mint-jti", "", "optional token id for -mint")
	mintIAT := flag.Int64("mint-iat", 0, "optional issued-at unix timestamp for -mint (0 = now)")
	mintNBF := flag.Int64("mint-nbf", 0, "optional not-before unix timestamp for -mint (0 = mint time)")
	revokedJTIs := flag.String("revoked-jtis", envOr("SYNCWELL_REVOKED_JTIS", ""), "comma-separated revoked token JTIs")
	ttl := flag.Duration("ttl", 24*time.Hour, "token lifetime for -mint")
	flag.Parse()

	if err := env.Err(); err != nil {
		log.Fatalf("invalid environment configuration: %v", err)
	}

	if *showVersion {
		fmt.Println(version.String())
		return
	}
	if (*tlsCert == "") != (*tlsKey == "") {
		log.Fatal("-tls-cert and -tls-key must be provided together (or SYNCWELL_TLS_CERT and SYNCWELL_TLS_KEY)")
	}
	tlsMinVersion, err := parseTLSMinVersion(*tlsMin)
	if err != nil {
		log.Fatalf("invalid -tls-min: %v (valid values: 1.2, 1.3)", err)
	}

	// Token-minting helper: `syncwell -secret S -mint room` prints a token.
	if *mint != "" {
		if *secret == "" {
			log.Fatal("-mint requires -secret or SYNCWELL_SECRET")
		}
		iat := *mintIAT
		if iat == 0 {
			iat = time.Now().Unix()
		}
		nbf := *mintNBF
		if nbf == 0 {
			nbf = iat
		}
		caps, err := server.ValidateCapsList(strings.Split(*mintCaps, ","))
		if err != nil {
			log.Fatalf("-mint-caps: %v", err)
		}
		fmt.Println(server.SignAccessTokenForSubject(*secret, *mint, *mintSub, time.Now().Add(*ttl).Unix(), caps, *mintJTI, iat, nbf))
		return
	}
	auditLogger, err := server.OpenAuditLogger(*auditLogPath)
	if err != nil {
		log.Fatalf("open audit log %q: %v", *auditLogPath, err)
	}
	defer auditLogger.Close()

	// Offline maintenance modes: verify, restore, and back up without serving.
	if *verifyBackupDir != "" {
		var m *store.BackupManifest
		var err error
		if _, statErr := os.Stat(filepath.Join(*verifyBackupDir, "manifest.json.age")); statErr == nil {
			if *restoreIdentity == "" {
				log.Fatal("encrypted backup verification requires -restore-identity FILE")
			}
			ids, idErr := loadAgeIdentities(*restoreIdentity)
			if idErr != nil {
				log.Fatalf("read restore identities: %v", idErr)
			}
			m, err = store.VerifyEncryptedBackup(*verifyBackupDir, ids)
		} else {
			m, err = store.VerifyBackup(*verifyBackupDir)
		}
		if err != nil {
			_ = auditLogger.Record(server.AuditEvent{Action: "backup.verify", Actor: "local-process", IP: "local", Result: "error"})
			log.Fatalf("verify backup %q: %v", *verifyBackupDir, err)
		}
		_ = auditLogger.Record(server.AuditEvent{Action: "backup.verify", Actor: "local-process", IP: "local", Result: "ok"})
		fmt.Printf("backup ok: %d files, created %s\n", len(m.Files), m.Created.Format(time.RFC3339))
		return
	}
	if *restoreDir != "" {
		if *data == "" {
			log.Fatal("-restore requires -data or SYNCWELL_DATA")
		}
		var m *store.BackupManifest
		var err error
		if _, statErr := os.Stat(filepath.Join(*restoreDir, "manifest.json.age")); statErr == nil {
			if *restoreIdentity == "" {
				log.Fatal("encrypted restore requires -restore-identity FILE")
			}
			ids, idErr := loadAgeIdentities(*restoreIdentity)
			if idErr != nil {
				log.Fatalf("read restore identities: %v", idErr)
			}
			m, err = store.RestoreEncrypted(*restoreDir, *data, ids)
		} else {
			m, err = store.Restore(*restoreDir, *data)
		}
		if err != nil {
			_ = auditLogger.Record(server.AuditEvent{Action: "backup.restore", Actor: "local-process", IP: "local", Result: "error"})
			log.Fatalf("restore %q into %q: %v", *restoreDir, *data, err)
		}
		_ = auditLogger.Record(server.AuditEvent{Action: "backup.restore", Actor: "local-process", IP: "local", Result: "ok"})
		fmt.Printf("restored %d files into %s\n", len(m.Files), *data)
		return
	}
	if *backupDir != "" {
		if *data == "" {
			log.Fatal("-backup requires -data or SYNCWELL_DATA")
		}
		fs, err := store.Open(*data)
		if err != nil {
			_ = auditLogger.Record(server.AuditEvent{Action: "backup.create", Actor: "local-process", IP: "local", Result: "error"})
			log.Fatalf("open data dir %q: %v", *data, err)
		}
		var m *store.BackupManifest
		var backupErr error
		if *backupPlaintext {
			if len(backupRecipientValues) > 0 {
				backupErr = fmt.Errorf("-backup-plaintext cannot be combined with -backup-recipient")
			} else {
				log.Printf("WARNING: writing plaintext backup; use only for migration and protect the directory")
				m, backupErr = fs.Backup(*backupDir)
			}
		} else {
			if len(backupRecipientValues) == 0 {
				backupErr = fmt.Errorf("-backup requires at least one -backup-recipient; use -backup-plaintext only for migration")
			} else {
				recipients := make([]age.Recipient, 0, len(backupRecipientValues))
				for _, value := range backupRecipientValues {
					recipient, parseErr := age.ParseX25519Recipient(value)
					if parseErr != nil {
						backupErr = fmt.Errorf("invalid -backup-recipient: %w", parseErr)
						break
					}
					recipients = append(recipients, recipient)
				}
				if backupErr == nil {
					m, backupErr = fs.BackupEncrypted(*backupDir, recipients)
				}
			}
		}
		if closeErr := fs.Close(); backupErr == nil {
			backupErr = closeErr
		}
		if backupErr != nil {
			_ = auditLogger.Record(server.AuditEvent{Action: "backup.create", Actor: "local-process", IP: "local", Result: "error"})
			log.Fatalf("backup %q: %v", *data, backupErr)
		}
		_ = auditLogger.Record(server.AuditEvent{Action: "backup.create", Actor: "local-process", IP: "local", Result: "ok"})
		fmt.Printf("backed up %d files to %s\n", len(m.Files), *backupDir)
		return
	}

	secretGenerated := false
	if publicBind(*addr) && !*insecure {
		if *secret == "" {
			generated, err := randomSecret()
			if err != nil {
				log.Fatalf("generate auth secret: %v", err)
			}
			*secret = generated
			secretGenerated = true
			// Print the credential to stderr for the operator starting the
			// process, but keep only a fingerprint in the structured log so
			// log aggregation never becomes a credential store.
			fmt.Fprintf(os.Stderr, "\n** generated room-token secret (copy it now, shown once): %s **\n"+
				"** set -secret/SYNCWELL_SECRET to keep it stable across restarts **\n\n", generated)
			server.LogEvent("auth_secret_generated", map[string]any{
				"fingerprint": secretFingerprint(generated),
				"note":        "printed to stderr once; set -secret/SYNCWELL_SECRET to keep it stable across restarts",
			})
		}
		if *adminToken == "" {
			if strings.TrimSpace(*clusterPeers) != "" {
				log.Fatal("clustering requires an explicit -admin-token/SYNCWELL_ADMIN_TOKEN; auto-generated credentials differ per node")
			}
			generated, err := randomSecret()
			if err != nil {
				log.Fatalf("generate admin token: %v", err)
			}
			*adminToken = generated
			fmt.Fprintf(os.Stderr, "\n** generated admin token (copy it now, shown once): %s **\n"+
				"** set -admin-token/SYNCWELL_ADMIN_TOKEN to keep it stable **\n\n", generated)
			server.LogEvent("admin_token_generated", map[string]any{
				"fingerprint": secretFingerprint(generated),
				"note":        "printed to stderr once; set -admin-token/SYNCWELL_ADMIN_TOKEN to keep it stable",
			})
		}
	} else if publicBind(*addr) && *insecure && (*secret == "" || *adminToken == "") {
		fmt.Fprintf(os.Stderr, "\n** INSECURE MODE (-insecure): public bind with no room/admin auth **\n"+
			"** anyone who can reach this address can read and write every room — never expose it to the internet **\n\n")
		server.LogEvent("insecure_public_bind", map[string]any{
			"room_auth":  *secret != "",
			"admin_auth": *adminToken != "",
			"warning":    "public bind with missing credentials; do not expose this to the internet",
		})
	}

	var otelHeadersMap map[string]string
	for _, part := range splitList(*otelHeaders) {
		k, v, ok := strings.Cut(part, "=")
		if !ok || strings.TrimSpace(k) == "" {
			log.Fatalf("-otel-headers entry %q must be key=value", part)
		}
		if otelHeadersMap == nil {
			otelHeadersMap = map[string]string{}
		}
		otelHeadersMap[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	tracerProvider, traceErr := server.InitTracing(context.Background(), server.TracingConfig{
		Endpoint:    *otelEndpoint,
		Insecure:    *otelInsecure,
		Headers:     otelHeadersMap,
		SampleRate:  *otelSample,
		ServiceName: *otelService,
	})
	if traceErr != nil {
		server.LogEvent("tracing_init_error", map[string]any{"error": traceErr.Error(), "note": "continuing without tracing"})
	}

	mode, err := store.ParseFsyncMode(*fsyncMode)
	if err != nil {
		log.Fatalf("%v", err)
	}

	var st store.Store
	if *data != "" {
		fs, err := store.OpenWithOptions(*data, store.Options{Fsync: mode, SyncInterval: *fsyncInterval, MigrateLegacyV1: *migrateLegacyV1})
		if err != nil {
			log.Fatalf("open data dir %q: %v", *data, err)
		}
		st = fs
		server.LogEvent("persistence_enabled", map[string]any{"dir": *data, "fsync": mode.String(), "max_log_bytes": *maxLogBytes})
	}

	var allowedOrigins []string
	if *origins != "" {
		allowedOrigins = strings.Split(*origins, ",")
	}
	requireOriginPolicy := *requireOrigins
	if publicBind(*addr) && !*insecure && !*allowAnyOrigin && len(allowedOrigins) == 0 {
		// Public binds must opt in to cross-origin browser access explicitly.
		// This prevents the historical "any website can open a socket" default
		// from leaking into production when an operator forgets -origins.
		requireOriginPolicy = true
	}
	var clusterPeerList []string
	if *clusterPeers != "" {
		clusterPeerList = strings.Split(*clusterPeers, ",")
	}
	var nodePeerList []string
	if *nodePeers != "" {
		nodePeerList = strings.Split(*nodePeers, ",")
	}
	revoked := map[string]struct{}{}
	if *revokedJTIs != "" {
		for _, jti := range strings.Split(*revokedJTIs, ",") {
			jti = strings.TrimSpace(jti)
			if jti != "" {
				revoked[jti] = struct{}{}
			}
		}
	}
	cfg := server.Config{
		Store:                st,
		CompactEvery:         *compact,
		Secret:               *secret,
		PreviousSecrets:      splitList(*secretPrevious),
		AllowQueryToken:      *allowQueryToken,
		AdminToken:           *adminToken,
		RevokedJTIs:          revoked,
		Origins:              allowedOrigins,
		RequireOrigins:       requireOriginPolicy,
		AllowAnyOrigin:       *allowAnyOrigin,
		AdminRatePerMinute:   *adminRate,
		WSRatePerMinute:      *wsRate,
		AdminBurst:           *adminBurst,
		AdminMaxFailures:     *adminMaxFailures,
		AdminLockout:         *adminLockout,
		AdminAllowlist:       splitList(*adminAllowlist),
		ClusterRatePerMinute: *clusterRate,
		ClusterAllowlist:     splitList(*clusterAllowlist),
		TrustProxyHeaders:    *trustProxy,
		ProxyHops:            *proxyHops,
		MaxClients:           *maxClients,
		MaxConns:             *maxConns,
		MaxRooms:             *maxRooms,
		MaxLogBytes:          *maxLogBytes,
		IdleRoomTTL:          *idleRoomTTL,
		Retention:            *retention,
		RetentionDryRun:      *retentionDryRun,
		NodeID:               *nodeID,
		ClusterMode:          *clusterMode,
		Peers:                nodePeerList,
		ClusterPeers:         clusterPeerList,
		ClusterPath:          *clusterPath,
		ClusterAllowHTTP:     *clusterInsecure,
		AntiEntropyInterval:  *antiEntropy,
		WebhookURLs:          splitList(*webhookURLs),
		WebhookSecret:        *webhookSecret,
		WebhookTimeout:       *webhookTimeout,
		WebhookQueue:         *webhookQueue,
		WebhookAllowPrivate:  *webhookAllowPrivate,
		AuditLogger:          auditLogger,
		Limits: server.Limits{
			MaxMessageBytes:      *maxMessageBytes,
			MaxRoomIDBytes:       *maxRoomIDBytes,
			MaxKeyBytes:          *maxKeyBytes,
			MaxNodeIDBytes:       *maxNodeBytes,
			MaxValueBytes:        *maxValueBytes,
			MaxPresenceBytes:     *maxPresenceBytes,
			MaxStateEntries:      *maxStateEntries,
			MaxMessagesPerSecond: *maxMessagesPerSecond,
			MaxDocEntries:        *maxDocEntries,
			MaxDocBytes:          *maxDocBytes,
			MaxSendBytes:         *maxSendBytes,
		},
	}
	if *clusterMode == "redis" {
		if strings.TrimSpace(*redisURL) == "" {
			log.Fatal("-cluster-mode=redis requires -redis-url (SYNCWELL_REDIS_URL)")
		}
		adverts, err := parseNodeAdvertise(advertiseValues)
		if err != nil {
			log.Fatal(err)
		}
		if adverts[strings.TrimSpace(*nodeID)] == "" {
			log.Fatal("-cluster-mode=redis requires -node-advertise for this -node-id")
		}
		options, err := configureRedisOptions(*redisURL)
		if err != nil {
			log.Fatalf("invalid -redis-url (SYNCWELL_REDIS_URL): %v", err)
		}
		if options.TLSConfig == nil && !isLoopbackHost(options.Addr) {
			log.Fatal("Redis connections outside loopback require rediss:// TLS")
		}
		redisClient := redis.NewClient(options)
		defer redisClient.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		pingErr := redisClient.Ping(ctx).Err()
		if pingErr != nil {
			cancel()
			log.Fatalf("Redis unavailable: %v", pingErr)
		}
		if err := verifyRedisDurability(ctx, redisClient); err != nil {
			cancel()
			log.Fatalf("Redis durability requirement failed: %v", err)
		}
		cancel()
		roomLog, err := server.NewRedisRoomLog(redisClient)
		if err != nil {
			log.Fatal(err)
		}
		cfg.RedisRoomLog = roomLog
		cfg.NodeAdvertise = adverts
	} else if *clusterMode != "relay" {
		log.Fatal("-cluster-mode must be relay or redis")
	} else if strings.TrimSpace(*redisURL) != "" || len(advertiseValues) > 0 {
		log.Fatal("-redis-url and -node-advertise require -cluster-mode=redis")
	}
	var oidcVerifier *server.OIDCVerifier
	if strings.TrimSpace(*oidcIssuer) != "" {
		verifier, oidcErr := server.NewOIDCVerifier(context.Background(), server.OIDCConfig{
			Issuer:    *oidcIssuer,
			Audience:  *oidcAudience,
			JWKSURL:   *oidcJWKS,
			RoomClaim: *oidcRoomClaim,
			CapsClaim: *oidcCapsClaim,
			Refresh:   *oidcRefresh,
		})
		oidcVerifier = verifier
		if oidcErr != nil {
			server.LogEvent("oidc_jwks_unavailable", map[string]any{"error": oidcErr.Error(), "note": "tokens fail closed until a JWKS fetch succeeds"})
		} else {
			server.LogEvent("oidc_enabled", map[string]any{"issuer": *oidcIssuer, "audience": *oidcAudience, "room_claim": *oidcRoomClaim, "caps_claim": *oidcCapsClaim})
		}
	} else if *oidcAudience != "" || *oidcJWKS != "" {
		log.Fatal("-oidc-audience/-oidc-jwks require -oidc-issuer (or SYNCWELL_OIDC_ISSUER)")
	}
	cfg.OIDC = oidcVerifier
	if err := validateAuthStartup(*requireAuth, *trustProxy, *insecure, *secret, oidcVerifier != nil); err != nil {
		log.Fatal(err)
	}
	if !publicBind(*addr) && !*insecure && *secret == "" && oidcVerifier == nil {
		server.LogEvent("loopback_no_auth", map[string]any{"addr": *addr, "note": "loopback bind running without room/admin auth"})
	}
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	hub := server.NewHub(cfg)
	if *retention > 0 {
		if err := hub.SweepRetentionAt(time.Now()); err != nil {
			server.LogEvent("retention_startup_sweep_error", map[string]any{"error": err.Error()})
		}
		go func() {
			t := time.NewTicker(24 * time.Hour)
			defer t.Stop()
			for range t.C {
				if err := hub.SweepRetentionAt(time.Now()); err != nil {
					server.LogEvent("retention_sweep_error", map[string]any{"error": err.Error()})
				}
			}
		}()
	}
	if err := auditUnsafeStartup(auditLogger, *insecure, *allowAnyOrigin); err != nil {
		server.LogEvent("startup_audit_error", map[string]any{"error": err.Error()})
	}
	if *secret != "" {
		server.LogEvent("room_token_auth_enabled", map[string]any{"caps": "read,write,presence"})
	}
	if *adminToken != "" {
		server.LogEvent("admin_token_enabled", map[string]any{"endpoints": "/stats,/metrics"})
	}
	if len(clusterPeerList) > 0 {
		server.LogEvent("cluster_relay_enabled", map[string]any{"peers": len(clusterPeerList), "path": *clusterPath})
	}
	if cfg.RedisRoomLog != nil {
		server.LogEvent("redis_cluster_enabled", map[string]any{"mode": "redis", "nodes": len(cfg.NodeAdvertise)})
	}
	if len(splitList(*webhookURLs)) > 0 {
		server.LogEvent("webhooks_enabled", map[string]any{"urls": len(splitList(*webhookURLs)), "signed": *webhookSecret != ""})
	}
	mux := http.NewServeMux()
	mux.Handle("/ws", hub.WSHandler(hub.ServeWS))
	mux.HandleFunc("/route", hub.ServeRoute)
	mux.Handle("/stats", hub.AdminHandler(hub.ServeStats))
	mux.Handle("/metrics", hub.AdminHandler(hub.ServeMetrics))
	mux.Handle("/cluster/event", hub.ClusterHandler(hub.ServeClusterEvent))
	mux.Handle("/cluster/digest", hub.ClusterHandler(hub.ServeClusterDigest))
	mux.Handle("/admin", hub.AdminHandler(server.BodyLimit(hub.ServeAdminUI, 1<<20)))
	mux.Handle("/admin/app.css", hub.AdminHandler(server.BodyLimit(hub.ServeAdminCSS, 1<<20)))
	mux.Handle("/admin/app.js", hub.AdminHandler(server.BodyLimit(hub.ServeAdminJS, 1<<20)))
	mux.Handle("/admin/api/rooms", hub.AdminHandler(server.BodyLimit(hub.ServeAdminRooms, 1<<20)))
	mux.Handle("/admin/api/rooms/", hub.AdminHandler(server.BodyLimit(hub.ServeAdminRoomAction, 1<<20)))
	registerHealthRoutes(mux, hub)
	// Demo helper: list non-loopback IPv4 addresses so the share UI can offer
	// phone-friendly URLs when the page was opened via localhost.
	mux.HandleFunc("/demo/lan", func(w http.ResponseWriter, _ *http.Request) {
		type lanResponse struct {
			Addresses []string `json:"addresses"`
		}
		resp := lanResponse{Addresses: []string{}}
		// Only enumerate interface addresses for loopback binds. A public
		// server must not disclose its private network topology to any
		// unauthenticated visitor; the share UI hides the empty list.
		if !publicBind(*addr) {
			ifaces, err := net.Interfaces()
			if err == nil {
				for _, iface := range ifaces {
					if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
						continue
					}
					addrs, addErr := iface.Addrs()
					if addErr != nil {
						continue
					}
					for _, a := range addrs {
						var ip net.IP
						switch v := a.(type) {
						case *net.IPNet:
							ip = v.IP
						case *net.IPAddr:
							ip = v.IP
						}
						if ip4 := ip.To4(); ip4 != nil && !ip4.IsLoopback() {
							resp.Addresses = append(resp.Addresses, ip4.String())
						}
					}
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(resp)
	})
	// Serve the client SDK at /sdk/ so the demo can import it with an absolute
	// path regardless of where the static root is.
	// Only allowed file types are served: .js, .mjs, .cjs, .map, .d.ts, .css.
	// Directories, symlinks, dotfiles and disallowed extensions are rejected.
	if _, err := os.Stat(*sdk); err == nil {
		mux.Handle("/sdk/", server.WithCacheControl(http.StripPrefix("/sdk/", http.FileServer(server.SafeSDKFS(*sdk))), "public, max-age=300"))
	}
	if _, err := os.Stat(*static); err == nil {
		mux.Handle("/", server.WithCacheControl(http.FileServer(server.NoDirListFS(*static)), "public, max-age=300"))
		server.LogEvent("serving_demo", map[string]any{"dir": *static})
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.TracingMiddleware(server.GzipMiddleware(server.RecoverMiddleware(server.RejectSDKTraversal(mux)))),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	if *tlsCert != "" {
		srv.TLSConfig = &tls.Config{MinVersion: tlsMinVersion}
	}

	// Graceful shutdown: mark unready immediately, drain HTTP connections, then
	// flush rooms, store, and traces on SIGINT/SIGTERM before main exits.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)

	scheme := "http"
	if *tlsCert != "" {
		scheme = "https"
	}
	server.LogEvent("startup", map[string]any{"version": version.String(), "addr": *addr, "scheme": scheme, "websocket": "/ws?room=ID"})
	printStartupBanner(scheme, *addr, *static, *data, *secret != "", secretGenerated)
	var traceShutdown func(context.Context) error
	if tracerProvider != nil {
		traceShutdown = tracerProvider.Shutdown
	}
	serveErr := serveWithShutdown(srv, hub, st, traceShutdown, *shutdownTimeout, sig, func() error {
		if *tlsCert != "" {
			versionName := "1.3"
			if tlsMinVersion == tls.VersionTLS12 {
				versionName = "1.2"
			}
			server.LogEvent("tls_enabled", map[string]any{"cert": *tlsCert, "min_version": versionName})
			return srv.ListenAndServeTLS(*tlsCert, *tlsKey)
		}
		return srv.ListenAndServe()
	})
	if serveErr != nil {
		log.Fatal(serveErr)
	}
}

func serveWithShutdown(
	srv *http.Server,
	hub *server.Hub,
	st store.Store,
	traceShutdown func(context.Context) error,
	shutdownTimeout time.Duration,
	sig <-chan os.Signal,
	serve func() error,
) error {
	shutdownDone := make(chan struct{})
	stopWatch := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		select {
		case _, ok := <-sig:
			if !ok {
				return
			}
		case <-stopWatch:
			return
		}
		server.LogEvent("shutdown_start", map[string]any{"addr": srv.Addr})
		hub.MarkClosing()
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			server.LogEvent("http_shutdown_error", map[string]any{"error": err.Error()})
		}
		if err := hub.Shutdown(ctx); err != nil {
			server.LogEvent("hub_shutdown_error", map[string]any{"error": err.Error()})
		}
		if st != nil {
			_ = st.Close()
		}
		if traceShutdown != nil {
			_ = traceShutdown(ctx)
		}
	}()

	err := serve()
	close(stopWatch)
	if err != nil && err != http.ErrServerClosed {
		<-shutdownDone
		return err
	}
	<-shutdownDone
	return nil
}

// printStartupBanner writes the human-readable "what do I do now" summary to
// stderr; the structured JSON log stays machine-only.
func printStartupBanner(scheme, addr, staticDir, dataDir string, authOn, secretGenerated bool) {
	base := displayURL(scheme, addr)
	fmt.Fprintf(os.Stderr, "%s listening on %s\n", version.String(), base)
	if _, err := os.Stat(staticDir); err == nil {
		if authOn {
			hint := "syncwell -mint demo"
			if secretGenerated {
				hint = "syncwell -secret <secret printed above> -mint demo"
			}
			fmt.Fprintf(os.Stderr, "  demos:    %s/ — room token required; mint one: %s\n", base, hint)
		} else {
			fmt.Fprintf(os.Stderr, "  demos:    %s/ — open in two windows to collaborate (no token needed)\n", base)
		}
	} else {
		fmt.Fprintf(os.Stderr, "  demos:    not served (no %q directory)\n", staticDir)
	}
	if dataDir == "" {
		fmt.Fprintf(os.Stderr, "  storage:  in-memory — pass -data DIR (or SYNCWELL_DATA) to survive restarts\n")
	} else {
		fmt.Fprintf(os.Stderr, "  storage:  %s\n", dataDir)
	}
}

// displayURL renders a browser-friendly URL for addr: empty and wildcard hosts
// become localhost so the printed link is clickable.
func displayURL(scheme, addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return scheme + "://" + addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" || strings.EqualFold(host, "localhost") {
		host = "localhost"
	}
	return scheme + "://" + net.JoinHostPort(host, port)
}

func configureRedisOptions(rawURL string) (*redis.Options, error) {
	options, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	if options.DialTimeout == 0 {
		options.DialTimeout = 3 * time.Second
	}
	if options.ReadTimeout == 0 {
		options.ReadTimeout = 2 * time.Second
	}
	if options.WriteTimeout == 0 {
		options.WriteTimeout = 2 * time.Second
	}
	if options.PoolSize == 0 {
		options.PoolSize = 32
	}
	if options.MinIdleConns == 0 {
		options.MinIdleConns = 4
	}
	if options.PoolTimeout == 0 {
		options.PoolTimeout = 3 * time.Second
	}
	return options, nil
}

func registerHealthRoutes(mux *http.ServeMux, hub *server.Hub) {
	healthHandler := func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}
	mux.HandleFunc("/healthz", healthHandler)
	mux.HandleFunc("/livez", healthHandler)
	mux.HandleFunc("/readyz", hub.ServeReady)
}

type envLoader struct {
	errs []error
}

func (l *envLoader) record(err error) {
	if err != nil {
		l.errs = append(l.errs, err)
	}
}

func (l *envLoader) Err() error {
	return errors.Join(l.errs...)
}

func (l *envLoader) Float(key string, def float64) float64 {
	v, err := parseEnvFloat(key, def)
	l.record(err)
	return v
}

func (l *envLoader) Int(key string, def int) int {
	v, err := parseEnvInt(key, def)
	l.record(err)
	return v
}

func (l *envLoader) Int64(key string, def int64) int64 {
	v, err := parseEnvInt64(key, def)
	l.record(err)
	return v
}

func (l *envLoader) Duration(key string, def time.Duration) time.Duration {
	v, err := parseEnvDuration(key, def)
	l.record(err)
	return v
}

func (l *envLoader) Bool(key string, def bool) bool {
	v, err := parseEnvBool(key, def)
	l.record(err)
	return v
}

func envOr(key, def string) string {
	noteEnv(key)
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseEnvFloat(key string, def float64) (float64, error) {
	noteEnv(key)
	raw := os.Getenv(key)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: expected number", key, raw)
	}
	return v, nil
}

func parseEnvInt(key string, def int) (int, error) {
	noteEnv(key)
	raw := os.Getenv(key)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: expected integer", key, raw)
	}
	return v, nil
}

func parseEnvInt64(key string, def int64) (int64, error) {
	noteEnv(key)
	raw := os.Getenv(key)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: expected int64", key, raw)
	}
	return v, nil
}

func parseEnvDuration(key string, def time.Duration) (time.Duration, error) {
	noteEnv(key)
	raw := os.Getenv(key)
	if raw == "" {
		return def, nil
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: expected duration", key, raw)
	}
	return v, nil
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func parseEnvBool(key string, def bool) (bool, error) {
	noteEnv(key)
	raw := os.Getenv(key)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid %s=%q: expected boolean", key, raw)
	}
	return v, nil
}

// publicBind reports whether addr accepts connections from outside this host.
// Wildcard and non-loopback hosts are public; loopback is safe for local dev.
func publicBind(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return true
	}
	if host == "0.0.0.0" || host == "::" {
		return true
	}
	if strings.EqualFold(host, "localhost") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return !ip.IsLoopback()
	}
	return true
}

func randomSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func validateAuthStartup(requireAuth, trustProxy, insecure bool, secret string, hasOIDC bool) error {
	if requireAuth && secret == "" && !hasOIDC {
		return fmt.Errorf("-require-auth is set but no room authentication is configured; set -secret/SYNCWELL_SECRET or -oidc-issuer")
	}
	if trustProxy && !insecure && secret == "" && !hasOIDC {
		return fmt.Errorf("-trust-proxy requires room authentication (-secret/SYNCWELL_SECRET or -oidc-issuer) unless -insecure is set")
	}
	return nil
}

// secretFingerprint returns a short SHA-256 prefix for correlating log lines
// without exposing the credential itself.
func secretFingerprint(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:8])
}
