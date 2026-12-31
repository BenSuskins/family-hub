package server

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"time"
	_ "time/tzdata"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	calendarapp "github.com/bensuskins/family-hub/internal/application/calendar"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/go-chi/chi/v5"
)

type Server struct {
	router     *chi.Mux
	httpServer *http.Server
	calendar   *calendarapp.Service
}

type Dependencies struct {
	Now            func() time.Time
	ICalClient     *http.Client
	OIDCClient     *http.Client
	RailClient     *http.Client
	ProviderClient *http.Client
	RecipeClient   *http.Client
	ReminderSender notifications.ReminderSender
	MessageSender  notifications.MessageSender
	WidgetSender   notifications.WidgetSender
}

type Worker struct {
	Name     string
	Interval time.Duration
	Timeout  time.Duration
	Run      func(context.Context) error
}

func Compose(ctx context.Context, database *sql.DB, cfg config.Config, dependencies Dependencies) (*Server, []Worker) {
	dependencies = dependencies.withDefaults()
	stores := newRepositories(database)
	app := newApplication(ctx, database, cfg, stores, dependencies)
	authenticator := identityapp.NewAuthenticator(stores.tokens, credentials.Hash, dependencies.Now)
	router := newRouter(
		cfg,
		authenticator,
		stores.users,
		newEndpoints(database, cfg, stores, app, dependencies),
		app.widgets.HouseholdChanged,
	)
	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	return &Server{
		router:     router,
		httpServer: httpServer,
		calendar:   app.calendar,
	}, newWorkers(
		database,
		stores,
		app,
		dependencies,
	)
}

func (s *Server) Start() error {
	slog.Info("starting server", "address", s.httpServer.Addr)
	return s.httpServer.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	httpError := s.httpServer.Shutdown(ctx)
	calendarError := s.calendar.Shutdown(ctx)
	return errors.Join(httpError, calendarError)
}
func (s *Server) Close() error { return s.httpServer.Close() }

func (s *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.router.ServeHTTP(writer, request)
}
