package handler

import (
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/auth"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func devAutoLoginEnabled() bool {
	return !isProductionEnv() && strings.EqualFold(strings.TrimSpace(os.Getenv("MULTICA_DEV_AUTO_LOGIN")), "true")
}

func devCookieSecure() bool {
	u, err := url.Parse(strings.TrimSpace(os.Getenv("FRONTEND_ORIGIN")))
	return err == nil && strings.EqualFold(u.Scheme, "https")
}

func devFrontendOrigin() string {
	origin := strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_ORIGIN")), "/")
	if origin == "" {
		return "http://localhost:3000"
	}
	return origin
}

func devEnv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func setDevWebCookies(w http.ResponseWriter, workspaceSlug string) {
	secure := devCookieSecure()
	expires := time.Now().Add(365 * 24 * time.Hour)
	http.SetCookie(w, &http.Cookie{
		Name:     "multica_logged_in",
		Value:    "1",
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60,
		Expires:  expires,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "last_workspace_slug",
		Value:    url.QueryEscape(workspaceSlug),
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60,
		Expires:  expires,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) DevAutoLogin(w http.ResponseWriter, r *http.Request) {
	if !devAutoLoginEnabled() {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	email := strings.ToLower(devEnv("MULTICA_DEV_AUTO_LOGIN_EMAIL", "dev@multica.local"))
	name := devEnv("MULTICA_DEV_AUTO_LOGIN_NAME", "Dev User")
	workspaceName := devEnv("MULTICA_DEV_AUTO_LOGIN_WORKSPACE", "Dev Workspace")
	workspaceSlug := strings.ToLower(devEnv("MULTICA_DEV_AUTO_LOGIN_WORKSPACE_SLUG", "dev"))

	if !workspaceSlugPattern.MatchString(workspaceSlug) || isReservedSlug(workspaceSlug) {
		writeError(w, http.StatusInternalServerError, "invalid dev workspace slug")
		return
	}

	tx, err := h.TxStarter.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start dev login")
		return
	}
	defer tx.Rollback(r.Context())

	qtx := h.Queries.WithTx(tx)
	user, err := qtx.GetUserByEmail(r.Context(), email)
	if err != nil {
		if !isNotFound(err) {
			writeError(w, http.StatusInternalServerError, "failed to load dev user")
			return
		}
		user, err = qtx.CreateUser(r.Context(), db.CreateUserParams{
			Name:  name,
			Email: email,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create dev user")
			return
		}
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE "user"
		   SET name = $2,
		       onboarded_at = COALESCE(onboarded_at, now()),
		       starter_content_state = COALESCE(starter_content_state, 'skipped_legacy'),
		       updated_at = now()
		 WHERE id = $1
	`, user.ID, name); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to mark dev user onboarded")
		return
	}
	user, err = qtx.GetUser(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload dev user")
		return
	}

	workspace, err := qtx.GetWorkspaceBySlug(r.Context(), workspaceSlug)
	if err != nil {
		if !isNotFound(err) {
			writeError(w, http.StatusInternalServerError, "failed to load dev workspace")
			return
		}
		workspace, err = qtx.CreateWorkspace(r.Context(), db.CreateWorkspaceParams{
			Name:        workspaceName,
			Slug:        workspaceSlug,
			Description: pgtype.Text{String: "Local development workspace", Valid: true},
			IssuePrefix: generateIssuePrefix(workspaceName),
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create dev workspace")
			return
		}
	}

	_, err = qtx.GetMemberByUserAndWorkspace(r.Context(), db.GetMemberByUserAndWorkspaceParams{
		UserID:      user.ID,
		WorkspaceID: workspace.ID,
	})
	if err != nil {
		if !isNotFound(err) {
			writeError(w, http.StatusInternalServerError, "failed to load dev membership")
			return
		}
		if _, err := qtx.CreateMember(r.Context(), db.CreateMemberParams{
			WorkspaceID: workspace.ID,
			UserID:      user.ID,
			Role:        "owner",
		}); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create dev membership")
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to finish dev login")
		return
	}

	tokenString, err := h.issueJWT(user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate dev token")
		return
	}
	if err := auth.SetAuthCookies(w, tokenString); err != nil {
		slog.Warn("failed to set dev auth cookies", "error", err)
	}
	setDevWebCookies(w, workspaceSlug)

	target := devFrontendOrigin() + "/" + url.PathEscape(workspaceSlug) + "/issues"
	http.Redirect(w, r, target, http.StatusFound)
}
