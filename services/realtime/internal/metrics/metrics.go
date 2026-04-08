// Package metrics exposes Prometheus metrics for the realtime service.
// Use low-cardinality labels only (no session_id / user_id in labels).
package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	ActiveConnections = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_ws_active_connections",
		Help: "Current WebSocket connections.",
	})
	MessagesTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "realtime_ws_messages_total",
			Help: "WebSocket messages processed.",
		},
		[]string{"direction"},
	)
	MessagesDropped = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "realtime_ws_messages_dropped_total",
			Help: "Messages dropped due to backpressure.",
		},
		[]string{"reason"},
	)
	ClientInboundDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_ws_client_inbound_dropped_total",
		Help: "Inbound messages dropped by per-connection token bucket.",
	})
	SignalInboundDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_ws_signal_inbound_dropped_total",
		Help: "signal.* messages dropped by per-connection signaling token bucket.",
	})
	SignalForwarded = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "realtime_ws_signal_forwarded_total",
			Help: "signal.* frames proxied to SFU control API by kind (offer/answer/ice).",
		},
		[]string{"kind"},
	)
	SignalForwardErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "realtime_ws_signal_forward_errors_total",
			Help: "Failures proxying signaling to SFU (resolve, generation, forward, order).",
		},
		[]string{"phase"},
	)
	SignalICEDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_ws_signal_ice_dropped_total",
		Help: "signal.ice dropped by dedicated ICE rate limiter.",
	})
	SignalGenerationMismatch = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_ws_signal_generation_mismatch_total",
		Help: "Client SFU generation did not match allocator after refresh.",
	})
	SFUCallErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "realtime_sfu_call_errors_total",
			Help: "SFU adapter failures by client error code.",
		},
		[]string{"code"},
	)
	SignalForwardLatencyMs = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "realtime_signal_forward_latency_ms",
			Help:    "Time to complete SFU forward (including optional stale retry).",
			Buckets: prometheus.ExponentialBuckets(2, 2, 14),
		},
		[]string{"outcome"},
	)
	RoomMessagesDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_room_messages_dropped_total",
		Help: "Messages dropped by per-room token bucket.",
	})
	RoomControlMessagesDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_room_control_messages_dropped_total",
		Help: "control.* messages dropped by per-room control token bucket.",
	})
	PodMessagesDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_pod_messages_dropped_total",
		Help: "Messages dropped by per-process global token bucket.",
	})
	// RoomMessageDropRate: estimated drops/sec over the last GC tick (SLO / alerting).
	RoomMessageDropRate = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_room_message_drop_rate",
		Help: "Rolling per-second rate of per-room token-bucket drops (window = hub GC tick).",
	})
	RoomMessageDropRateEWMA = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_room_message_drop_rate_ewma",
		Help: "EWMA (~60s) of per-room drop rate (per second).",
	})
	RedisPublishTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_publish_total",
		Help: "Redis publish attempts (worker).",
	})
	RedisPublishDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_publish_dropped_total",
		Help: "Non-blocking publish queue full; fell back to local broadcast.",
	})
	RedisPublishStaleDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_publish_stale_dropped_total",
		Help: "Publish jobs dropped after exceeding max queue age.",
	})
	RedisPublishSoftFairnessLocal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_publish_soft_fairness_local_total",
		Help: "Redis publish skipped (soft per-room quota); message sent via local broadcast only.",
	})
	RedisPublishBreakerShortCircuit = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_publish_breaker_short_circuit_total",
		Help: "Publish skipped because circuit breaker open (local broadcast only).",
	})
	RedisPublishBreakerProbeBusy = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_publish_breaker_probe_busy_total",
		Help: "Publish skipped: half-open probe already in flight by another worker.",
	})
	RedisPublishInflightFull = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_publish_inflight_full_total",
		Help: "Publish skipped: in-flight concurrency cap (local fallback).",
	})
	RedisPublishBreakerOpen = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_redis_publish_breaker_open",
		Help: "1 if Redis publish circuit breaker is open, else 0.",
	})
	RedisSubDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_subscriber_dropped_total",
		Help: "Hub redis fan-out channel full (subscriber path non-blocking).",
	})
	RedisSubCtrlDropped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_subscriber_ctrl_dropped_total",
		Help: "High-priority control lane from Redis subscriber overflowed.",
	})
	RedisSubQueueDepth = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_redis_sub_queue_len",
		Help: "Combined depth of subscriber→forwarder queues (ctrl+normal).",
	})
	RedisSubLagMs = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_redis_sub_lag_ms",
		Help: "Approximate delivery lag (ms) for last forwarded Redis message.",
	})
	RedisSubLagP50Ms = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_redis_sub_lag_p50_ms",
		Help: "Rolling p50 subscriber delivery lag (ms) from Redis forwarder.",
	})
	RedisSubLagP95Ms = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_redis_sub_lag_p95_ms",
		Help: "Rolling p95 subscriber delivery lag (ms) from Redis forwarder.",
	})
	RedisDedupeSkipped = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_dedupe_skipped_total",
		Help: "Duplicate Redis deliveries skipped.",
	})
	DedupeMapPruned = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_dedupe_map_pruned_total",
		Help: "Dedupe map size-based prune runs.",
	})
	SchemaValidationSampled = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "realtime_ws_schema_validation_total",
			Help: "Schema validation path (full vs envelope-only).",
		},
		[]string{"mode"},
	)
	RedisErrors = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_redis_errors_total",
		Help: "Redis operation failures.",
	})
	SlowClientsKicked = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_ws_slow_consumer_kick_total",
		Help: "Clients disconnected for slow consumer (outbound drops).",
	})
	// SlowConsumerKickRate: kicks/sec over the last GC tick.
	SlowConsumerKickRate = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_slow_consumer_kick_rate",
		Help: "Rolling per-second rate of slow-consumer kicks (window = hub GC tick).",
	})
	SlowConsumerKickRateEWMA = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_slow_consumer_kick_rate_ewma",
		Help: "EWMA (~60s) of slow-consumer kick rate (per second).",
	})
	KicksRateLimited = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_ws_kick_rate_limited_total",
		Help: "Slow-consumer kicks skipped due to global kick rate limit.",
	})
	KicksConcurrentLimited = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_ws_kick_concurrent_limited_total",
		Help: "Slow-consumer kicks skipped because concurrent kick cap was reached.",
	})
	UpgradeRejected = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_upgrade_rejected_total",
		Help: "WebSocket upgrades rejected (semaphore wait timeout or saturation).",
	})
	WSWriteErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "realtime_ws_write_errors_total",
			Help: "WebSocket write failures by classification.",
		},
		[]string{"reason"},
	)
	RegisterRejected = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "realtime_ws_register_rejected_total",
			Help: "Register rejected after admission (race on max connections).",
		},
		[]string{"reason"},
	)
	RoomsGCRemoved = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_rooms_gc_removed_total",
		Help: "Empty rooms removed after TTL.",
	})
	RealtimeNodeSaturation = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_node_saturation",
		Help: "Heuristic 0..1 load signal (EWMA-smoothed): max of publish queue fill, connection fill, normalized room drop EWMA.",
	})
	// NodeSaturationAutoscaleHigh: 1 when smoothed saturation > high threshold (scale-up hint). Steady band avoids flip-flop with AutoscaleLow.
	NodeSaturationAutoscaleHigh = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_node_saturation_autoscale_high",
		Help: "1 if realtime_node_saturation (EWMA) exceeds REALTIME_AUTOSCALE_SAT_HIGH (default 0.85), else 0.",
	})
	NodeSaturationAutoscaleLow = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_node_saturation_autoscale_low",
		Help: "1 if realtime_node_saturation (EWMA) is below REALTIME_AUTOSCALE_SAT_LOW (default 0.65), else 0.",
	})
	RedisSubLagP95AlertBreached = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "realtime_redis_sub_lag_p95_alert_breached",
		Help: "1 if rolling p95 subscriber lag (ms) exceeds REALTIME_REDIS_SUB_LAG_P95_ALERT_MS when that is set; else 0.",
	})
	ConnectionLifetimeReconnects = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_ws_connection_lifetime_reconnect_total",
		Help: "Connections closed to force periodic reconnect (max lifetime).",
	})
	// ReactionUsageTotal counts accepted reaction.send → reaction.received (product analytics).
	ReactionUsageTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "realtime_ws_reaction_usage_total",
		Help: "Accepted reaction.send messages (successful fan-out).",
	})
	// ReactionDroppedTotal: reason=dedupe|client_rate|room_rate|invalid|invalid_id|invalid_emoji
	ReactionDroppedTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "realtime_ws_reaction_dropped_total",
			Help: "Dropped or ignored reaction.send by reason (use with usage_total for drop rate in PromQL).",
		},
		[]string{"reason"},
	)
	// ReactionInterarrivalSeconds observes seconds between accepted reactions in the same room (hub-local).
	ReactionInterarrivalSeconds = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "realtime_ws_reaction_interarrival_seconds",
			Help:    "Seconds between consecutive accepted reactions in a room (approximates load; not global session rate).",
			Buckets: prometheus.ExponentialBuckets(0.01, 2, 16),
		},
	)
)

func init() {
	prometheus.MustRegister(
		ActiveConnections,
		MessagesTotal,
		MessagesDropped,
		ClientInboundDropped,
		SignalInboundDropped,
		SignalForwarded,
		SignalForwardErrors,
		SignalICEDropped,
		SignalGenerationMismatch,
		SFUCallErrors,
		SignalForwardLatencyMs,
		RoomMessagesDropped,
		RoomControlMessagesDropped,
		PodMessagesDropped,
		RoomMessageDropRate,
		RoomMessageDropRateEWMA,
		RedisPublishTotal,
		RedisPublishDropped,
		RedisPublishStaleDropped,
		RedisPublishSoftFairnessLocal,
		RedisPublishBreakerShortCircuit,
		RedisPublishBreakerProbeBusy,
		RedisPublishInflightFull,
		RedisPublishBreakerOpen,
		RedisSubDropped,
		RedisSubCtrlDropped,
		RedisSubQueueDepth,
		RedisSubLagMs,
		RedisSubLagP50Ms,
		RedisSubLagP95Ms,
		RedisDedupeSkipped,
		DedupeMapPruned,
		SchemaValidationSampled,
		RedisErrors,
		SlowClientsKicked,
		SlowConsumerKickRate,
		SlowConsumerKickRateEWMA,
		KicksRateLimited,
		KicksConcurrentLimited,
		UpgradeRejected,
		WSWriteErrors,
		RegisterRejected,
		RoomsGCRemoved,
		RealtimeNodeSaturation,
		NodeSaturationAutoscaleHigh,
		NodeSaturationAutoscaleLow,
		RedisSubLagP95AlertBreached,
		ConnectionLifetimeReconnects,
		ReactionUsageTotal,
		ReactionDroppedTotal,
		ReactionInterarrivalSeconds,
	)
}

// Handler serves /metrics.
func Handler() http.Handler {
	return promhttp.Handler()
}
