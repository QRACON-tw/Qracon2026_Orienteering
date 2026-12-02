package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"qracon-orienteering/server/internal/announcements"
	"qracon-orienteering/server/internal/auth"
	"qracon-orienteering/server/internal/database"
	"qracon-orienteering/server/internal/demomode"
	"qracon-orienteering/server/internal/httpapi"
	"qracon-orienteering/server/internal/scoring"
	"qracon-orienteering/server/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	redisURL := strings.TrimSpace(os.Getenv("REDIS_URL"))
	if redisURL == "" {
		return errors.New("REDIS_URL is required")
	}
	limiterKey := os.Getenv("RATE_LIMIT_HMAC_KEY")
	if len([]byte(limiterKey)) < 32 {
		return errors.New("RATE_LIMIT_HMAC_KEY must contain at least 32 bytes")
	}
	allowedOrigins, err := httpapi.ParseAllowedOrigins(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if err != nil {
		return err
	}
	trustedProxyCIDRs, err := auth.ParseTrustedProxyCIDRs(os.Getenv("TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return err
	}
	redisOptions, err := redis.ParseURL(redisURL)
	if err != nil {
		return errors.New("REDIS_URL is invalid")
	}
	listenAddress := strings.TrimSpace(os.Getenv("LISTEN_ADDR"))
	if listenAddress == "" {
		listenAddress = "127.0.0.1:8080"
	}
	var participantCodeResolver scoring.ParticipantCodeResolver
	var questionSlotResolver scoring.QuestionSlotResolver
	var demoAttendeeID string
	demoMode := strings.TrimSpace(os.Getenv("QRACON_DEMO_MODE"))
	if demoMode != "" {
		if demoMode != "1" {
			return errors.New("QRACON_DEMO_MODE must be unset or 1")
		}
		if err := validateDemoConfiguration(databaseURL, redisOptions, listenAddress, allowedOrigins, trustedProxyCIDRs); err != nil {
			return err
		}
		participantCodeResolver = demomode.ResolveParticipantCode
		questionSlotResolver = demomode.ResolveQuestionSlot
		demoAttendeeID = demomode.ParticipantID
	}

	databaseContext, cancelDatabase := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := database.Open(databaseContext, databaseURL)
	cancelDatabase()
	if err != nil {
		return err
	}
	defer db.Close()

	migrationContext, cancelMigrations := context.WithTimeout(context.Background(), time.Minute)
	defer cancelMigrations()
	if err := migrations.Apply(migrationContext, db); err != nil {
		return fmt.Errorf("database migrations could not be applied: %w", err)
	}

	redisClient := redis.NewClient(redisOptions)
	defer redisClient.Close()
	redisPingContext, cancelRedisPing := context.WithTimeout(context.Background(), 10*time.Second)
	redisPingErr := redisClient.Ping(redisPingContext).Err()
	cancelRedisPing()
	if redisPingErr != nil {
		return errors.New("Redis is unavailable")
	}
	authentication, err := auth.NewService(
		db,
		redisClient,
		[]byte(limiterKey),
		auth.ClientIPResolver{TrustedProxyCIDRs: trustedProxyCIDRs},
	)
	if err != nil {
		return errors.New("authentication service could not be configured")
	}

	requestContext, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()
	serverContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	announcementRepository := announcements.NewPostgresRepository(db)
	expiryWorkerDone := make(chan struct{})
	go func() {
		defer close(expiryWorkerDone)
		runAnnouncementExpiryWorker(serverContext, announcementRepository)
	}()
	defer func() {
		stop()
		<-expiryWorkerDone
	}()
	server := &http.Server{
		Addr: listenAddress,
		Handler: httpapi.NewRouter(httpapi.RouterOptions{
			Database:        db,
			Redis:           redisClient,
			Authentication:  authentication,
			AllowedOrigins:  allowedOrigins,
			ParticipantCode: participantCodeResolver,
			DemoAttendeeID:  demoAttendeeID,
			QuestionSlot:    questionSlotResolver,
			CheckinKey:      []byte(limiterKey),
		}),
		BaseContext:       func(net.Listener) context.Context { return requestContext },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	serveError := make(chan error, 1)
	go func() {
		if demoMode == "1" {
			slog.Warn("LOCAL DEMO MODE: synthetic data only; server bound to loopback", "address", listenAddress)
		} else {
			slog.Info("HTTP server listening", "address", listenAddress)
		}
		serveError <- server.ListenAndServe()
	}()

	select {
	case <-serverContext.Done():
		shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelShutdown()
		if err := server.Shutdown(shutdownContext); err != nil {
			// Let requests finish during the grace period, then cancel their
			// contexts and close remaining connections before releasing the DB.
			cancelRequests()
			if closeErr := server.Close(); closeErr != nil {
				return fmt.Errorf("force HTTP server close after shutdown timeout: %w", closeErr)
			}
			if serveErr := <-serveError; serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				return fmt.Errorf("HTTP server failed while closing after shutdown timeout: %w", serveErr)
			}
			return fmt.Errorf("graceful HTTP shutdown timed out; active requests were canceled: %w", err)
		}
		if err := <-serveError; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case err := <-serveError:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func validateDemoConfiguration(databaseURL string, redisOptions *redis.Options, listenAddress string, allowedOrigins []string, trustedProxyCIDRs []*net.IPNet) error {
	if err := demomode.ValidateDatabaseURL(databaseURL); err != nil {
		return err
	}
	if redisOptions == nil || redisOptions.Addr != demomode.RedisAddress || redisOptions.Username != demomode.RedisUser || redisOptions.Password != demomode.RedisPass || redisOptions.DB != 0 {
		return errors.New("local demo requires its fixed loopback Redis configuration")
	}
	if listenAddress != demomode.ListenAddress {
		return errors.New("local demo must bind to 127.0.0.1:18080")
	}
	if len(allowedOrigins) != 1 || allowedOrigins[0] != demomode.WebOrigin {
		return errors.New("local demo allows only http://localhost:4323")
	}
	if len(trustedProxyCIDRs) != 0 || strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS")) != "" {
		return errors.New("local demo does not accept trusted proxy CIDRs")
	}
	return nil
}

func runAnnouncementExpiryWorker(ctx context.Context, repository *announcements.PostgresRepository) {
	const batchSize = 100
	runDuePass := func() {
		for {
			passContext, cancel := context.WithTimeout(ctx, 10*time.Second)
			expired, err := repository.ExpireDue(passContext, batchSize)
			cancel()
			if err != nil {
				slog.Warn("announcement expiry pass failed", "error", err)
				return
			}
			if expired < batchSize {
				return
			}
		}
	}

	runDuePass()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runDuePass()
		}
	}
}
