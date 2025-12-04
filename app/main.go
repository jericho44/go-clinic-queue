package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	swaggerFiles "github.com/swaggo/files"
	httpSwagger "github.com/swaggo/http-swagger"

	docs "clinic-queue/docs"
)

type App struct {
	db   *pgxpool.Pool
	repo *QueueRepository
}

// ==== Swagger global info ====
//
// @title           Clinic Queue API
// @version         1.0
// @description     Simple REST API untuk sistem antrian klinik (multi poli, per hari).
// @BasePath        /api
// @schemes         http
// ===============================

// ErrorResponse standar.
type ErrorResponse struct {
	Error   string `json:"error,omitempty"`
	Message string `json:"message,omitempty"`
}

// Request & Response types untuk Swagger

type TakeQueueRequest struct {
	Clinic string `json:"clinic"` // nama poli, contoh: umum, gigi
	Name   string `json:"name"`
	Phone  string `json:"phone"`
}

type CallNextRequest struct {
	Clinic string `json:"clinic"`
}

type TakeQueueResponse struct {
	Message string      `json:"message"`
	Data    QueueTicket `json:"data"`
}

type CallNextResponse struct {
	Message string      `json:"message"`
	Data    QueueTicket `json:"data"`
}

type ListQueueResponse struct {
	Data []QueueTicket `json:"data"`
}

func main() {
	dbURL := buildDBURL()

	ctx := context.Background()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		log.Fatalf("failed to parse db config: %v", err)
	}
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.Fatalf("failed to connect db: %v", err)
	}
	defer db.Close()

	// Jalankan migrasi schema
	if err := RunMigrations(ctx, db); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}

	app := &App{
		db:   db,
		repo: NewQueueRepository(db),
	}

	// setup Swagger info at runtime
	docs.SwaggerInfo.Title = "Clinic Queue API"
	docs.SwaggerInfo.Version = "1.0"
	docs.SwaggerInfo.BasePath = "/api"
	// host-nya bisa disesuaikan dengan environment
	docs.SwaggerInfo.Host = "localhost:" + getEnv("PORT", "8080")

	mux := http.NewServeMux()

	// API endpoints
	mux.HandleFunc("/api/queue/take", app.handleTakeQueue)
	mux.HandleFunc("/api/queue/next", app.handleCallNext)
	mux.HandleFunc("/api/queue/list", app.handleListQueue)
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OK"))
	})

	// Swagger UI: /swagger/index.html, /swagger/doc.json
	mux.Handle("/swagger/", httpSwagger.WrapHandler)

	_ = swaggerFiles.Handler // supaya import tidak unused (kalau pakai WrapHandler saja, ini boleh dihapus)

	port := getEnv("PORT", "8080")

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	log.Printf("Server running on :%s\n", port)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func buildDBURL() string {
	host := getEnv("DB_HOST", "localhost")
	port := getEnv("DB_PORT", "5432")
	user := getEnv("DB_USER", "clinic_user")
	pass := getEnv("DB_PASSWORD", "")
	name := getEnv("DB_NAME", "clinic_queue")

	return "postgres://" + user + ":" + pass + "@" + host + ":" + port + "/" + name + "?sslmode=disable"
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// handleTakeQueue godoc
// @Summary      Ambil nomor antrian klinik
// @Description  Membuat pasien (jika baru) dan mengambil nomor antrian berikutnya untuk klinik pada hari ini.
// @Tags         Queue
// @Accept       json
// @Produce      json
// @Param        body  body      TakeQueueRequest  true  "Payload ambil antrian"
// @Success      200   {object}  TakeQueueResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      500   {object}  ErrorResponse
// @Router       /queue/take [post]
func (a *App) handleTakeQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondJSON(w, http.StatusMethodNotAllowed, ErrorResponse{Error: "method not allowed"})
		return
	}

	var req TakeQueueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondJSON(w, http.StatusBadRequest, ErrorResponse{Error: "invalid json"})
		return
	}
	if req.Clinic == "" || req.Name == "" {
		respondJSON(w, http.StatusBadRequest, ErrorResponse{Error: "clinic and name are required"})
		return
	}

	ctx := r.Context()

	patientID, err := a.repo.CreatePatient(ctx, req.Name, req.Phone)
	if err != nil {
		log.Println("CreatePatient error:", err)
		respondJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "failed to create patient"})
		return
	}

	ticket, err := a.repo.TakeQueue(ctx, req.Clinic, patientID)
	if err != nil {
		log.Println("TakeQueue error:", err)
		respondJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "failed to take queue"})
		return
	}

	respondJSON(w, http.StatusOK, TakeQueueResponse{
		Message: "queue taken",
		Data:    *ticket,
	})
}

// handleCallNext godoc
// @Summary      Panggil antrian berikutnya
// @Description  Mengambil nomor antrian berstatus waiting paling kecil dan mengubahnya menjadi called.
// @Tags         Queue
// @Accept       json
// @Produce      json
// @Param        body  body      CallNextRequest  true  "Payload panggil antrian berikutnya"
// @Success      200   {object}  CallNextResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      500   {object}  ErrorResponse
// @Router       /queue/next [post]
func (a *App) handleCallNext(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondJSON(w, http.StatusMethodNotAllowed, ErrorResponse{Error: "method not allowed"})
		return
	}

	var req CallNextRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondJSON(w, http.StatusBadRequest, ErrorResponse{Error: "invalid json"})
		return
	}
	if req.Clinic == "" {
		respondJSON(w, http.StatusBadRequest, ErrorResponse{Error: "clinic is required"})
		return
	}

	ctx := r.Context()

	ticket, err := a.repo.CallNext(ctx, req.Clinic)
	if err != nil {
		respondJSON(w, http.StatusBadRequest, ErrorResponse{Error: "no waiting queue"})
		return
	}

	respondJSON(w, http.StatusOK, CallNextResponse{
		Message: "next queue called",
		Data:    *ticket,
	})
}

// handleListQueue godoc
// @Summary      List antrian klinik hari ini
// @Description  Menampilkan daftar antrian untuk klinik tertentu pada hari ini, bisa difilter status.
// @Tags         Queue
// @Accept       json
// @Produce      json
// @Param        clinic  query     string  true   "Nama klinik/poli (contoh: umum, gigi)"
// @Param        status  query     string  false  "Status queue (waiting, called, done, cancelled). Kosongkan untuk semua."
// @Success      200     {object}  ListQueueResponse
// @Failure      400     {object}  ErrorResponse
// @Failure      500     {object}  ErrorResponse
// @Router       /queue/list [get]
func (a *App) handleListQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondJSON(w, http.StatusMethodNotAllowed, ErrorResponse{Error: "method not allowed"})
		return
	}

	clinic := r.URL.Query().Get("clinic")
	status := r.URL.Query().Get("status") // optional
	if clinic == "" {
		respondJSON(w, http.StatusBadRequest, ErrorResponse{Error: "clinic is required"})
		return
	}

	ctx := r.Context()
	items, err := a.repo.ListToday(ctx, clinic, status)
	if err != nil {
		log.Println("ListToday error:", err)
		respondJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "failed to fetch queue"})
		return
	}

	respondJSON(w, http.StatusOK, ListQueueResponse{
		Data: items,
	})
}
