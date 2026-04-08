package ws

import "strings"

// SanitizeBaggage limits W3C baggage (comma-separated key=value) for Redis fan-out: total size, per-key, and per-value.
func SanitizeBaggage(s string, maxTotal, maxKey, maxVal int) string {
	s = strings.TrimSpace(s)
	if maxTotal <= 0 {
		maxTotal = 512
	}
	if maxKey <= 0 {
		maxKey = 64
	}
	if maxVal <= 0 {
		maxVal = 128
	}
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		var k, v string
		if eq < 0 {
			k = truncateUTF8Bytes(part, maxKey)
			v = ""
		} else {
			k = truncateUTF8Bytes(strings.TrimSpace(part[:eq]), maxKey)
			v = truncateUTF8Bytes(strings.TrimSpace(part[eq+1:]), maxVal)
		}
		if k == "" {
			continue
		}
		if b.Len() > 0 {
			_ = b.WriteByte(',')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(v)
		if b.Len() >= maxTotal {
			return truncateUTF8Bytes(b.String(), maxTotal)
		}
	}
	out := b.String()
	if len(out) <= maxTotal {
		return out
	}
	return truncateUTF8Bytes(out, maxTotal)
}
