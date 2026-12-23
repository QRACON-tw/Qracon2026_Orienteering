// Package httpapi assembles the server's HTTP handlers from trusted
// application dependencies.
package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"qracon-orienteering/server/internal/admincatalog"
	"qracon-orienteering/server/internal/announcements"
	"qracon-orienteering/server/internal/auth"
	"qracon-orienteering/server/internal/badges"
	"qracon-orienteering/server/internal/checkins"
	"qracon-orienteering/server/internal/nfcfragments"
	"qracon-orienteering/server/internal/postevent"
	"qracon-orienteering/server/internal/profile"
	"qracon-orienteering/server/internal/results"
	"qracon-orienteering/server/internal/scoring"
	"qracon-orienteering/server/internal/settlement"
	"qracon-orienteering/server/internal/tasks"
)

const TaskOverviewPath = "/api/tasks/overview"
const WorkerScanPath = "/api/worker/scan"
const WorkerQuestionPath = "/api/worker/question"

// RouterOptions contains dependencies supplied by the hosting application.
// TaskIdentity must resolve only an already-authenticated server-side
// principal; it must not accept a user ID from request data.
type RouterOptions struct {
	Database        *sql.DB
	Redis           redis.UniversalClient
	Authentication  *auth.Service
	AllowedOrigins  []string
	TaskIdentity    tasks.IdentityResolver
	WorkerIdentity  tasks.IdentityResolver
	AdminIdentity   tasks.IdentityResolver
	ParticipantCode scoring.ParticipantCodeResolver
	QuestionSlot    scoring.QuestionSlotResolver
	Clock           tasks.Clock
	CheckinKey      []byte
	DemoAttendeeID  string
}

// NewRouter registers health checks, authentication, personal profile and
// results, announcements, task overview, worker scan and question credit, badge token rotation,
// settlement, and post-event feature endpoints. The host supplies database,
// Redis, and the exact browser-origin allowlist.
func NewRouter(options RouterOptions) http.Handler {
	clock := options.Clock
	if clock == nil {
		clock = systemClock{}
	}

	service := tasks.NewService(
		tasks.NewPostgresRepository(options.Database),
		clock,
	)
	profileService := profile.NewService(profile.NewPostgresRepository(options.Database))
	resultsService := results.NewService(results.NewPostgresRepository(options.Database))
	announcementService := announcements.NewService(announcements.NewPostgresRepository(options.Database))
	nfcCollectionService := nfcfragments.NewService(options.Database, nil)
	scanService := scoring.NewService(
		scoring.NewPostgresRepository(options.Database),
		clock,
	)
	questionService := scoring.NewQuestionService(
		scoring.NewPostgresRepository(options.Database),
		clock,
	)
	settlementService := settlement.NewService(
		settlement.NewPostgresRepository(options.Database),
		clock,
	)
	taskIdentity := options.TaskIdentity
	profileIdentity := options.TaskIdentity
	workerTaskIdentity := options.WorkerIdentity
	adminTaskIdentity := options.AdminIdentity
	if options.Authentication != nil {
		taskIdentity = func(r *http.Request) (tasks.UserID, bool) {
			id, ok := auth.SessionIdentity(r)
			return tasks.UserID(id), ok
		}
		profileIdentity = func(r *http.Request) (tasks.UserID, bool) {
			id, ok := auth.SessionIdentity(r)
			return tasks.UserID(id), ok
		}
		workerTaskIdentity = func(r *http.Request) (tasks.UserID, bool) {
			id, ok := auth.RoleIdentity("worker", "admin")(r)
			return tasks.UserID(id), ok
		}
		adminTaskIdentity = func(r *http.Request) (tasks.UserID, bool) {
			id, ok := auth.RoleIdentity("admin")(r)
			return tasks.UserID(id), ok
		}
	}
	var scanWorkerIdentity scoring.WorkerIdentityResolver
	if workerResolver := workerTaskIdentity; workerResolver != nil {
		scanWorkerIdentity = func(r *http.Request) (string, bool) {
			userID, ok := workerResolver(r)
			return string(userID), ok
		}
	}
	var settlementAdminIdentity settlement.IdentityResolver
	if adminTaskIdentity != nil {
		settlementAdminIdentity = func(r *http.Request) (string, bool) {
			userID, ok := adminTaskIdentity(r)
			return string(userID), ok
		}
	}

	mux := http.NewServeMux()
	checkins.Register(mux, options.Database, options.CheckinKey, options.Authentication)
	mux.HandleFunc("GET /health/live", liveHealth)
	mux.HandleFunc("GET /health/ready", readyHealth(options.Database, options.Redis))
	taskHandler := http.Handler(tasks.NewHandler(service, taskIdentity))
	var profileResolver profile.IdentityResolver
	if profileIdentity != nil {
		profileResolver = func(r *http.Request) (profile.UserID, bool) {
			userID, ok := profileIdentity(r)
			return profile.UserID(userID), ok
		}
	}
	profileHandler := http.Handler(profile.NewHandler(profileService, profileResolver))
	var resultsIdentity results.IdentityResolver
	if profileIdentity != nil {
		resultsIdentity = func(r *http.Request) (results.UserID, bool) {
			userID, ok := profileIdentity(r)
			return results.UserID(userID), ok
		}
	}
	resultsHandler := http.Handler(results.NewHandler(resultsService, resultsIdentity))
	publicAnnouncementsHandler := http.Handler(announcements.NewPublicHandler(announcementService, func(r *http.Request) (string, bool) {
		return auth.SessionIdentity(r)
	}))
	var announcementStaffIdentity announcements.IdentityResolver
	if workerTaskIdentity != nil {
		announcementStaffIdentity = func(r *http.Request) (string, bool) {
			userID, ok := workerTaskIdentity(r)
			return string(userID), ok
		}
	}
	staffAnnouncementsHandler := http.Handler(announcements.NewStaffHandler(announcementService, announcementStaffIdentity))
	var nfcCollectionIdentity nfcfragments.IdentityResolver
	if profileIdentity != nil {
		nfcCollectionIdentity = func(r *http.Request) (nfcfragments.UserID, bool) {
			userID, ok := profileIdentity(r)
			return nfcfragments.UserID(userID), ok
		}
	}
	nfcCollectionHandler := http.Handler(nfcfragments.NewCollectionHandler(nfcCollectionService, nfcCollectionIdentity))
	avatarCatalogHandler := http.Handler(profile.NewAvatarCatalogHandler())
	avatarHandler := http.Handler(profile.NewAvatarHandler(profileService, profileResolver))
	if options.Authentication != nil {
		taskHandler = options.Authentication.RequireRoles([]string{"attendee", "worker", "admin"}, taskHandler)
		profileHandler = options.Authentication.RequireRoles([]string{"attendee", "worker", "admin"}, profileHandler)
		resultsHandler = options.Authentication.RequireRoles([]string{"attendee"}, resultsHandler)
		publicAnnouncementsHandler = options.Authentication.RequireRoles([]string{"attendee", "worker", "admin"}, publicAnnouncementsHandler)
		staffAnnouncementsHandler = options.Authentication.RequireRoles([]string{"worker", "admin"}, staffAnnouncementsHandler)
		nfcCollectionHandler = options.Authentication.RequireRoles([]string{"attendee", "worker", "admin"}, nfcCollectionHandler)
		avatarCatalogHandler = options.Authentication.RequireRoles([]string{"attendee", "worker", "admin"}, avatarCatalogHandler)
		avatarHandler = options.Authentication.RequireRoles([]string{"attendee", "worker", "admin"}, avatarHandler)
		mux.Handle("/api/auth/login", auth.NewLoginHandler(options.Authentication))
		mux.Handle("/api/auth/badge-login", auth.NewBadgeLoginHandler(options.Authentication))
		mux.Handle("/api/auth/staff-card", auth.NewStaffCardHandler(options.Authentication))
		mux.Handle("/api/me/password", options.Authentication.RequireRoles([]string{"worker", "admin"}, auth.NewChangePasswordHandler(options.Authentication)))
		logoutHandler := options.Authentication.RequireRoles(
			[]string{"attendee", "worker", "admin"},
			auth.NewLogoutHandler(options.Authentication),
		)
		mux.Handle("/api/auth/logout", requireMethod(http.MethodPost, logoutHandler))
		sessionHandler := options.Authentication.RequireRoles(
			[]string{"attendee", "worker", "admin"},
			auth.NewSessionHandler(options.DemoAttendeeID),
		)
		mux.Handle("/api/auth/session", requireMethod(http.MethodGet, sessionHandler))
	}
	mux.Handle(profile.Path, profileHandler)
	mux.Handle(results.Path, resultsHandler)
	mux.Handle(announcements.PublicPath, publicAnnouncementsHandler)
	mux.Handle(announcements.StaffPath, staffAnnouncementsHandler)
	mux.Handle(announcements.StaffPath+"/", staffAnnouncementsHandler)
	mux.Handle(nfcfragments.CollectionPath, nfcCollectionHandler)
	mux.Handle(profile.AvatarsPath, avatarCatalogHandler)
	mux.Handle(profile.AvatarPath, avatarHandler)
	mux.Handle(TaskOverviewPath, taskHandler)
	workerHandler := http.Handler(scoring.NewHandler(scanService, scanWorkerIdentity, options.ParticipantCode))
	if options.Authentication != nil {
		workerHandler = options.Authentication.RequireRoles([]string{"worker", "admin"}, workerHandler)
	}
	mux.Handle(WorkerScanPath, workerHandler)
	workerQuestionHandler := http.Handler(scoring.NewQuestionHandler(
		questionService,
		scanWorkerIdentity,
		options.ParticipantCode,
		options.QuestionSlot,
	))
	if options.Authentication != nil {
		workerQuestionHandler = options.Authentication.RequireRoles([]string{"worker", "admin"}, workerQuestionHandler)
	}
	mux.Handle(WorkerQuestionPath, workerQuestionHandler)
	adminHandler := http.Handler(settlement.NewHandler(settlementService, settlementAdminIdentity))
	var adminCatalogIdentity admincatalog.IdentityResolver
	if adminTaskIdentity != nil {
		adminCatalogIdentity = func(r *http.Request) (string, bool) {
			userID, ok := adminTaskIdentity(r)
			return string(userID), ok
		}
	}
	adminCatalogHandler := http.Handler(admincatalog.NewHandler(options.Database, adminCatalogIdentity))
	badgeService := badges.NewService(badges.NewPostgresRepository(options.Database))
	var badgeIdentity badges.IdentityResolver
	if adminTaskIdentity != nil {
		badgeIdentity = func(r *http.Request) (string, bool) {
			userID, ok := adminTaskIdentity(r)
			return string(userID), ok
		}
	}
	badgeHandler := http.Handler(badges.NewHandler(badgeService, badgeIdentity))
	var publicBadgeIdentity badges.IdentityResolver
	if options.Authentication != nil {
		publicBadgeIdentity = func(r *http.Request) (string, bool) {
			userID, ok := auth.SessionIdentity(r)
			return userID, ok
		}
	}
	publicBadgeHandler := options.Authentication.OptionalAuthentication(
		badges.NewPublicHandler(badgeService, publicBadgeIdentity),
		"badge_service_unavailable",
	)
	postEventService := postevent.NewService(postevent.NewPostgresRepository(options.Database))
	var postEventIdentity postevent.IdentityResolver
	if adminTaskIdentity != nil {
		postEventIdentity = func(r *http.Request) (string, bool) {
			userID, ok := adminTaskIdentity(r)
			return string(userID), ok
		}
	}
	postEventHandler := http.Handler(postevent.NewHandler(postEventService, postEventIdentity))
	if options.Authentication != nil {
		adminHandler = options.Authentication.RequireRoles([]string{"admin"}, adminHandler)
		adminCatalogHandler = options.Authentication.RequireRoles([]string{"admin"}, adminCatalogHandler)
		badgeHandler = options.Authentication.RequireRoles([]string{"admin"}, badgeHandler)
		postEventHandler = options.Authentication.RequireRoles([]string{"admin"}, postEventHandler)
	}
	mux.Handle(badges.RotateTokenPath, badgeHandler)
	mux.Handle(badges.StatusPath, badgeHandler)
	mux.Handle("/api/badges", publicBadgeHandler)
	mux.Handle(badges.PublicPath, publicBadgeHandler)
	mux.Handle(postevent.Path, postEventHandler)
	mux.Handle(admincatalog.ParticipantSearchPath, adminCatalogHandler)
	mux.Handle(admincatalog.BackfillTasksPath, adminCatalogHandler)
	mux.Handle("/api/admin/", adminHandler)
	return securityHeaders(originMiddleware(options.AllowedOrigins, mux))
}

func liveHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func readyHealth(database *sql.DB, redisClient redis.UniversalClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if database == nil || redisClient == nil {
			writeHealthUnavailable(w)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if err := database.PingContext(ctx); err != nil {
			writeHealthUnavailable(w)
			return
		}
		if err := redisClient.Ping(ctx).Err(); err != nil {
			writeHealthUnavailable(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeHealthUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "not_ready"})
}

func requireMethod(method string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "method_not_allowed"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now().UTC()
}

// securityHeaders adds the response headers every API reply should carry. The API only returns JSON, PDF,
// CSV and images, so no response ever needs to run script or be framed. Prize images are shown on the
// GitHub Pages site, so no Cross-Origin-Resource-Policy is set.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("Strict-Transport-Security", "max-age=31536000")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}
