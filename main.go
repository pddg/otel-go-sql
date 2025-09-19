package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/XSAM/otelsql"
	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
)

var tracer = otel.Tracer("otel-go-sql")

type Todo struct {
	ID          int       `json:"id" db:"id"`
	Title       string    `json:"title" db:"title"`
	Description string    `json:"description" db:"description"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

type TodoService struct {
	db *sqlx.DB
}

func NewTodoService(db *sqlx.DB) *TodoService {
	return &TodoService{db: db}
}

// CreateTodo creates a new todo item
func (s *TodoService) CreateTodo(ctx context.Context, title, description string) (*Todo, error) {
	ctx, span := tracer.Start(ctx, "TodoService.CreateTodo")
	defer span.End()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	query := `
		INSERT INTO todos (title, description, created_at)
		VALUES (?, ?, NOW())
	`
	result, err := tx.ExecContext(ctx, query, title, description)
	if err != nil {
		return nil, fmt.Errorf("failed to insert todo: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to get last insert id: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	// Get the created todo
	todo, err := s.GetTodoByID(ctx, int(id))
	if err != nil {
		return nil, fmt.Errorf("failed to get created todo: %w", err)
	}

	return todo, nil
}

// GetTodoByID retrieves a todo by its ID
func (s *TodoService) GetTodoByID(ctx context.Context, id int) (*Todo, error) {
	ctx, span := tracer.Start(ctx, "TodoService.GetTodoByID")
	defer span.End()
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	var todo Todo
	query := `SELECT id, title, description, created_at FROM todos WHERE id = ?`
	if err := tx.GetContext(ctx, &todo, query, id); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get todo: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &todo, nil
}

// GetAllTodos retrieves all todos
func (s *TodoService) GetAllTodos(ctx context.Context) ([]Todo, error) {
	ctx, span := tracer.Start(ctx, "TodoService.GetAllTodos")
	defer span.End()

	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	var todos []Todo
	query := `SELECT id, title, description, created_at FROM todos ORDER BY created_at DESC`
	if err := tx.SelectContext(ctx, &todos, query); err != nil {
		return nil, fmt.Errorf("failed to get todos: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return todos, nil
}

// GetTodosByIDs retrieves todos by multiple IDs using IN clause
func (s *TodoService) GetTodosByIDs(ctx context.Context, ids []int) ([]Todo, error) {
	ctx, span := tracer.Start(ctx, "TodoService.GetTodosByIDs")
	defer span.End()

	if len(ids) == 0 {
		return []Todo{}, nil
	}

	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	query, args, err := sqlx.In("SELECT id, title, description, created_at FROM todos WHERE id IN (?) ORDER BY created_at DESC", ids)
	if err != nil {
		return nil, fmt.Errorf("failed to build IN query: %w", err)
	}

	var todos []Todo
	if err := tx.SelectContext(ctx, &todos, query, args...); err != nil {
		return nil, fmt.Errorf("failed to get todos: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return todos, nil
}

type TodoHandler struct {
	service *TodoService
}

func NewTodoHandler(service *TodoService) *TodoHandler {
	return &TodoHandler{service: service}
}

type CreateTodoRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// CreateTodoHandler handles POST /todos
func (h *TodoHandler) CreateTodoHandler(w http.ResponseWriter, r *http.Request) {
	ctx, span := tracer.Start(r.Context(), "TodoHandler.CreateTodoHandler")
	defer span.End()
	var req CreateTodoRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if req.Title == "" {
		http.Error(w, "Title is required", http.StatusBadRequest)
		return
	}

	todo, err := h.service.CreateTodo(ctx, req.Title, req.Description)
	if err != nil {
		log.Printf("Failed to create todo: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(todo)
}

// GetTodoHandler handles GET /todos/{id}
func (h *TodoHandler) GetTodoHandler(w http.ResponseWriter, r *http.Request) {
	ctx, span := tracer.Start(r.Context(), "TodoHandler.GetTodoHandler")
	defer span.End()

	idStr := r.PathValue("id")
	span.SetAttributes(attribute.String("todo.id", idStr))

	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid todo ID", http.StatusBadRequest)
		return
	}

	todo, err := h.service.GetTodoByID(ctx, id)
	if err != nil {
		log.Printf("Failed to get todo: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	if todo == nil {
		http.Error(w, "Todo not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(todo)
}

// GetAllTodosHandler handles GET /todos
func (h *TodoHandler) GetAllTodosHandler(w http.ResponseWriter, r *http.Request) {
	ctx, span := tracer.Start(r.Context(), "TodoHandler.GetAllTodosHandler")
	defer span.End()

	todos, err := h.service.GetAllTodos(ctx)
	if err != nil {
		log.Printf("Failed to get todos: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(todos)
}

// GetTodosByIDsHandler handles GET /todos/batch?ids=1,2,3
func (h *TodoHandler) GetTodosByIDsHandler(w http.ResponseWriter, r *http.Request) {
	ctx, span := tracer.Start(r.Context(), "TodoHandler.GetTodosByIDsHandler")
	defer span.End()

	idsParam := r.URL.Query().Get("ids")
	if idsParam == "" {
		http.Error(w, "ids parameter is required", http.StatusBadRequest)
		return
	}

	span.SetAttributes(attribute.String("todo.ids", idsParam))

	// Parse comma-separated IDs
	idStrs := strings.Split(idsParam, ",")

	// Convert to integers
	var ids []int
	for _, idStr := range idStrs {
		idStr = strings.TrimSpace(idStr)
		if idStr == "" {
			continue
		}
		id, err := strconv.Atoi(idStr)
		if err != nil {
			http.Error(w, fmt.Sprintf("Invalid ID: %s", idStr), http.StatusBadRequest)
			return
		}
		ids = append(ids, id)
	}

	if len(ids) == 0 {
		http.Error(w, "No valid IDs provided", http.StatusBadRequest)
		return
	}

	todos, err := h.service.GetTodosByIDs(ctx, ids)
	if err != nil {
		log.Printf("Failed to get todos by IDs: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(todos)
}

func serve() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	exporter, err := otlptracegrpc.New(ctx)
	if err != nil {
		return fmt.Errorf("failed to create OTLP trace exporter: %w", err)
	}
	res, err := resource.New(ctx, resource.WithFromEnv())
	if err != nil {
		return fmt.Errorf("failed to create resource: %w", err)
	}
	tp := trace.NewTracerProvider(trace.WithBatcher(exporter), trace.WithResource(res))
	otel.SetTracerProvider(tp)
	defer func() {
		if err := tp.Shutdown(ctx); err != nil {
			log.Printf("Failed to shutdown TracerProvider: %v", err)
		}
	}()

	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "user:password@tcp(localhost:3306)/todoapp?parseTime=true"
	}
	db, err := otelsql.Open("mysql", dsn,
		otelsql.WithAttributes(
			semconv.DBSystemNameMySQL,
		),
		otelsql.WithAttributesGetter(attributeGetter),
		otelsql.WithSpanOptions(otelsql.SpanOptions{
			DisableErrSkip: true,
		}),
	)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	todoService := NewTodoService(sqlx.NewDb(db, "mysql"))
	todoHandler := NewTodoHandler(todoService)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /todos", todoHandler.GetAllTodosHandler)
	mux.HandleFunc("POST /todos", todoHandler.CreateTodoHandler)
	mux.HandleFunc("GET /todos/{id}", todoHandler.GetTodoHandler)
	mux.HandleFunc("GET /todos/batch", todoHandler.GetTodosByIDsHandler)

	srv := &http.Server{
		Addr:    ":8080",
		Handler: otelhttp.NewHandler(mux, "server"),
	}

	go func() {
		<-ctx.Done()
		log.Println("Shutting down server...")
		if err := srv.Shutdown(context.WithoutCancel(ctx)); err != nil {
			log.Printf("Server shutdown failed: %v", err)
		}
	}()

	log.Println("Server starting on :8080")
	if err := srv.ListenAndServe(); err != nil {
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("HTTP server failed: %w", err)
	}
	return nil
}

func attributeGetter(ctx context.Context, method otelsql.Method, query string, args []driver.NamedValue) []attribute.KeyValue {
	if len(args) == 0 {
		return nil
	}
	attrs := make([]attribute.KeyValue, len(args))
	for i, arg := range args {
		argName := arg.Name
		if argName == "" {
			argName = strconv.Itoa(arg.Ordinal)
		}
		attrs[i] = semconv.DBQueryParameter(argName, fmt.Sprintf("%v", arg.Value))
	}
	return attrs
}

func main() {
	if err := serve(); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
