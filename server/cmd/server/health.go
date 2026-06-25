package main

// 文件注释：本文件实现服务存活检查和就绪检查 HTTP 端点。
// 它用短超时探测数据库，并通过缓存减少 /readyz 在高频探测下的数据库压力。

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/multica-ai/multica/server/internal/migrations"
)

// readinessQuery counts how many of the binary's required migration versions
// are recorded as applied. We compare the count to the number of required
// versions rather than checking a single "latest" row, so a missing
// out-of-order migration (numbered below an already-applied later one) is
// detected instead of being masked by the later version's presence.
const readinessQuery = `SELECT COUNT(*) FROM schema_migrations WHERE version = ANY($1)`

const readinessCacheTTL = 3 * time.Second

type readinessDB interface {
	Ping(ctx context.Context) error
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type serverHealth struct {
	db                 readinessDB
	requiredMigrations []string
	initErr            error
	cacheTTL           time.Duration
	refreshMu          sync.Mutex
	cache              atomic.Pointer[cachedReadiness]
}

type cachedReadiness struct {
	response   readinessResponse
	statusCode int
	expiresAt  time.Time
}

type liveResponse struct {
	Status string `json:"status"`
}

type readinessResponse struct {
	Status string          `json:"status"`
	Checks readinessChecks `json:"checks"`
}

type readinessChecks struct {
	DB         string `json:"db"`
	Migrations string `json:"migrations"`
}

// 中文注释：newServerHealth 构造健康检查处理器所需状态。
// 它持有数据库连接池和就绪缓存，用于 /health 与 /readyz 端点。
func newServerHealth(pool *pgxpool.Pool) *serverHealth {
	requiredMigrations, err := migrations.AllVersions()
	return &serverHealth{
		db:                 pool,
		requiredMigrations: requiredMigrations,
		initErr:            err,
		cacheTTL:           readinessCacheTTL,
	}
}

// 中文注释：liveHandler 响应存活探针，只说明进程本身仍能处理 HTTP。
// 它不访问数据库，适合容器 liveness probe，避免依赖抖动导致进程被误杀。
func (h *serverHealth) liveHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, liveResponse{Status: "ok"})
}

// 中文注释：readyHandler 响应就绪探针，判断服务是否已经可以承接真实请求。
// 它把 readiness 的结构化结果写成 JSON，并用返回状态码告诉负载均衡是否放流量。
func (h *serverHealth) readyHandler(w http.ResponseWriter, r *http.Request) {
	resp, status := h.readiness(r.Context())
	writeJSON(w, status, resp)
}

// 中文注释：readiness 是就绪检查的缓存入口。
// 它优先复用短时间内的检查结果，缓存过期后才重新探测数据库。
func (h *serverHealth) readiness(parent context.Context) (readinessResponse, int) {
	if h.cacheTTL <= 0 {
		return h.computeReadiness(parent)
	}

	now := time.Now()
	if cached := h.loadCachedReadiness(now); cached != nil {
		return cached.response, cached.statusCode
	}

	h.refreshMu.Lock()
	defer h.refreshMu.Unlock()

	now = time.Now()
	if cached := h.loadCachedReadiness(now); cached != nil {
		return cached.response, cached.statusCode
	}

	resp, status := h.computeReadiness(parent)
	h.cache.Store(&cachedReadiness{
		response:   resp,
		statusCode: status,
		expiresAt:  now.Add(h.cacheTTL),
	})
	return resp, status
}

// 中文注释：loadCachedReadiness 尝试读取仍然有效的就绪检查缓存。
// 它用互斥锁保护缓存读写，避免并发探针重复打到数据库。
func (h *serverHealth) loadCachedReadiness(now time.Time) *cachedReadiness {
	cached := h.cache.Load()
	if cached == nil || !now.Before(cached.expiresAt) {
		return nil
	}
	return cached
}

// 中文注释：computeReadiness 真正执行就绪检查。
// 它用带超时的 context ping 数据库，并生成 HTTP 状态码与响应体。
func (h *serverHealth) computeReadiness(parent context.Context) (readinessResponse, int) {
	resp := readinessResponse{
		Status: "ok",
		Checks: readinessChecks{
			DB:         "ok",
			Migrations: "ok",
		},
	}

	if h.db == nil {
		resp.Status = "not_ready"
		resp.Checks.DB = "error"
		resp.Checks.Migrations = "unknown"
		return resp, http.StatusServiceUnavailable
	}

	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()

	if err := h.db.Ping(ctx); err != nil {
		resp.Status = "not_ready"
		resp.Checks.DB = "error"
		resp.Checks.Migrations = "unknown"
		return resp, http.StatusServiceUnavailable
	}

	if h.initErr != nil || len(h.requiredMigrations) == 0 {
		resp.Status = "not_ready"
		resp.Checks.Migrations = "error"
		return resp, http.StatusServiceUnavailable
	}

	var appliedCount int
	if err := h.db.QueryRow(ctx, readinessQuery, h.requiredMigrations).Scan(&appliedCount); err != nil {
		resp.Status = "not_ready"
		resp.Checks.Migrations = "error"
		return resp, http.StatusServiceUnavailable
	}

	// version is the schema_migrations PK, so each required version matches at
	// most one row; a count below the required total means at least one
	// migration this binary needs has not been applied.
	if appliedCount < len(h.requiredMigrations) {
		resp.Status = "not_ready"
		resp.Checks.Migrations = "out_of_date"
		return resp, http.StatusServiceUnavailable
	}

	return resp, http.StatusOK
}

// 中文注释：writeJSON 写出 JSON HTTP 响应。
// 它统一设置 Content-Type、状态码并编码响应体，是健康检查文件里的轻量 helper。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
