package main

import (
	"context"
	"strings"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	graphqlHandler "github.com/graphql-go/handler"
	"github.com/innowebix/innowebix/internal/auth"
	"github.com/innowebix/innowebix/internal/core"
	"github.com/innowebix/innowebix/internal/event"
	gql "github.com/innowebix/innowebix/internal/graphql"
	"github.com/innowebix/innowebix/internal/storage"
	"github.com/innowebix/innowebix/internal/worker"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("InnoWebix Business Suite - metadata-first ERP kernel")
		fmt.Println("Usage: innowebix [dev|serve|lite]")
		return
	}

	switch os.Args[1] {
	case "dev":
		runDev()
	default:
		fmt.Printf("Unknown command: %s\n", os.Args[1])
	}
}

func runDev() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	dbURL := "postgres://postgres:helixdev@localhost:5432/innowebix?sslmode=disable"
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("Unable to connect to database: %v\n", err)
	}
	defer pool.Close()

	if err := core.RunMigrations(dbURL, "./migrations"); err != nil {
		log.Printf("Migration warning: %v (continuing)", err)
	}

	auth.InitEntra(pool)
	core.StartScheduler(pool)
	cache := core.NewMetadataCache(pool)
	if err := cache.Load(ctx); err != nil {
		log.Fatalf("Initial metadata load failed: %v\n", err)
	}
	go cache.Watch(ctx)

	enforcer := core.NewPolicyEnforcer(pool)

	var hookClient *worker.Client
	hookClient, err = worker.NewClient("localhost:50051")
	if err != nil {
		log.Printf("Warning: could not connect to hook worker: %v", err)
		hookClient = nil
	}

	nc, err := nats.Connect("nats://localhost:4222")
	if err != nil {
		log.Fatalf("NATS connection failed: %v", err)
	}
	defer nc.Close()

	publisher := event.NewPublisher(pool, nc)
	poller := event.NewPoller(pool, nc)
	poller.Start()
	defer poller.Stop()

	builder := gql.NewBuilder(pool, cache, enforcer, hookClient, publisher)

	minioClient, err := storage.NewMinioStorage("localhost:9000", "minioadmin", "minioadmin", "innowebix-docs")
	if err != nil {
		log.Printf("Warning: MinIO storage not available: %v", err)
		minioClient = nil
	}

	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		hctx, hcancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer hcancel()
		checks := map[string]string{}
		healthy := true
		if err := pool.Ping(hctx); err != nil {
			checks["postgres"] = "unhealthy: " + err.Error()
			healthy = false
		} else {
			checks["postgres"] = "ok"
		}
		if nc.IsConnected() {
			checks["nats"] = "ok"
		} else {
			checks["nats"] = "disconnected"
			healthy = false
		}
		var stuckCount int
		if err := pool.QueryRow(hctx, "SELECT count(*) FROM core.outbox WHERE sent_at IS NULL").Scan(&stuckCount); err == nil && stuckCount > 1000 {
			checks["outbox"] = fmt.Sprintf("%d unsent events", stuckCount)
			healthy = false
		} else {
			checks["outbox"] = "ok"
		}
		if hookClient != nil {
			_, werr := hookClient.CallBeforeSaveHook(hctx, "__health_check__", "__health__", nil, nil)
			if werr != nil {
				checks["worker"] = "unreachable: " + werr.Error()
				healthy = false
			} else {
				checks["worker"] = "ok"
			}
		} else {
			checks["worker"] = "not configured"
		}
		w.Header().Set("Content-Type", "application/json")
		if healthy {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": healthy,
			"checks": checks,
		})
	})

	// Metrics
	mux.HandleFunc("/metrics", core.MetricsHandler)

	// Public login
	
	// Entra ID routes (active only when ENTRA_CLIENT_ID is set)
	mux.HandleFunc("/auth/entra/login", auth.LoginHandler)
	mux.HandleFunc("/auth/entra/callback", auth.CallbackHandler(pool))
	mux.HandleFunc("/auth/entra/logout", auth.LogoutHandler(pool))

	mux.HandleFunc("/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var creds struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		var userID, tenantID int
		var passwordHash string
		err := pool.QueryRow(context.Background(),
			"SELECT id, tenant_id, password_hash FROM core._user WHERE name = $1",
			creds.Email).Scan(&userID, &tenantID, &passwordHash)
		if err == sql.ErrNoRows || !auth.CheckPassword(passwordHash, creds.Password) {
			http.Error(w, "invalid credentials", http.StatusUnauthorized)
			return
		} else if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		roles := []string{}
		rows, err := pool.Query(context.Background(),
			"SELECT r.name FROM core.role r JOIN core.user_role ur ON r.id = ur.role_id WHERE ur.user_id = $1", userID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var role string
				rows.Scan(&role)
				roles = append(roles, role)
			}
		}
		var tokenVersion int; pool.QueryRow(context.Background(), "SELECT COALESCE(token_version,1) FROM core._user WHERE id = $1", userID).Scan(&tokenVersion); 
		token, err := auth.GenerateToken(userID, tenantID, tokenVersion, roles)
		if err != nil {
			http.Error(w, "token generation failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"token": token})
	})

	// Public metadata
	mux.HandleFunc("/api/i18n", core.NewI18nHandler(pool).ServeHTTP)
	mux.HandleFunc("/api/introspect", cache.ServeIntrospect)
	mux.HandleFunc("/api/meta/", cache.ServeMeta)

	// Protected routes
	protected := http.NewServeMux()
	protected.HandleFunc("/api/financial/trial_balance", core.NewFinancialReportsHandler(pool).TrialBalance)
	protected.HandleFunc("/api/financial/profit_loss", core.NewFinancialReportsHandler(pool).ProfitLoss)
	protected.HandleFunc("/api/financial/balance_sheet", core.NewFinancialReportsHandler(pool).BalanceSheet)
	protected.HandleFunc("/", cache.ServeHTTP)

	// Export handler
	icalHandler := core.NewICalHandler(pool)
	exportHandler := core.NewExportHandler(pool, cache)
	protected.HandleFunc("/export/", exportHandler.ServeHTTP)

	// iCal feed

	// Upload handler (working)
	
    protected.HandleFunc("/export/payment_file", func(w http.ResponseWriter, r *http.Request) {
        rows, err := pool.Query(r.Context(), "SELECT v.name, vp.amount, vp.payment_date, vp.reference FROM finance.vendor_payment vp JOIN finance.vendor v ON vp.vendor_id = v.id WHERE vp.tenant_id = 1 AND vp.reference IS NOT NULL")
        if err != nil { http.Error(w, err.Error(), http.StatusInternalServerError); return }
        defer rows.Close()
        w.Header().Set("Content-Type", "text/csv")
        w.Write([]byte("Vendor,Amount,Date,Reference\n"))
        for rows.Next() {
            var name, ref string
            var amt float64
            var dt string
            rows.Scan(&name, &amt, &dt, &ref)
            w.Write([]byte(fmt.Sprintf("%s,%.2f,%s,%s\n", name, amt, dt, ref)))
        }
    })

	protected.HandleFunc("/import/bank_statement", core.NewBankImportHandler(pool).ServeHTTP)
	protected.HandleFunc("/upload/document", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "cannot parse form", http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "missing file", http.StatusBadRequest)
			return
		}
		defer file.Close()
		employeeID := r.FormValue("employee_id")
		if employeeID == "" {
			http.Error(w, "missing employee_id", http.StatusBadRequest)
			return
		}
		userID, _ := r.Context().Value(auth.UserIDKey).(int)
		sanitized := strings.ReplaceAll(header.Filename, "/", "_"); sanitized = strings.ReplaceAll(sanitized, "\\", "_"); objectName := fmt.Sprintf("%d/%s/%s", userID, employeeID, sanitized)
		path, err := minioClient.Upload(r.Context(), objectName, file, header.Size, header.Header.Get("Content-Type"))
		if err != nil {
			http.Error(w, "upload failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		tenantID, _ := r.Context().Value(auth.UserTenantKey).(int)
		_, err = pool.Exec(r.Context(),
			"INSERT INTO hcm.document (tenant_id, employee_id, file_name, file_type, file_size, storage_path, uploaded_by) VALUES ($1,$2,$3,$4,$5,$6,$7)",
			tenantID, employeeID, header.Filename, header.Header.Get("Content-Type"), header.Size, path, userID)
		if err != nil {
			http.Error(w, "db insert failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"status": "uploaded", "path": path})
	})

	// GraphQL
	protected.HandleFunc("/graphql", func(w http.ResponseWriter, r *http.Request) {
		userID, _ := r.Context().Value("user_id").(int)
		tenantID, _ := r.Context().Value("tenant_id").(int)
		roles, _ := r.Context().Value("user_roles").([]string)
		if userID == 0 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		user := &core.User{
			ID:       userID,
			TenantID: tenantID,
			Roles:    roles,
		}
		row := pool.QueryRow(r.Context(), "SELECT name, COALESCE(department,'') FROM core._user WHERE id = $1", userID)
		if row != nil {
			row.Scan(&user.Name, &user.Department)
		}
		ctx := context.WithValue(r.Context(), "user", user)
		ctx = context.WithValue(ctx, core.TenantKey, tenantID)
		schema, err := builder.BuildSchema()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h := graphqlHandler.New(&graphqlHandler.Config{
			Schema:   &schema,
			Pretty:   true,
			GraphiQL: true,
		})
		h.ServeHTTP(w, r.WithContext(ctx))
	})

	mux.Handle("/ical/team", auth.SessionMiddleware(pool)(http.HandlerFunc(icalHandler.ServeHTTP)))

	mux.Handle("/portal", auth.SessionMiddleware(pool)(http.HandlerFunc(core.NewPortalHandler(pool).ServeHTTP)))
	mux.Handle("/", auth.SessionMiddleware(pool)(protected))
	mux.Handle("/graphql", auth.SessionMiddleware(pool)(protected))
	mux.Handle("/export/", auth.SessionMiddleware(pool)(protected))
	mux.Handle("/ical/", auth.SessionMiddleware(pool)(protected))
	mux.Handle("/upload/", auth.SessionMiddleware(pool)(protected))

	// Rate limiter + depth limiter + CORS
	rl := core.NewRateLimiter(pool, 100, 200)
	handler := core.TraceMiddleware(core.QueryDepthLimiter(mux))
	handler = rl.Middleware(handler)
	handler = core.CorsMiddleware(handler)

	fmt.Println("InnoWebix kernel listening on :8080")
	fmt.Println("  GET  /healthz")
	fmt.Println("  GET  /metrics")
	fmt.Println("  POST /auth/login")
	fmt.Println("  /api/introspect")
	fmt.Println("  /api/meta/{entity}")
	fmt.Println("  /graphql           (JWT required)")
	fmt.Println("  /export/{entity}   (JWT required)")
	fmt.Println("  /upload/document   (JWT required)")

	go func() {
		if err := http.ListenAndServe(":8080", handler); err != nil {
			log.Fatalf("HTTP server: %v", err)
		}
	}()

	<-ctx.Done()
	fmt.Println("Shutting down...")
}
