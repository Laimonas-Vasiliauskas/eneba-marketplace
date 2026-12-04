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
	RegisterUser(context.Context, string, string, string) (marketplace.User, error)
	AuthenticateUser(context.Context, string, string) (marketplace.User, error)
	CreateSession(context.Context, marketplace.User) (marketplace.AuthSession, error)
	GetSessionUser(context.Context, string) (marketplace.User, error)
	RevokeSession(context.Context, string) error
	ListOrders(context.Context, int64) ([]marketplace.CreatedOrder, error)
	GetHomepage(context.Context) (marketplace.Homepage, error)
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
	case path == "/api/auth/register":
		if r.Method != http.MethodPost {
			api.methodNotAllowed(w, http.MethodPost)
			return
		}
		api.register(w, r)
	case path == "/api/auth/login":
		if r.Method != http.MethodPost {
			api.methodNotAllowed(w, http.MethodPost)
			return
		}
		api.login(w, r)
	case path == "/api/auth/me":
		if r.Method != http.MethodGet {
			api.methodNotAllowed(w, http.MethodGet)
			return
		}
		api.currentUser(w, r)
	case path == "/api/auth/logout":
		if r.Method != http.MethodPost {
			api.methodNotAllowed(w, http.MethodPost)
			return
		}
		api.logout(w, r)
	case path == "/api/homepage":
		if r.Method != http.MethodGet {
			api.methodNotAllowed(w, http.MethodGet)
			return
		}
		api.getHomepage(w, r)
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
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			api.methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
			return
		}
		user, ok := api.requireUser(w, r)
		if !ok {
			return
		}
		if r.Method == http.MethodGet {
			api.listOrders(w, r, user)
		} else {
			api.createOrder(w, r, user)
		}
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

func (api *API) getHomepage(w http.ResponseWriter, r *http.Request) {
	homepage, err := api.repository.GetHomepage(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load homepage")
		return
	}
	writeJSON(w, http.StatusOK, homepage)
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
	Items []marketplace.OrderRequestItem `json:"items"`
}

func (api *API) createOrder(w http.ResponseWriter, r *http.Request, user marketplace.User) {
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
	if len(request.Items) == 0 {
		writeError(w, http.StatusBadRequest, "at least one item is required")
		return
	}
	for _, item := range request.Items {
		if item.SellerOfferID < 1 || item.Quantity < 1 {
			writeError(w, http.StatusBadRequest, "each item needs a positive seller_offer_id and quantity")
			return
		}
	}

	order, err := api.repository.CreateOrder(r.Context(), user.ID, request.Items)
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
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, order)
	}
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (api *API) register(w http.ResponseWriter, r *http.Request) {
	var request registerRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	user, err := api.repository.RegisterUser(r.Context(), request.Email, request.Password, request.DisplayName)
	switch {
	case errors.Is(err, marketplace.ErrInvalidRegistration):
		writeError(w, http.StatusBadRequest, "enter a valid email, display name, and password of at least 8 characters")
	case errors.Is(err, marketplace.ErrEmailExists):
		writeError(w, http.StatusConflict, "an account with this email already exists")
	case err != nil:
		writeError(w, http.StatusInternalServerError, "could not create account")
	default:
		api.writeSession(w, r, user, http.StatusCreated)
	}
}

func (api *API) login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	user, err := api.repository.AuthenticateUser(r.Context(), request.Email, request.Password)
	if errors.Is(err, marketplace.ErrInvalidCredentials) {
		writeError(w, http.StatusUnauthorized, "email or password is incorrect")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign in")
		return
	}
	api.writeSession(w, r, user, http.StatusOK)
}

func (api *API) writeSession(w http.ResponseWriter, r *http.Request, user marketplace.User, status int) {
	session, err := api.repository.CreateSession(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create account session")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, session)
}

func (api *API) currentUser(w http.ResponseWriter, r *http.Request) {
	user, ok := api.requireUser(w, r)
	if ok {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, user)
	}
}

func (api *API) logout(w http.ResponseWriter, r *http.Request) {
	_, token, ok := api.userFromRequest(w, r)
	if !ok {
		return
	}
	if err := api.repository.RevokeSession(r.Context(), token); err != nil {
		writeError(w, http.StatusInternalServerError, "could not sign out")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "signed_out"})
}

func (api *API) listOrders(w http.ResponseWriter, r *http.Request, user marketplace.User) {
	orders, err := api.repository.ListOrders(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load order history")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, orders)
}

func (api *API) requireUser(w http.ResponseWriter, r *http.Request) (marketplace.User, bool) {
	user, _, ok := api.userFromRequest(w, r)
	return user, ok
}

func (api *API) userFromRequest(w http.ResponseWriter, r *http.Request) (marketplace.User, string, bool) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		writeError(w, http.StatusUnauthorized, "sign in to continue")
		return marketplace.User{}, "", false
	}
	user, err := api.repository.GetSessionUser(r.Context(), parts[1])
	if errors.Is(err, marketplace.ErrUnauthorized) {
		writeError(w, http.StatusUnauthorized, "your session has expired; sign in again")
		return marketplace.User{}, "", false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify account session")
		return marketplace.User{}, "", false
	}
	return user, parts[1], true
}

func decodeRequest(w http.ResponseWriter, r *http.Request, destination any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return false
	}
	return true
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