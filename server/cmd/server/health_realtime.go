package main

// 文件注释：本文件实现 realtime 指标端点的访问控制。
// 它允许本机直接访问，或要求外部请求携带正确 bearer token。

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"github.com/multica-ai/multica/server/internal/daemonws"
	"github.com/multica-ai/multica/server/internal/realtime"
)

// realtimeMetricsHandler returns the HTTP handler for /health/realtime.
//
// The endpoint exposes operational counters (per-event / per-scope sends,
// Redis relay state, etc.) that should not be reachable by anonymous public
// clients. See MUL-1342.
//
// Access policy:
//   - If token != "": require Authorization: Bearer <token>; reject other
//     callers with 401.
//   - If token == "": only allow direct loopback callers (127.0.0.1 / ::1)
//     with no forwarding headers; reject anything else with 404 so the
//     endpoint is not enumerable. This keeps local development workflows
//     working without configuration while ensuring the metrics surface is
//     not exposed on a public listener — including when the server sits
//     behind a reverse proxy (Caddy / Nginx) that terminates TLS on
//     localhost, in which case all requests would otherwise look like
//     loopback (see MUL-1342 review).
// 中文注释：realtimeMetricsHandler 构造 realtime 指标 HTTP handler。
// 它根据访问来源和 token 决定是否允许读取内部实时连接指标。
func realtimeMetricsHandler(token string) http.HandlerFunc {
	token = strings.TrimSpace(token)
	return func(w http.ResponseWriter, r *http.Request) {
		if token != "" {
			if !hasBearerToken(r, token) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		} else if !isDirectLoopbackRequest(r) {
			// Hide the endpoint from non-loopback callers (and from
			// proxied requests we cannot attribute) when no token is
			// configured. Returning 404 avoids advertising its
			// existence to remote scanners.
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		snapshot := realtime.M.Snapshot()
		snapshot["daemonws"] = daemonws.M.Snapshot()
		_ = json.NewEncoder(w).Encode(snapshot)
	}
}

// 中文注释：hasBearerToken 校验 Authorization 头中的 bearer token。
// 它用于保护指标端点，防止外部请求未授权读取内部运行状态。
func hasBearerToken(r *http.Request, want string) bool {
	auth := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(auth) <= len(prefix) || !strings.EqualFold(auth[:len(prefix)], prefix) {
		return false
	}
	got := strings.TrimSpace(auth[len(prefix):])
	if got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// 中文注释：isDirectLoopbackRequest 判断请求是否直接来自本机回环地址。
// 本机访问被视为运维探测路径，但带转发头的请求不会走这个放行分支。
func isDirectLoopbackRequest(r *http.Request) bool {
	// Any indication that the request was relayed by a proxy disqualifies
	// the loopback shortcut: behind Caddy/Nginx -> localhost:8080, public
	// callers would otherwise appear as 127.0.0.1 here. We deliberately do
	// NOT trust these headers to identify the real client — we only use
	// their presence as a "this is proxied, fail closed" signal.
	if hasForwardingHeader(r) {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if host == "" {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}

// 中文注释：hasForwardingHeader 检测请求是否经过代理转发。
// 它防止外部用户伪造 RemoteAddr 为 loopback 来绕过指标 token。
func hasForwardingHeader(r *http.Request) bool {
	for _, h := range []string{
		"X-Forwarded-For",
		"X-Forwarded-Host",
		"X-Forwarded-Proto",
		"X-Real-Ip",
		"Forwarded",
	} {
		if strings.TrimSpace(r.Header.Get(h)) != "" {
			return true
		}
	}
	return false
}
