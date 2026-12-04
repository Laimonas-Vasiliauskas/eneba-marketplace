package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eneba-marketplace/backend/internal/marketplace"
)

type fakeRepository struct {
	healthErr     error
	homepage      marketplace.Homepage
	homepageErr   error
	products      []marketplace.Product
	product       marketplace.ProductDetails
	productErr    error
	order         marketplace.CreatedOrder
	orderErr      error
	filter        marketplace.ProductFilter
	productLookup string
	orderCustomer int64
	orderItems    []marketplace.OrderRequestItem
	authUser      marketplace.User
	registerErr   error
	loginErr      error
	orders        []marketplace.CreatedOrder
	ordersUser    int64
	revokedToken  string
}

func (fake *fakeRepository) Health(context.Context) error { return fake.healthErr }

func (fake *fakeRepository) RegisterUser(_ context.Context, email, _, displayName string) (marketplace.User, error) {
	if fake.registerErr != nil {
		return marketplace.User{}, fake.registerErr
	}
	return marketplace.User{ID: 22, Email: email, DisplayName: displayName}, nil
}

func (fake *fakeRepository) AuthenticateUser(context.Context, string, string) (marketplace.User, error) {
	if fake.loginErr != nil {
		return marketplace.User{}, fake.loginErr
	}
	return fake.user(), nil
}

func (fake *fakeRepository) CreateSession(_ context.Context, user marketplace.User) (marketplace.AuthSession, error) {
	return marketplace.AuthSession{Token: "valid-token", User: user}, nil
}

func (fake *fakeRepository) GetSessionUser(_ context.Context, token string) (marketplace.User, error) {
	if token != "valid-token" {
		return marketplace.User{}, marketplace.ErrUnauthorized
	}
	return fake.user(), nil
}

func (fake *fakeRepository) RevokeSession(_ context.Context, token string) error {
	fake.revokedToken = token
	return nil
}

func (fake *fakeRepository) ListOrders(_ context.Context, customerID int64) ([]marketplace.CreatedOrder, error) {
	fake.ordersUser = customerID
	return fake.orders, nil
}

func (fake *fakeRepository) user() marketplace.User {
	if fake.authUser.ID == 0 {
		return marketplace.User{ID: 7, Email: "customer@example.test", DisplayName: "Customer"}
	}
	return fake.authUser
}

func (fake *fakeRepository) GetHomepage(context.Context) (marketplace.Homepage, error) {
	return fake.homepage, fake.homepageErr
}

func (fake *fakeRepository) ListProducts(_ context.Context, filter marketplace.ProductFilter) ([]marketplace.Product, error) {
	fake.filter = filter
	return fake.products, nil
}

func (fake *fakeRepository) GetProduct(_ context.Context, idOrSlug string) (marketplace.ProductDetails, error) {
	fake.productLookup = idOrSlug
	return fake.product, fake.productErr
}

func (fake *fakeRepository) CreateOrder(_ context.Context, customerID int64, items []marketplace.OrderRequestItem) (marketplace.CreatedOrder, error) {
	fake.orderCustomer = customerID
	fake.orderItems = items
	return fake.order, fake.orderErr
}

func TestHealthAndCORS(t *testing.T) {
	repository := &fakeRepository{}
	handler := NewHandler(repository, []string{"http://localhost:5173"})

	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("unexpected health response: status=%d headers=%v", recorder.Code, recorder.Header())
	}
	if !strings.Contains(recorder.Body.String(), `"database":"ok"`) {
		t.Fatalf("health response missing database status: %s", recorder.Body.String())
	}

	preflight := httptest.NewRequest(http.MethodOptions, "/api/orders", nil)
	preflight.Header.Set("Origin", "http://localhost:5173")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	preflightRecorder := httptest.NewRecorder()
	handler.ServeHTTP(preflightRecorder, preflight)
	if preflightRecorder.Code != http.StatusNoContent || preflightRecorder.Header().Get("Access-Control-Allow-Methods") == "" {
		t.Fatalf("unexpected CORS preflight: status=%d headers=%v", preflightRecorder.Code, preflightRecorder.Header())
	}
}

func TestListProductsPassesOptionalFilters(t *testing.T) {
	repository := &fakeRepository{products: []marketplace.Product{{ID: 2, Title: "Hades", AvailableStock: 3}}}
	handler := NewHandler(repository, nil)
	request := httptest.NewRequest(http.MethodGet, "/api/products?q=Hades&platform=Steam&region=Global", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK || repository.filter != (marketplace.ProductFilter{Query: "Hades", Platform: "Steam", Region: "Global"}) {
		t.Fatalf("filters or status incorrect: status=%d filters=%+v", recorder.Code, repository.filter)
	}
	if !strings.Contains(recorder.Body.String(), `"available_stock":3`) {
		t.Fatalf("product JSON missing stock: %s", recorder.Body.String())
	}
}

func TestGetHomepageReturnsDatabaseContent(t *testing.T) {
	repository := &fakeRepository{homepage: marketplace.Homepage{
		Hero: &marketplace.HomepageHero{Title: "Sample promo", CTALabel: "Explore"},
		Blocks: []marketplace.HomepageBlock{{
			Key: "best_sellers", Title: "Top sellers",
			Products: []marketplace.Product{{ID: 2, Title: "Hades", AvailableStock: 3}},
		}},
	}}
	handler := NewHandler(repository, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/homepage", nil))

	body := recorder.Body.String()
	if recorder.Code != http.StatusOK || !strings.Contains(body, `"title":"Sample promo"`) ||
		!strings.Contains(body, `"title":"Top sellers"`) || !strings.Contains(body, `"title":"Hades"`) {
		t.Fatalf("unexpected homepage response: status=%d body=%s", recorder.Code, body)
	}
}

func TestGetHomepageMapsRepositoryFailure(t *testing.T) {
	repository := &fakeRepository{homepageErr: errors.New("database unavailable")}
	handler := NewHandler(repository, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/homepage", nil))
	if recorder.Code != http.StatusInternalServerError || !strings.Contains(recorder.Body.String(), `"error":"could not load homepage"`) {
		t.Fatalf("unexpected homepage error response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestProductDetailsUsesIDOrSlugAndReturnsOffers(t *testing.T) {
	repository := &fakeRepository{product: marketplace.ProductDetails{
		Product: marketplace.Product{ID: 2, Slug: "hades-2", Title: "Hades"},
		SellerOffers: []marketplace.SellerOffer{{ID: 8, SellerName: "Pixel Supply", Price: 23.99}},
	}}
	handler := NewHandler(repository, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/products/hades-2", nil))

	if recorder.Code != http.StatusOK || repository.productLookup != "hades-2" || !strings.Contains(recorder.Body.String(), `"seller_offers"`) {
		t.Fatalf("unexpected details response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestCreateOrderReturnsPurchasedKeys(t *testing.T) {
	repository := &fakeRepository{order: marketplace.CreatedOrder{
		ID: 11, OrderNumber: "ORD-TEST", Status: "completed", Currency: "EUR", Total: 23.99,
		Keys: []marketplace.PurchasedKey{{DigitalKeyID: 14, ActivationCode: "DEMO-KEY"}},
	}}
	repository.authUser = marketplace.User{ID: 42, Email: "owner@example.test", DisplayName: "Owner"}
	handler := NewHandler(repository, nil)
	body := `{"items":[{"seller_offer_id":3,"quantity":1}]}`
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer valid-token")
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated || repository.orderCustomer != 42 || len(repository.orderItems) != 1 {
		t.Fatalf("unexpected checkout: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"activation_code":"DEMO-KEY"`) {
		t.Fatalf("response did not include purchased key: %s", recorder.Body.String())
	}
}

func TestCreateOrderMapsInsufficientStockToConflict(t *testing.T) {
	repository := &fakeRepository{orderErr: marketplace.ErrInsufficientStock}
	handler := NewHandler(repository, nil)
	body := `{"items":[{"seller_offer_id":3,"quantity":2}]}`
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer valid-token")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected 409 for insufficient stock, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCreateOrderRejectsMalformedAndExtraJSON(t *testing.T) {
	for _, body := range []string{`{}`, `{"items":[]} {}`, `{"customer_id":7,"items":[]}`} {
		handler := NewHandler(&fakeRepository{}, nil)
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer valid-token")
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("body %q: expected 400, got %d", body, recorder.Code)
		}
	}
}

func TestAuthRegistrationAndLoginIssueSessions(t *testing.T) {
	for _, endpoint := range []struct {
		path   string
		method string
		body   string
		status int
	}{
		{path: "/api/auth/register", method: http.MethodPost, body: `{"email":"person@example.test","password":"password123","display_name":"New Person"}`, status: http.StatusCreated},
		{path: "/api/auth/login", method: http.MethodPost, body: `{"email":"person@example.test","password":"password123"}`, status: http.StatusOK},
	} {
		handler := NewHandler(&fakeRepository{}, nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(endpoint.method, endpoint.path, strings.NewReader(endpoint.body)))
		if recorder.Code != endpoint.status || !strings.Contains(recorder.Body.String(), `"token":"valid-token"`) || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("unexpected %s response: status=%d body=%s headers=%v", endpoint.path, recorder.Code, recorder.Body.String(), recorder.Header())
		}
	}
}

func TestAuthRejectsBadCredentialsAndInvalidRegistration(t *testing.T) {
	tests := []struct {
		path   string
		body   string
		status int
		err    error
	}{
		{path: "/api/auth/login", body: `{"email":"person@example.test","password":"wrong"}`, status: http.StatusUnauthorized, err: marketplace.ErrInvalidCredentials},
		{path: "/api/auth/register", body: `{"email":"person@example.test","password":"short","display_name":"Person"}`, status: http.StatusBadRequest, err: marketplace.ErrInvalidRegistration},
		{path: "/api/auth/register", body: `{"email":"person@example.test","password":"password123","display_name":"Person"}`, status: http.StatusConflict, err: marketplace.ErrEmailExists},
	}
	for _, test := range tests {
		repository := &fakeRepository{}
		if test.path == "/api/auth/login" {
			repository.loginErr = test.err
		} else {
			repository.registerErr = test.err
		}
		recorder := httptest.NewRecorder()
		NewHandler(repository, nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body)))
		if recorder.Code != test.status {
			t.Errorf("%s: expected %d, got %d: %s", test.path, test.status, recorder.Code, recorder.Body.String())
		}
	}
}

func TestProtectedOrderEndpointsRequireValidSession(t *testing.T) {
	for _, request := range []struct{ method, path, body string }{
		{method: http.MethodPost, path: "/api/orders", body: `{"items":[{"seller_offer_id":3,"quantity":1}]}`},
		{method: http.MethodGet, path: "/api/orders"},
	} {
		for _, token := range []string{"", "Bearer expired-token"} {
			repository := &fakeRepository{}
			req := httptest.NewRequest(request.method, request.path, strings.NewReader(request.body))
			if token != "" {
				req.Header.Set("Authorization", token)
			}
			recorder := httptest.NewRecorder()
			NewHandler(repository, nil).ServeHTTP(recorder, req)
			if recorder.Code != http.StatusUnauthorized || repository.orderCustomer != 0 || repository.ordersUser != 0 {
				t.Errorf("%s %s with %q was not rejected: status=%d", request.method, request.path, token, recorder.Code)
			}
		}
	}
}

func TestOrderHistoryUsesAuthenticatedOwnerAndLogoutRevokesToken(t *testing.T) {
	repository := &fakeRepository{
		authUser: marketplace.User{ID: 81, Email: "owner@example.test", DisplayName: "Owner"},
		orders:   []marketplace.CreatedOrder{{ID: 19, Keys: []marketplace.PurchasedKey{{ActivationCode: "OWNED-KEY"}}}},
	}
	handler := NewHandler(repository, nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/orders", nil)
	request.Header.Set("Authorization", "Bearer valid-token")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || repository.ordersUser != 81 || !strings.Contains(recorder.Body.String(), "OWNED-KEY") {
		t.Fatalf("history was not scoped to the current user: status=%d user=%d body=%s", recorder.Code, repository.ordersUser, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	request.Header.Set("Authorization", "Bearer valid-token")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent || repository.revokedToken != "valid-token" {
		t.Fatalf("logout did not revoke the current session: status=%d token=%q", recorder.Code, repository.revokedToken)
	}
}

func TestHealthReportsDatabaseFailure(t *testing.T) {
	handler := NewHandler(&fakeRepository{healthErr: errors.New("connection refused")}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when database is unavailable, got %d", recorder.Code)
	}
}