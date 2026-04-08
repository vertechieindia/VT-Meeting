// Package config loads REALTIME_* environment variables (12-factor).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Settings holds process configuration.
type Settings struct {
	Host string
	Port int

	JWTSecret               string
	JWTVerificationKeysJSON string
	JWTIssuer               string
	JWTAudience             string

	RedisURL string

	ContractSchemasDir string

	NodeID string

	ReadBufferSize  int
	WriteBufferSize int
	MaxMessageBytes int64
	ReadWait        time.Duration
	WriteWait       time.Duration
	PingPeriod      time.Duration
	PongWait        time.Duration
	// JWTRefreshWarnSeconds: before exp, send control.token refresh hint (read loop).
	JWTRefreshWarnSeconds int

	HubRegisterBuf  int
	HubIncomingBuf  int
	HubRedisBuf     int
	// RedisSubscriberQueue: bounded handoff Redis subscriber → forwarder → hub (drops when full).
	RedisSubscriberQueue int
	// RedisSubscriberCtrlQueue: high-priority lane for control.* fanout (small buffer).
	RedisSubscriberCtrlQueue int
	ClientSendBuf   int
	MaxConnections  int
	// MaxConcurrentUpgrades limits simultaneous WebSocket handshakes (connection storms).
	MaxConcurrentUpgrades int
	// UpgradeAcquireWaitMs: max wait for upgrade semaphore before 503.
	UpgradeAcquireWaitMs int
	MaxUsersPerRoom int
	ClientMsgPerSec int
	RoomMsgPerSec   int
	// RoomReactionPerSec / RoomReactionBurst: token bucket for reaction.send only (0 = disabled).
	RoomReactionPerSec int
	RoomReactionBurst  float64
	// RoomControlMsgPerSec: extra per-room cap for control.* only; 0 = disabled (same as room limit only).
	RoomControlMsgPerSec int
	// PodMsgPerSec / PodMsgBurst: global per-process message budget (all rooms); 0 = disabled.
	PodMsgPerSec  int
	PodMsgBurst   int
	// PodControlReserveFraction: fraction of global bucket reserved for control.* (e.g. 0.08 = 8%).
	PodControlReserveFraction float64
	// Inbound per WebSocket (token bucket); stricter than ClientMsgPerSec for abuse control.
	ClientInboundPerSec  float64
	ClientInboundBurst   float64
	MaxDedupeEntries     int
	DedupePruneFraction  float64
	// DedupeMaxPrunePerTick caps work per dedupeSeen + periodic GC (no full-map sort on hot path).
	DedupeMaxPrunePerTick int
	RedisPublishWorkers   int
	// RedisPublishMaxRetries: retries after transient Redis errors (with backoff); then local fallback.
	RedisPublishMaxRetries int
	RedisPublishBackoffMinMs int
	RedisPublishBackoffMaxMs int
	// Redis publish circuit breaker (per pod): trip on high error rate, then short-circuit to local broadcast.
	RedisPublishBreakerCooldownSeconds int
	// RedisPublishBreakerCooldownJitterSeconds: extra random 0..N seconds on each breaker open (desync pod recovery).
	RedisPublishBreakerCooldownJitterSeconds int
	RedisPublishBreakerWindowSeconds     int
	RedisPublishBreakerMinSamples        int
	RedisPublishBreakerFailureRatio      float64
	KicksPerSecMax       float64
	// KickConcurrentMax caps concurrent slow-consumer disconnect goroutines per pod.
	KickConcurrentMax int
	EmptyRoomTTLSeconds  int
	// EmptyRoomChurnCooldownSeconds: extra wait after empty-before-delete to absorb reconnect churn.
	EmptyRoomChurnCooldownSeconds int
	// RoomGCTickSeconds: how often the hub scans for empty rooms past TTL.
	RoomGCTickSeconds int
	// HubGCBudgetMs: max time spent on dedupe/room GC per tick (approximate).
	HubGCBudgetMs int
	// DedupeMessageIDMaxBytes: max stored bytes for client message_id in dedupe keys.
	DedupeMessageIDMaxBytes int

	// SchemaFullValidationSample is 0.0–1.0 fraction of messages that run full JSON Schema (after envelope check).
	SchemaFullValidationSample float64
	// RedisPublishQueue is bounded async publish queue; when full, degrade to local broadcast.
	RedisPublishQueue int
	// RedisPublishMaxQueueAgeMs: drop queued publish jobs older than this (0 = disabled).
	RedisPublishMaxQueueAgeMs int
	// RedisPublishMaxInflight caps concurrent publish jobs (per process); 0 = workers*2.
	RedisPublishMaxInflight int
	// RoomRedisPublishSoftPerSec: soft per-room cap for enqueueing async Redis publishes; excess → local broadcast. 0 = off.
	RoomRedisPublishSoftPerSec float64
	// RoomRedisPublishFloorPerSec: when soft quota is on, guarantees this many Redis publish enqueues/sec per room (anti-starvation). 0 = off.
	RoomRedisPublishFloorPerSec float64
	// DedupeTTL is how long a Redis dedupe key is remembered (seconds).
	DedupeTTLSeconds int
	// SlowConsumerDropThreshold: consecutive outbound drops before disconnect (Policy Violation).
	SlowConsumerDropThreshold int
	// MaxConnectionLifetimeMinutes: force reconnect after this many minutes (0 = disabled).
	MaxConnectionLifetimeMinutes int
	// BaggageMaxBytes / BaggageMaxKeyBytes / BaggageMaxValueBytes: W3C baggage sanitization limits.
	BaggageMaxBytes    int
	BaggageMaxKeyBytes int
	BaggageMaxValueBytes int
	// AuditLogSampleRate: fraction [0,1] of room_created / client_joined / client_left audit logs (1 = all).
	AuditLogSampleRate float64
	// AuditLogSampleRateAdaptive: under load (EWMA node saturation), multiply effective sample rate down.
	AuditLogSampleRateAdaptive bool
	// AutoscaleSatHigh / AutoscaleSatLow: bands for autoscale hints (see node_saturation_autoscale_* metrics). Defaults 0.85 / 0.65.
	AutoscaleSatHigh float64
	AutoscaleSatLow  float64
	// RedisSubLagP95AlertMs: if >0, expose breach gauge when rolling p95 lag exceeds this (ms).
	RedisSubLagP95AlertMs int

	// SFUControlAPIURL: base URL for Go-proxied WebRTC signaling (HTTP); empty disables signal.* forwarding.
	SFUControlAPIURL string
	// SFUSessionCacheTTLSeconds: TTL for in-process cache of Redis {session_id}:sfu_node lookups.
	SFUSessionCacheTTLSeconds int
	// SignalInboundPerSec / SignalInboundBurst: per-connection token bucket for signal.offer/answer (not ICE).
	SignalInboundPerSec  float64
	SignalInboundBurst   float64
	// SignalIceMaxPerSec / SignalIceBurst: per-connection limit for signal.ice only.
	SignalIceMaxPerSec float64
	SignalIceBurst     float64
	// SignalMaxBytes: max inbound WebSocket frame size for signal.* (envelope), except offer when SignalMaxBytesOffer is set.
	SignalMaxBytes int
	// SignalMaxBytesOffer: optional larger cap for signal.offer only (0 = use SignalMaxBytes).
	SignalMaxBytesOffer int
	// SFUForwardTimeoutMs: legacy single-attempt ceiling; prefer SFUForwardAttemptMs × 2 + buffer for stale retry.
	SFUForwardTimeoutMs int
	// SFUForwardAttemptMs: per-attempt HTTP deadline toward SFU (two attempts + buffer for one stale-cache retry).
	SFUForwardAttemptMs int
	// SFUForwardBudgetBufferMs: added to 2× attempt budget so a slow first attempt cannot consume the whole window.
	SFUForwardBudgetBufferMs int
	// SFUNodePenaltySeconds: base penalty if SFUNodePenaltyBaseSeconds is unset (backward compatible).
	SFUNodePenaltySeconds int
	// SFUNodePenaltyBaseSeconds: first failure scales exponentially from this base (seconds).
	SFUNodePenaltyBaseSeconds int
	// SFUNodePenaltyMaxSeconds: cap for exponential node penalty (seconds).
	SFUNodePenaltyMaxSeconds int
	// SignalOfferMaxAttempts: max signal.offer attempts per SignalOfferRetryWindowSeconds (0 = default 3).
	SignalOfferMaxAttempts int
	// SignalOfferRetryWindowSeconds: sliding window for offer attempt cap (0 = default 5s).
	SignalOfferRetryWindowSeconds int
	// SignalAllowTrickleBeforeAnswer: if true, allow signal.ice after offer is forwarded but before answer SDP (default false).
	SignalAllowTrickleBeforeAnswer bool
	// MediaReconnectDedupeMs: minimum interval between outbound media.reconnect_required for the same client (0 = off).
	MediaReconnectDedupeMs int
	// MediaReconnectMaxPerMinute: max media.reconnect_required frames per client per rolling minute (0 = unlimited).
	MediaReconnectMaxPerMinute int
	// SFUStaleRetryJitterMinMs / SFUStaleRetryJitterMaxMs: sleep before stale-cache retry forward (0 = no jitter).
	SFUStaleRetryJitterMinMs int
	SFUStaleRetryJitterMaxMs int
	// SignalIcePerIPPerSec / SignalIcePerIPBurst: shared per-source-IP limit for signal.ice (0 = disabled).
	SignalIcePerIPPerSec float64
	SignalIcePerIPBurst  float64

	MetricsEnabled bool
}

// Load reads REALTIME_* and VT_CONTRACT_SCHEMAS_DIR.
func Load() (Settings, error) {
	host := getenv("REALTIME_HOST", "0.0.0.0")
	port, err := strconv.Atoi(getenv("REALTIME_PORT", "8080"))
	if err != nil {
		return Settings{}, fmt.Errorf("REALTIME_PORT: %w", err)
	}
	jwtSecret := strings.TrimSpace(os.Getenv("REALTIME_JWT_SECRET"))
	if jwtSecret == "" {
		jwtSecret = strings.TrimSpace(os.Getenv("API_JWT_SECRET_KEY"))
	}
	issuer := getenv("REALTIME_JWT_ISSUER", getenv("API_JWT_ISSUER", "vt-meeting-api-dev"))
	aud := getenv("REALTIME_JWT_AUDIENCE", getenv("API_JWT_AUDIENCE_ACCESS", "api"))

	readWait, err := parseDuration("REALTIME_WS_READ_WAIT", 60*time.Second)
	if err != nil {
		return Settings{}, err
	}
	writeWait, err := parseDuration("REALTIME_WS_WRITE_WAIT", 10*time.Second)
	if err != nil {
		return Settings{}, err
	}
	pongWait, err := parseDuration("REALTIME_WS_PONG_WAIT", 60*time.Second)
	if err != nil {
		return Settings{}, err
	}
	pingPeriod, err := parseDuration("REALTIME_WS_PING_PERIOD", (pongWait*9)/10)
	if err != nil {
		return Settings{}, err
	}

	sample := getenvFloat64("REALTIME_SCHEMA_FULL_SAMPLE", 1.0)
	if sample > 1 {
		sample = 1
	}
	if sample < 0 {
		sample = 0
	}

	s := Settings{
		Host:                       host,
		Port:                       port,
		JWTSecret:                  jwtSecret,
		JWTVerificationKeysJSON:    strings.TrimSpace(os.Getenv("REALTIME_JWT_VERIFICATION_KEYS_JSON")),
		JWTIssuer:                  issuer,
		JWTAudience:                aud,
		RedisURL:                   strings.TrimSpace(os.Getenv("REALTIME_REDIS_URL")),
		ContractSchemasDir:         strings.TrimSpace(os.Getenv("VT_CONTRACT_SCHEMAS_DIR")),
		NodeID:                     strings.TrimSpace(os.Getenv("REALTIME_NODE_ID")),
		ReadBufferSize:             getenvInt("REALTIME_WS_READ_BUFFER", 1024),
		WriteBufferSize:            getenvInt("REALTIME_WS_WRITE_BUFFER", 1024),
		MaxMessageBytes:            int64(getenvInt("REALTIME_WS_MAX_MESSAGE_BYTES", 32768)),
		ReadWait:                   readWait,
		WriteWait:                  writeWait,
		PingPeriod:                 pingPeriod,
		PongWait:                   pongWait,
		JWTRefreshWarnSeconds:      getenvInt("REALTIME_JWT_REFRESH_WARN_SECONDS", 120),
		HubRegisterBuf:             getenvInt("REALTIME_HUB_REGISTER_BUF", 256),
		HubIncomingBuf:             getenvInt("REALTIME_HUB_INCOMING_BUF", 4096),
		HubRedisBuf:                getenvInt("REALTIME_HUB_REDIS_BUF", 4096),
		RedisSubscriberQueue:       getenvInt("REALTIME_REDIS_SUBSCRIBER_QUEUE", 0),
		RedisSubscriberCtrlQueue:   getenvInt("REALTIME_REDIS_SUBSCRIBER_CTRL_QUEUE", 256),
		ClientSendBuf:              getenvInt("REALTIME_CLIENT_SEND_BUF", 64),
		MaxConnections:             getenvInt("REALTIME_MAX_CONNECTIONS", 50000),
		MaxConcurrentUpgrades:      getenvInt("REALTIME_MAX_CONCURRENT_UPGRADES", 100),
		UpgradeAcquireWaitMs:       getenvInt("REALTIME_UPGRADE_ACQUIRE_WAIT_MS", 200),
		MaxUsersPerRoom:            getenvInt("REALTIME_MAX_USERS_PER_ROOM", 500),
		ClientMsgPerSec:            getenvInt("REALTIME_CLIENT_MSG_PER_SEC", 30),
		RoomMsgPerSec:              getenvInt("REALTIME_ROOM_MSG_PER_SEC", 2000),
		RoomReactionPerSec:         getenvInt("REALTIME_ROOM_REACTION_PER_SEC", 50),
		RoomReactionBurst:          getenvFloat64("REALTIME_ROOM_REACTION_BURST", 50),
		RoomControlMsgPerSec:       getenvInt("REALTIME_ROOM_CONTROL_MSG_PER_SEC", 0),
		PodMsgPerSec:               getenvInt("REALTIME_POD_MSG_PER_SEC", 0),
		PodMsgBurst:                getenvInt("REALTIME_POD_MSG_BURST", 0),
		PodControlReserveFraction:  getenvFloat64("REALTIME_POD_CONTROL_RESERVE_FRACTION", 0.08),
		ClientInboundPerSec:        getenvFloat64("REALTIME_CLIENT_INBOUND_PER_SEC", 10),
		ClientInboundBurst:         getenvFloat64("REALTIME_CLIENT_INBOUND_BURST", 4),
		MaxDedupeEntries:           getenvInt("REALTIME_DEDUPE_MAX_ENTRIES", 100_000),
		DedupePruneFraction:        getenvFloat64("REALTIME_DEDUPE_PRUNE_FRACTION", 0.2),
		DedupeMaxPrunePerTick:      getenvInt("REALTIME_DEDUPE_MAX_PRUNE_PER_TICK", 512),
		RedisPublishWorkers:        getenvInt("REALTIME_REDIS_PUBLISH_WORKERS", 3),
		RedisPublishMaxRetries:     getenvInt("REALTIME_REDIS_PUBLISH_MAX_RETRIES", 4),
		RedisPublishBackoffMinMs: getenvInt("REALTIME_REDIS_PUBLISH_BACKOFF_MIN_MS", 25),
		RedisPublishBackoffMaxMs: getenvInt("REALTIME_REDIS_PUBLISH_BACKOFF_MAX_MS", 750),
		RedisPublishBreakerCooldownSeconds: getenvInt("REALTIME_REDIS_PUBLISH_BREAKER_COOLDOWN_SECONDS", 20),
		RedisPublishBreakerCooldownJitterSeconds: getenvInt("REALTIME_REDIS_PUBLISH_BREAKER_COOLDOWN_JITTER_SECONDS", 5),
		RedisPublishBreakerWindowSeconds:   getenvInt("REALTIME_REDIS_PUBLISH_BREAKER_WINDOW_SECONDS", 20),
		RedisPublishBreakerMinSamples:      getenvInt("REALTIME_REDIS_PUBLISH_BREAKER_MIN_SAMPLES", 8),
		RedisPublishBreakerFailureRatio:    getenvFloat64("REALTIME_REDIS_PUBLISH_BREAKER_FAILURE_RATIO", 0.5),
		KicksPerSecMax:             getenvFloat64("REALTIME_KICKS_PER_SEC_MAX", 20),
		KickConcurrentMax:          getenvInt("REALTIME_KICK_CONCURRENT_MAX", 64),
		EmptyRoomTTLSeconds:        getenvInt("REALTIME_EMPTY_ROOM_TTL_SECONDS", 45),
		EmptyRoomChurnCooldownSeconds: getenvInt("REALTIME_EMPTY_ROOM_CHURN_COOLDOWN_SECONDS", 10),
		RoomGCTickSeconds:          getenvInt("REALTIME_ROOM_GC_TICK_SECONDS", 5),
		HubGCBudgetMs:              getenvInt("REALTIME_HUB_GC_BUDGET_MS", 8),
		DedupeMessageIDMaxBytes:    getenvInt("REALTIME_DEDUPE_MESSAGE_ID_MAX_BYTES", 128),
		SchemaFullValidationSample: sample,
		RedisPublishQueue:          getenvInt("REALTIME_REDIS_PUBLISH_QUEUE", 256),
		RedisPublishMaxQueueAgeMs: getenvInt("REALTIME_REDIS_PUBLISH_MAX_QUEUE_AGE_MS", 0),
		RedisPublishMaxInflight:    getenvInt("REALTIME_REDIS_PUBLISH_MAX_INFLIGHT", 0),
		RoomRedisPublishSoftPerSec: getenvFloat64("REALTIME_ROOM_REDIS_PUBLISH_SOFT_PER_SEC", 0),
		RoomRedisPublishFloorPerSec: getenvFloat64("REALTIME_ROOM_REDIS_PUBLISH_FLOOR_PER_SEC", 0),
		DedupeTTLSeconds:           getenvInt("REALTIME_REDIS_DEDUPE_TTL_SECONDS", 30),
		SlowConsumerDropThreshold: getenvInt("REALTIME_SLOW_CONSUMER_DROP_THRESHOLD", 50),
		MaxConnectionLifetimeMinutes: getenvInt("REALTIME_MAX_CONNECTION_LIFETIME_MINUTES", 0),
		BaggageMaxBytes:              getenvInt("REALTIME_BAGGAGE_MAX_BYTES", 512),
		BaggageMaxKeyBytes:           getenvInt("REALTIME_BAGGAGE_MAX_KEY_BYTES", 64),
		BaggageMaxValueBytes:         getenvInt("REALTIME_BAGGAGE_MAX_VALUE_BYTES", 128),
		AuditLogSampleRate:           getenvFloat64("REALTIME_AUDIT_LOG_SAMPLE_RATE", 1.0),
		AuditLogSampleRateAdaptive:   getenvBool("REALTIME_AUDIT_LOG_SAMPLE_ADAPTIVE", false),
		AutoscaleSatHigh:             getenvFloat64("REALTIME_AUTOSCALE_SAT_HIGH", 0.85),
		AutoscaleSatLow:              getenvFloat64("REALTIME_AUTOSCALE_SAT_LOW", 0.65),
		RedisSubLagP95AlertMs:        getenvInt("REALTIME_REDIS_SUB_LAG_P95_ALERT_MS", 0),
		SFUControlAPIURL:             strings.TrimSpace(os.Getenv("REALTIME_SFU_CONTROL_API_URL")),
		SFUSessionCacheTTLSeconds:    getenvInt("REALTIME_SFU_SESSION_CACHE_TTL_SECONDS", 45),
		SignalInboundPerSec:          getenvFloat64("REALTIME_SIGNAL_INBOUND_PER_SEC", 40),
		SignalInboundBurst:           getenvFloat64("REALTIME_SIGNAL_INBOUND_BURST", 80),
		SignalIceMaxPerSec:           getenvFloat64("REALTIME_SIGNAL_ICE_MAX_PER_SEC", 25),
		SignalIceBurst:               getenvFloat64("REALTIME_SIGNAL_ICE_BURST", 50),
		SignalMaxBytes:               getenvInt("REALTIME_SIGNAL_MAX_BYTES", 65536),
		SignalMaxBytesOffer:          getenvInt("REALTIME_SIGNAL_MAX_BYTES_OFFER", 0),
		SFUForwardTimeoutMs:          getenvInt("REALTIME_SFU_FORWARD_TIMEOUT_MS", 2000),
		SFUForwardAttemptMs:          getenvInt("REALTIME_SFU_FORWARD_ATTEMPT_MS", 0),
		SFUForwardBudgetBufferMs:     getenvInt("REALTIME_SFU_FORWARD_BUDGET_BUFFER_MS", 50),
		SFUNodePenaltySeconds:        getenvInt("REALTIME_SFU_NODE_PENALTY_SECONDS", 15),
		SFUNodePenaltyBaseSeconds:    getenvInt("REALTIME_SFU_NODE_PENALTY_BASE_SECONDS", 0),
		SFUNodePenaltyMaxSeconds:     getenvInt("REALTIME_SFU_NODE_PENALTY_MAX_SECONDS", 120),
		SignalOfferMaxAttempts:       getenvInt("REALTIME_SIGNAL_OFFER_MAX_ATTEMPTS", 0),
		SignalOfferRetryWindowSeconds: getenvInt("REALTIME_SIGNAL_OFFER_RETRY_WINDOW_SECONDS", 0),
		SignalAllowTrickleBeforeAnswer: getenvBool("REALTIME_SIGNAL_ALLOW_TRICKLE_BEFORE_ANSWER", false),
		MediaReconnectDedupeMs:       getenvInt("REALTIME_MEDIA_RECONNECT_DEDUPE_MS", 1500),
		MediaReconnectMaxPerMinute:   getenvInt("REALTIME_MEDIA_RECONNECT_MAX_PER_MINUTE", 5),
		SFUStaleRetryJitterMinMs:     getenvInt("REALTIME_SFU_STALE_RETRY_JITTER_MIN_MS", 50),
		SFUStaleRetryJitterMaxMs:     getenvInt("REALTIME_SFU_STALE_RETRY_JITTER_MAX_MS", 150),
		SignalIcePerIPPerSec:         getenvFloat64("REALTIME_SIGNAL_ICE_PER_IP_PER_SEC", 80),
		SignalIcePerIPBurst:          getenvFloat64("REALTIME_SIGNAL_ICE_PER_IP_BURST", 160),
		MetricsEnabled:             getenvBool("REALTIME_METRICS_ENABLED", true),
	}
	if s.NodeID == "" {
		s.NodeID = "local"
	}
	if s.RedisSubscriberQueue <= 0 {
		s.RedisSubscriberQueue = s.HubRedisBuf
	}
	if s.DedupeMaxPrunePerTick <= 0 {
		s.DedupeMaxPrunePerTick = 512
	}
	if s.KickConcurrentMax <= 0 {
		s.KickConcurrentMax = 64
	}
	if s.RedisSubscriberCtrlQueue <= 0 {
		s.RedisSubscriberCtrlQueue = 256
	}
	if s.MaxConcurrentUpgrades <= 0 {
		s.MaxConcurrentUpgrades = 100
	}
	if s.PodMsgBurst <= 0 && s.PodMsgPerSec > 0 {
		s.PodMsgBurst = s.PodMsgPerSec
	}
	if s.RedisPublishBreakerCooldownSeconds <= 0 {
		s.RedisPublishBreakerCooldownSeconds = 20
	}
	if s.RedisPublishBreakerWindowSeconds <= 0 {
		s.RedisPublishBreakerWindowSeconds = 20
	}
	if s.RedisPublishBreakerMinSamples <= 0 {
		s.RedisPublishBreakerMinSamples = 8
	}
	if s.RedisPublishBreakerFailureRatio <= 0 || s.RedisPublishBreakerFailureRatio >= 1 {
		s.RedisPublishBreakerFailureRatio = 0.5
	}
	if s.RedisPublishBreakerCooldownJitterSeconds < 0 {
		s.RedisPublishBreakerCooldownJitterSeconds = 0
	}
	if s.BaggageMaxBytes <= 0 {
		s.BaggageMaxBytes = 512
	}
	if s.BaggageMaxKeyBytes <= 0 {
		s.BaggageMaxKeyBytes = 64
	}
	if s.BaggageMaxValueBytes <= 0 {
		s.BaggageMaxValueBytes = 128
	}
	if s.AuditLogSampleRate > 1 {
		s.AuditLogSampleRate = 1
	}
	if s.AuditLogSampleRate < 0 {
		s.AuditLogSampleRate = 0
	}
	if s.RoomRedisPublishSoftPerSec < 0 {
		s.RoomRedisPublishSoftPerSec = 0
	}
	if s.RoomRedisPublishFloorPerSec < 0 {
		s.RoomRedisPublishFloorPerSec = 0
	}
	if s.AutoscaleSatHigh <= 0 || s.AutoscaleSatHigh > 1 {
		s.AutoscaleSatHigh = 0.85
	}
	if s.AutoscaleSatLow <= 0 || s.AutoscaleSatLow > 1 {
		s.AutoscaleSatLow = 0.65
	}
	if s.AutoscaleSatLow >= s.AutoscaleSatHigh {
		s.AutoscaleSatLow = 0.65
		s.AutoscaleSatHigh = 0.85
	}
	if s.RedisSubLagP95AlertMs < 0 {
		s.RedisSubLagP95AlertMs = 0
	}
	if s.SFUSessionCacheTTLSeconds <= 0 {
		s.SFUSessionCacheTTLSeconds = 45
	}
	if s.SignalInboundPerSec <= 0 {
		s.SignalInboundPerSec = 40
	}
	if s.SignalInboundBurst < 1 {
		s.SignalInboundBurst = 80
	}
	if s.SignalIceMaxPerSec <= 0 {
		s.SignalIceMaxPerSec = 25
	}
	if s.SignalIceBurst < 1 {
		s.SignalIceBurst = 50
	}
	if s.SignalMaxBytes <= 0 {
		s.SignalMaxBytes = 65536
	}
	if s.SFUForwardTimeoutMs <= 0 {
		s.SFUForwardTimeoutMs = 2000
	}
	if s.SFUForwardAttemptMs <= 0 {
		s.SFUForwardAttemptMs = s.SFUForwardTimeoutMs / 2
		if s.SFUForwardAttemptMs <= 0 {
			s.SFUForwardAttemptMs = 900
		}
	}
	if s.SFUForwardBudgetBufferMs < 0 {
		s.SFUForwardBudgetBufferMs = 0
	}
	if s.SFUNodePenaltyBaseSeconds <= 0 {
		if s.SFUNodePenaltySeconds > 0 {
			s.SFUNodePenaltyBaseSeconds = s.SFUNodePenaltySeconds
		} else {
			s.SFUNodePenaltyBaseSeconds = 15
		}
	}
	if s.SFUNodePenaltySeconds <= 0 {
		s.SFUNodePenaltySeconds = s.SFUNodePenaltyBaseSeconds
	}
	if s.SFUNodePenaltyMaxSeconds <= 0 {
		s.SFUNodePenaltyMaxSeconds = 120
	}
	if s.SignalOfferMaxAttempts <= 0 {
		s.SignalOfferMaxAttempts = 3
	}
	if s.SignalOfferRetryWindowSeconds <= 0 {
		s.SignalOfferRetryWindowSeconds = 5
	}
	if s.MediaReconnectDedupeMs < 0 {
		s.MediaReconnectDedupeMs = 0
	}
	if s.MediaReconnectMaxPerMinute < 0 {
		s.MediaReconnectMaxPerMinute = 0
	}
	if s.SFUStaleRetryJitterMaxMs < 0 {
		s.SFUStaleRetryJitterMaxMs = 0
	}
	if s.SFUStaleRetryJitterMinMs < 0 {
		s.SFUStaleRetryJitterMinMs = 0
	}
	if s.SFUStaleRetryJitterMaxMs > 0 && s.SFUStaleRetryJitterMaxMs < s.SFUStaleRetryJitterMinMs {
		s.SFUStaleRetryJitterMaxMs = s.SFUStaleRetryJitterMinMs
	}
	if s.SignalIcePerIPBurst < 1 && s.SignalIcePerIPPerSec > 0 {
		s.SignalIcePerIPBurst = 160
	}
	if s.PodControlReserveFraction < 0 {
		s.PodControlReserveFraction = 0
	}
	if s.PodControlReserveFraction > 0.5 {
		s.PodControlReserveFraction = 0.5
	}
	if s.UpgradeAcquireWaitMs <= 0 {
		s.UpgradeAcquireWaitMs = 200
	}
	if s.HubGCBudgetMs <= 0 {
		s.HubGCBudgetMs = 8
	}
	if s.DedupeMessageIDMaxBytes <= 0 {
		s.DedupeMessageIDMaxBytes = 128
	}
	if s.RedisPublishMaxInflight <= 0 {
		w := s.RedisPublishWorkers
		if w < 1 {
			w = 1
		}
		s.RedisPublishMaxInflight = w * 2
	}
	return s, nil
}

func getenv(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func getenvInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func getenvFloat64(key string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

func getenvBool(key string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return def
	}
	return v == "1" || v == "true" || v == "yes"
}

func parseDuration(key string, def time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return d, nil
}
