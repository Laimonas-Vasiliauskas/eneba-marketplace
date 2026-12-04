package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"eneba-marketplace/backend/internal/marketplace"
)

// Repository is implemented by the PostgreSQL store and replaced with a small
// in-memory fake in the HTTP handler tests.
type Repository interface {
	Health(context.Context) error
	ListProducts(context.Context, marketplace.ProductFilter) ([]marketplace.Product, error)
	GetProduct(context.Context, string) (marketplace.ProductDetails, error)
	CreateOrder(context.Context, int64, []marketplace.OrderRequestItem) (marketplace.CreatedOrder, error)
}

type API struct {
	repository    Repository
	allowedOrigin map[string]struct{}
}

func NewHandler(repository Repository, allowedOrigins []string) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		if origin = strings.TrimSpace(origin); origin != "" {
			allowed[origin] = struct{}{}
		}
	}
	return &API{repository: repository, allowedOrigin: allowed}
}

func (api *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	api.applyCORS(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == "/api/health":
		if r.Method != http.MethodGet {
			api.methodNotAllowed(w, http.MethodGet)
			return
		}
		api.health(w, r)
	case path == "/api/products":
		if r.Method != http.MethodGet {
			api.methodNotAllowed(w, http.MethodGet)
			return
		}
		api.listProducts(w, r)
	case strings.HasPrefix(path, "/api/products/") && !strings.Contains(strings.TrimPrefix(path, "/api/products/"), "/"):
		if r.Method != http.MethodGet {
			api.methodNotAllowed(w, http.MethodGet)
			return
		}
		api.getProduct(w, r, strings.TrimPrefix(path, "/api/products/"))
	case path == "/api/orders":
		if r.Method != http.MethodPost {
			api.methodNotAllowed(w, http.MethodPost)
			return
		}
		api.createOrder(w, r)
	default:
		writeError(w, http.StatusNotFound, "endpoint not found")
	}
}

func (api *API) applyCORS(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Origin")
	origin := r.Header.Get("Origin")
	if _, ok := api.allowedOrigin[origin]; ok {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Max-Age", "600")
	}
}

func (api *API) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := api.repository.Health(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database is unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "ok"})
}

func (api *API) listProducts(w http.ResponseWriter, r *http.Request) {
	products, err := api.repository.ListProducts(r.Context(), marketplace.ProductFilter{
		Query: r.URL.Query().Get("q"), Platform: r.URL.Query().Get("platform"),
		Region: r.URL.Query().Get("region"),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load products")
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (api *API) getProduct(w http.ResponseWriter, r *http.Request, idOrSlug string) {
	product, err := api.repository.GetProduct(r.Context(), idOrSlug)
	if errors.Is(err, marketplace.ErrNotFound) {
		writeError(w, http.StatusNotFound, "product not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load product")
		return
	}
	writeJSON(w, http.StatusOK, product)
}

type createOrderRequest struct {
	CustomerID int64                        `json:"customer_id"`
	Items      []marketplace.OrderRequestItem `json:"items"`
}

func (api *API) createOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request createOrderRequest
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	if request.CustomerID < 1 || len(request.Items) == 0 {
		writeError(w, http.StatusBadRequest, "customer_id and at least one item are required")
		return
	}
	for _, item := range request.Items {
		if item.SellerOfferID < 1 || item.Quantity < 1 {
			writeError(w, http.StatusBadRequest, "each item needs a positive seller_offer_id and quantity")
			return
		}
	}

	order, err := api.repository.CreateOrder(r.Context(), request.CustomerID, request.Items)
	switch {
	case errors.Is(err, marketplace.ErrInvalidOrder):
		writeError(w, http.StatusBadRequest, "customer or order items are invalid")
	case errors.Is(err, marketplace.ErrInsufficientStock):
		writeError(w, http.StatusConflict, "not enough keys are available for this order")
	case errors.Is(err, marketplace.ErrCurrencyMismatch):
		writeError(w, http.StatusUnprocessableEntity, "offers in one order must use the same currency")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "could not complete order")
	default:
		writeJSON(w, http.StatusCreated, order)
	}
}

func (api *API) methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed+", OPTIONS")
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}