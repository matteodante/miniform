package internal

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	htmlengine "github.com/gofiber/template/html/v2"
	"github.com/karloscodes/cartridge"
	"golang.org/x/net/netutil"

	"github.com/matteodante/miniform/internal/accounts"
	"github.com/matteodante/miniform/internal/config"
	"github.com/matteodante/miniform/internal/database"
	"github.com/matteodante/miniform/internal/forms"
	"github.com/matteodante/miniform/internal/jobs"
	"github.com/matteodante/miniform/internal/server"
	"github.com/matteodante/miniform/web"
)

type App struct {
	Config     *config.Config
	Logger     *slog.Logger
	DBManager  *database.Manager
	Server     *cartridge.Server
	httpServer *http.Server

	runJobs        func(context.Context)
	cancelRequests context.CancelFunc
	logCloser      io.Closer
	previousLogger *slog.Logger

	listenerMu sync.Mutex
	listener   net.Listener
}

func NewApp() (_ *App, resultErr error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load miniform configuration: %w", err)
	}
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", net.JoinHostPort("", cfg.GetPort()))
	if err != nil {
		return nil, fmt.Errorf("listen on HTTP port %s: %w", cfg.GetPort(), err)
	}
	defer func() {
		if resultErr != nil {
			resultErr = errors.Join(resultErr, listener.Close())
		}
	}()
	if err := cfg.EnsureDirectories(); err != nil {
		return nil, fmt.Errorf("prepare miniform storage: %w", err)
	}

	logger, logCloser := server.NewLogger(cfg)
	defer func() {
		if resultErr != nil && logCloser != nil {
			resultErr = errors.Join(resultErr, logCloser.Close())
		}
	}()
	manager := database.NewManager(cfg.DatabasePath, cfg.GetMaxOpenConns(), cfg.GetMaxIdleConns())
	defer func() {
		if resultErr != nil {
			resultErr = errors.Join(resultErr, manager.Close())
		}
	}()

	db, err := manager.Connect()
	if err != nil {
		return nil, fmt.Errorf("connect application database: %w", err)
	}

	serverConfig := cartridge.DefaultServerConfig()
	serverConfig.Config = cfg
	serverConfig.Logger = logger
	serverConfig.DBManager = manager
	serverConfig.ViewsEngine = newViewsEngine(cfg)
	serverConfig.ErrorHandler = server.ErrorHandler(logger, cfg)
	serverConfig.BodyLimit = forms.MaxRequestBodySize
	if cfg.IsDevelopment() {
		serverConfig.StaticDirectory = cfg.GetPublicDirectory()
	} else {
		serverConfig.StaticFS = web.Static
	}
	httpServer, err := cartridge.NewServer(serverConfig)
	if err != nil {
		return nil, fmt.Errorf("create HTTP server: %w", err)
	}
	requestRoot, cancelRequests := context.WithCancel(context.Background())
	defer func() {
		if resultErr != nil {
			cancelRequests()
		}
	}()
	httpServer.Use(server.SecurityHeaders(cfg))

	sessionSecret := cfg.GetSessionSecret()
	if len(sessionSecret) < 32 {
		// Production rejects short configured secrets, and test/development
		// can start with a short locally configured secret.
		digest := sha256.Sum256([]byte(sessionSecret))
		sessionSecret = base64.RawStdEncoding.EncodeToString(digest[:])
	}
	session, err := cartridge.NewSessionManager(cartridge.SessionConfig{
		CookieName: cfg.SessionCookieName(),
		Secret:     sessionSecret,
		TTL:        time.Duration(cfg.GetSessionTimeout()) * time.Second,
		Insecure:   !cfg.IsProduction(),
		LoginPath:  "/admin/login",
	})
	if err != nil {
		return nil, fmt.Errorf("create HTTP session manager: %w", err)
	}
	httpServer.SetSession(session)
	MountRoutes(httpServer, cfg)

	runner := jobs.NewRunner(
		logger,
		db,
		time.Second,
		jobs.NewWebhookDispatcher(cfg),
		jobs.NewEmailDispatcher(cfg),
	)
	previousLogger := slog.Default()
	slog.SetDefault(logger)
	return &App{
		Config: cfg, Logger: logger, DBManager: manager, Server: httpServer,
		httpServer: &http.Server{
			Handler: httpServer, ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: serverConfig.ReadTimeout, WriteTimeout: serverConfig.WriteTimeout,
			IdleTimeout: time.Minute,
			BaseContext: func(net.Listener) context.Context { return requestRoot },
		},
		runJobs: runner.Run, cancelRequests: cancelRequests, logCloser: logCloser,
		previousLogger: previousLogger, listener: listener,
	}, nil
}

func (app *App) Run(ctx context.Context, timeout time.Duration) error {
	return app.run(ctx, timeout)
}

func (app *App) run(ctx context.Context, timeout time.Duration) (resultErr error) {
	defer func() { resultErr = errors.Join(resultErr, app.Close()) }()

	listener, err := app.takeListener()
	if err != nil {
		return fmt.Errorf("listen on HTTP port %s: %w", app.Config.GetPort(), err)
	}
	defer func() {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			resultErr = errors.Join(resultErr, fmt.Errorf("close HTTP listener: %w", err))
		}
	}()

	serverDone := make(chan error, 1)
	go func() {
		serverDone <- app.httpServer.Serve(netutil.LimitListener(listener, app.Config.RequestConcurrency))
	}()

	jobsCtx, cancelJobs := context.WithCancel(ctx)
	var jobsDone chan struct{}
	if app.runJobs != nil {
		jobsDone = make(chan struct{})
		go func() {
			defer close(jobsDone)
			app.runJobs(jobsCtx)
		}()
	}

	app.Logger.Info("Server started and ready to accept requests", slog.String("port", app.Config.GetPort()))
	select {
	case <-ctx.Done():
	case err := <-serverDone:
		if err != nil {
			resultErr = fmt.Errorf("serve HTTP requests: %w", err)
		} else {
			resultErr = errors.New("HTTP server stopped unexpectedly")
		}
	}

	cancelJobs()
	if app.cancelRequests != nil {
		app.cancelRequests()
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), timeout)
	defer cancelShutdown()
	if err := app.httpServer.Shutdown(shutdownCtx); err != nil {
		resultErr = errors.Join(resultErr, fmt.Errorf("shut down HTTP server: %w", err))
		resultErr = errors.Join(resultErr, app.httpServer.Close())
	}
	if jobsDone != nil {
		select {
		case <-jobsDone:
		case <-shutdownCtx.Done():
			resultErr = errors.Join(resultErr, fmt.Errorf("stop background jobs: %w", shutdownCtx.Err()))
		}
	}
	if app.DBManager != nil {
		if err := app.DBManager.CheckpointWAL("TRUNCATE"); err != nil {
			resultErr = errors.Join(resultErr, err)
		}
	}
	return resultErr
}

func (app *App) Close() error {
	if app.cancelRequests != nil {
		app.cancelRequests()
	}
	app.listenerMu.Lock()
	listener := app.listener
	app.listener = nil
	logCloser := app.logCloser
	app.logCloser = nil
	previousLogger := app.previousLogger
	app.previousLogger = nil
	app.listenerMu.Unlock()
	if previousLogger != nil && slog.Default() == app.Logger {
		slog.SetDefault(previousLogger)
	}

	var result error
	if listener != nil {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			result = errors.Join(result, fmt.Errorf("close HTTP listener: %w", err))
		}
	}
	if app.DBManager != nil {
		result = errors.Join(result, app.DBManager.Close())
	}
	if logCloser != nil {
		if err := logCloser.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close application logger: %w", err))
		}
	}
	return result
}

func (app *App) takeListener() (net.Listener, error) {
	app.listenerMu.Lock()
	listener := app.listener
	app.listener = nil
	app.listenerMu.Unlock()
	if listener != nil {
		return listener, nil
	}
	return nil, errors.New("HTTP listener is not available")
}

func newViewsEngine(cfg *config.Config) *htmlengine.Engine {
	var engine *htmlengine.Engine
	if cfg.IsDevelopment() {
		engine = htmlengine.New("web/templates", ".html")
	} else {
		engine = htmlengine.NewFileSystem(http.FS(web.Templates), ".html")
	}
	engine.AddFunc("render", func(name string, data any) (template.HTML, error) {
		if !engine.Loaded {
			if err := engine.Load(); err != nil {
				return "", err
			}
		}
		view := engine.Templates.Lookup(name)
		if view == nil {
			return "", fmt.Errorf("template %q not found", name)
		}
		var output bytes.Buffer
		if err := view.Execute(&output, data); err != nil {
			return "", err
		}
		return template.HTML(output.String()), nil // #nosec G203 -- this is already rendered by html/template.
	})
	for name, function := range server.TemplateFuncs() {
		engine.AddFunc(name, function)
	}
	engine.Debug(cfg.IsDevelopment())
	if cfg.IsDevelopment() {
		engine.Reload(true)
	}
	return engine
}

func RunMigrations(ctx context.Context, app *App) error {
	db, err := app.DBManager.Connect()
	if err != nil {
		return fmt.Errorf("connect application database: %w", err)
	}
	db = db.WithContext(ctx)
	if err := database.Migrate(db); err != nil {
		return err
	}
	if err := forms.RecoverUploadDeletions(db, app.Config.DataDirectory); err != nil {
		return fmt.Errorf("recover interrupted upload deletions: %w", err)
	}

	password := rand.Text()
	loggedIn := false
	if app.Config.IsTest() {
		password = "miniform"
		loggedIn = true
	}
	var announceCredentials func() error
	if !app.Config.IsTest() {
		announceCredentials = func() error { return printInitialCredentials(password) }
	}
	_, err = accounts.EnsureAdmin(app.Logger, db, password, loggedIn, announceCredentials)
	if err != nil {
		return fmt.Errorf("initialize admin account: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := app.DBManager.CheckpointWAL("FULL"); err != nil {
		app.Logger.Warn("checkpoint database after migration", slog.Any("error", err))
	}
	return nil
}

func printInitialCredentials(password string) error {
	_, err := fmt.Fprintf(os.Stdout,
		"\nInitial admin credentials\n  Email: %s\n  Temporary password: %s\nChange the password after signing in.\n\n",
		accounts.DefaultAdminEmail, password,
	)
	return err
}
