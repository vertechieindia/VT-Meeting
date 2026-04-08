package ws

// Allowed reaction payloads (strict whitelist; must match web UI buttons).
var allowedReactionEmojis = map[string]struct{}{
	"👍": {}, "👏": {}, "✋": {}, "❌": {}, "🎉": {},
}

func isAllowedReactionString(s string) bool {
	_, ok := allowedReactionEmojis[s]
	return ok
}
