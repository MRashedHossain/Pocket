// Package server builds the HTTP router: middleware, API routes and the SPA
// fallback. It is shared by cmd/server and the integration tests so both
// exercise exactly the same wiring.
package server

import (
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/handlers"
	"github.com/MRashedHossain/pocket/internal/middleware"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// NewRouter returns the fully wired Gin engine for cfg and database.
func NewRouter(cfg *config.Config, database *gorm.DB) *gin.Engine {
	handlers.BcryptCost = cfg.BcryptCost

	// gin.New, not gin.Default: RequestID writes the structured access log
	// that replaces gin's text logger.
	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		slog.Warn("invalid TRUSTED_PROXIES", "value", cfg.TrustedProxies, "err", err)
	}
	r.Use(middleware.RequestID(slog.Default()))
	r.Use(gin.CustomRecovery(func(c *gin.Context, rec any) {
		slog.ErrorContext(c.Request.Context(), "panic", "panic", rec, "request_id", c.GetString(middleware.RequestIDKey))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "server_error", "message": "Something went wrong, please try again"}})
	}))
	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.Gzip())
	if len(cfg.CORSOrigins) > 0 {
		r.Use(cors(cfg.CORSOrigins))
	}

	v1 := r.Group("/api/v1")
	v1.GET("/healthz", handlers.Healthz(database))
	v1.Use(middleware.CacheBust())

	// `authed` = require a valid token, then serve GET responses from the
	// in-memory cache. Applied to every protected route group below.
	requireUser := middleware.Auth(cfg.SecretKey, database, cfg.CacheTTL)
	authed := []gin.HandlerFunc{
		requireUser,
		middleware.ResponseCache(cfg.CacheTTL),
	}

	// ── Auth ──────────────────────────────────────────────────────────────────
	authPub := v1.Group("/auth")
	authPub.Use(middleware.RateLimitByIP(middleware.NewLimiter(cfg.AuthRatePerIP)))
	authPub.POST("/register", handlers.Register(database, cfg.SecretKey, cfg.AccessTokenExpireMinutes))
	authPub.POST("/login",
		middleware.RateLimitByEmail(middleware.NewLimiter(cfg.LoginRatePerUser)),
		handlers.Login(database, cfg.SecretKey, cfg.AccessTokenExpireMinutes))
	// Admin-made reset links (public: the user is signed out).
	authPub.GET("/reset-password/:token", handlers.CheckResetLink(database))
	authPub.POST("/reset-password", handlers.ResetPassword(database))

	// No response cache here: /auth/me hands out a fresh token every time.
	authProt := v1.Group("/auth")
	authProt.Use(requireUser)
	authProt.POST("/logout", handlers.Logout(database))
	authProt.GET("/me", handlers.GetMe(cfg.SecretKey, cfg.AccessTokenExpireMinutes))
	authProt.PATCH("/me", handlers.UpdateMe(database, cfg.SecretKey, cfg.AccessTokenExpireMinutes))

	// ── Admin ─────────────────────────────────────────────────────────────────
	// Non-admins get 404. No response cache: admin data changes through other
	// users' actions, which never bust the admin's cache.
	adm := v1.Group("/admin")
	adm.Use(requireUser, middleware.RequireAdmin(), middleware.RateLimitByUser(middleware.NewLimiter(cfg.AdminRatePerMin)))
	adm.GET("/stats", handlers.AdminStats(database, activeDays(cfg), cfg.CacheTTL > 0))
	adm.GET("/users", handlers.ListAdminUsers(database, activeDays(cfg)))
	adm.GET("/users/:id", handlers.GetAdminUser(database, activeDays(cfg)))
	adm.POST("/users/:id/block", handlers.BlockUser(database, activeDays(cfg)))
	adm.POST("/users/:id/unblock", handlers.UnblockUser(database, activeDays(cfg)))
	adm.POST("/users/:id/reset-password", handlers.CreateResetLink(database, cfg.PublicURL, cfg.Mailer))
	// One message budget per admin, shared by direct messages and announcements.
	notifyLimit := middleware.NewLimiter(cfg.AdminNotifyPerMin)
	adm.POST("/users/:id/notifications", handlers.SendUserNotification(database, notifyLimit, cfg.AdminNotifyPerDay))
	adm.GET("/config", handlers.AdminConfig(cfg.Mailer != nil, cfg.PushEnabled()))
	adm.GET("/admins", handlers.ListAdmins(database))
	adm.GET("/audit", handlers.ListAudit(database))
	adm.GET("/announcements", handlers.ListAnnouncements(database))
	adm.POST("/announcements", handlers.CreateAnnouncement(database, notifyLimit, activeDays(cfg)))

	// ── Notifications ─────────────────────────────────────────────────────────
	// No response cache: notifications are written by the system and by
	// admins, never by the user's own requests, so the per-user cache would
	// not be cleared when one arrives.
	ntf := v1.Group("/notifications")
	ntf.Use(requireUser)
	ntf.GET("", handlers.ListNotifications(database))
	ntf.GET("/unread-count", handlers.UnreadNotificationCount(database))
	ntf.POST("/read-all", handlers.MarkAllNotificationsRead(database))
	ntf.POST("/:id/read", handlers.MarkNotificationRead(database))
	ntf.DELETE("/:id", handlers.DeleteNotification(database))

	// ── Web Push ──────────────────────────────────────────────────────────────
	push := v1.Group("/push")
	push.Use(requireUser)
	push.GET("/public-key", handlers.PushPublicKey(cfg.VAPIDPublicKey))
	push.POST("/subscriptions", handlers.SavePushSubscription(database, cfg.PushEnabled()))
	push.DELETE("/subscriptions", handlers.DeletePushSubscription(database))

	// ── Dashboard ─────────────────────────────────────────────────────────────
	dash := v1.Group("/dashboard")
	dash.Use(authed...)
	dash.GET("", handlers.Dashboard(database))
	dash.GET("/summary", handlers.DashboardSummary(database))
	dash.GET("/trend", handlers.DashboardTrend(database))

	// ── Income ────────────────────────────────────────────────────────────────
	inc := v1.Group("/income")
	inc.Use(authed...)
	// categories BEFORE /:id to avoid route conflict
	inc.GET("/categories", handlers.ListIncomeCategories(database))
	inc.POST("/categories", handlers.CreateIncomeCategory(database))
	inc.PATCH("/categories/:id", handlers.UpdateIncomeCategory(database))
	inc.DELETE("/categories/:id", handlers.DeleteIncomeCategory(database))
	inc.GET("", handlers.ListIncome(database))
	inc.POST("", handlers.CreateIncome(database))
	inc.GET("/:id", handlers.GetIncome(database))
	inc.PATCH("/:id", handlers.UpdateIncome(database))
	inc.DELETE("/:id", handlers.DeleteIncome(database))

	// ── Expenses ──────────────────────────────────────────────────────────────
	exp := v1.Group("/expenses")
	exp.Use(authed...)
	exp.GET("", handlers.ListExpenses(database))
	exp.POST("", handlers.CreateExpense(database))
	exp.GET("/:id", handlers.GetExpense(database))
	exp.PATCH("/:id", handlers.UpdateExpense(database))
	exp.DELETE("/:id", handlers.DeleteExpense(database))

	// ── Expense categories ────────────────────────────────────────────────────
	ec := v1.Group("/expense-categories")
	ec.Use(authed...)
	ec.GET("", handlers.ListExpenseCategories(database))
	ec.POST("", handlers.CreateExpenseCategory(database))
	ec.PATCH("/:id", handlers.UpdateExpenseCategory(database))
	ec.DELETE("/:id", handlers.DeleteExpenseCategory(database))

	// ── Budgets ───────────────────────────────────────────────────────────────
	bud := v1.Group("/budgets")
	bud.Use(authed...)
	bud.GET("/summary", handlers.BudgetSummary(database))
	bud.POST("/import", handlers.ImportBudgets(database))
	bud.GET("", handlers.ListBudgets(database))
	bud.POST("", handlers.CreateBudget(database))
	bud.GET("/:id/usage", handlers.BudgetUsage(database))
	bud.GET("/:id", handlers.GetBudget(database))
	bud.PATCH("/:id", handlers.UpdateBudget(database))
	bud.DELETE("/:id", handlers.DeleteBudget(database))

	// ── Accounts ──────────────────────────────────────────────────────────────
	acc := v1.Group("/accounts")
	acc.Use(authed...)
	acc.GET("", handlers.ListAccounts(database))
	acc.POST("", handlers.CreateAccount(database))
	acc.GET("/:id/balance", handlers.GetAccountBalance(database))
	acc.POST("/:id/adjust", handlers.AdjustAccount(database))
	acc.GET("/:id", handlers.GetAccount(database))
	acc.PATCH("/:id", handlers.UpdateAccount(database))
	acc.DELETE("/:id", handlers.DeleteAccount(database))

	// ── Debts ─────────────────────────────────────────────────────────────────
	deb := v1.Group("/debts")
	deb.Use(authed...)
	// aggregate routes BEFORE /:id
	deb.GET("/summary", handlers.DebtSummary(database))
	deb.GET("/upcoming", handlers.DebtUpcoming(database))
	deb.GET("/overdue", handlers.DebtOverdue(database))
	deb.GET("", handlers.ListDebts(database))
	deb.POST("", handlers.CreateDebt(database))
	deb.GET("/:id", handlers.GetDebt(database))
	deb.PATCH("/:id", handlers.UpdateDebt(database))
	deb.DELETE("/:id", handlers.DeleteDebt(database))
	deb.POST("/:id/payments", handlers.AddPayment(database))
	deb.GET("/:id/payments", handlers.ListPayments(database))
	deb.DELETE("/:id/payments/:paymentId", handlers.DeletePayment(database))

	// ── Debt Categories ───────────────────────────────────────────────────────
	dc := v1.Group("/debt-categories")
	dc.Use(authed...)
	dc.GET("", handlers.ListDebtCategories(database))
	dc.POST("", handlers.CreateDebtCategory(database))
	dc.DELETE("/:id", handlers.DeleteDebtCategory(database))

	// ── Projects ──────────────────────────────────────────────────────────────
	proj := v1.Group("/projects")
	proj.Use(authed...)
	proj.GET("", handlers.ListProjects(database))
	proj.POST("", handlers.CreateProject(database))
	proj.GET("/:id/summary", handlers.ProjectSummary(database))
	proj.GET("/:id", handlers.GetProject(database))
	proj.PATCH("/:id", handlers.UpdateProject(database))
	proj.DELETE("/:id", handlers.DeleteProject(database))
	proj.GET("/:id/members", handlers.ListMembers(database))
	proj.POST("/:id/members", handlers.AddMember(database))
	proj.GET("/:id/members/:memberId", handlers.GetMemberDetail(database))
	proj.DELETE("/:id/members/:memberId", handlers.RemoveMember(database))
	proj.GET("/:id/contributions", handlers.ListContributions(database))
	proj.POST("/:id/contributions", handlers.AddContribution(database))
	proj.GET("/:id/contributions/:contributionId", handlers.GetContribution(database))
	proj.PATCH("/:id/contributions/:contributionId", handlers.UpdateContribution(database))
	proj.DELETE("/:id/contributions/:contributionId", handlers.DeleteContribution(database))

	// ── Settings ──────────────────────────────────────────────────────────────
	set := v1.Group("/settings")
	set.Use(authed...)
	set.GET("", handlers.GetSettings(database))
	set.PATCH("", handlers.UpdateSettings(database))
	set.POST("/categories", handlers.CreateSettingsCategory(database))
	set.PATCH("/categories/:id", handlers.RenameSettingsCategory(database))
	set.DELETE("/categories/:id", handlers.DeleteSettingsCategory(database))

	var spa gin.HandlerFunc
	if cfg.StaticDir != "" {
		spa = spaHandler(cfg.StaticDir)
	}
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") || spa == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "not_found", "message": "Not found"}})
			return
		}
		spa(c)
	})
	return r
}

// spaHandler serves the built frontend from dir: real files when they exist,
// index.html as the fallback for client-side routes. It returns nil when dir
// has no build, leaving the server API-only.
func spaHandler(dir string) gin.HandlerFunc {
	root := http.Dir(dir)
	f, err := root.Open("index.html")
	if err != nil {
		slog.Warn("no frontend build, serving API only", "static_dir", dir)
		return nil
	}
	f.Close()

	fileServer := http.FileServer(root)
	index := filepath.Join(dir, "index.html")
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		// http.Dir.Open rejects path traversal; missing file -> SPA fallback.
		if f, err := root.Open(p); err == nil {
			f.Close()
			setCacheControl(c, p)
			fileServer.ServeHTTP(c.Writer, c.Request)
			return
		}
		setCacheControl(c, "/index.html")
		c.File(index)
	}
}

// setCacheControl applies long, immutable caching to Vite's content-hashed
// bundles (safe since any change produces a new filename) and short,
// revalidate-on-every-load caching to everything else, so index.html (and
// other un-hashed files like the manifest) always picks up the next deploy.
func setCacheControl(c *gin.Context, path string) {
	if strings.HasPrefix(path, "/assets/") {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		return
	}
	c.Header("Cache-Control", "public, max-age=0, must-revalidate")
}

// cors allows cross-origin API calls from the listed origins only. The app
// is normally served same-origin (the SPA and the API share a host), so with
// no CORS_ORIGINS configured this middleware isn't mounted at all and
// browsers refuse cross-origin calls.
func cors(origins []string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(origins))
	for _, o := range origins {
		allowed[strings.TrimRight(o, "/")] = true
	}
	return func(c *gin.Context) {
		c.Writer.Header().Add("Vary", "Origin")
		origin := c.GetHeader("Origin")
		if origin == "" || !allowed[origin] {
			c.Next()
			return
		}
		h := c.Writer.Header()
		h.Set("Access-Control-Allow-Origin", origin)
		h.Set("Access-Control-Expose-Headers", handlers.NextCursorHeader+", "+middleware.RequestIDHeader)
		if c.Request.Method == http.MethodOptions && c.GetHeader("Access-Control-Request-Method") != "" {
			h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			h.Set("Access-Control-Max-Age", "600")
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func activeDays(cfg *config.Config) int {
	if cfg.ActiveDays > 0 {
		return cfg.ActiveDays
	}
	return 30
}
