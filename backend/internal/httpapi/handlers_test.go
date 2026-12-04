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
	healthErr    error
	products     []marketplace.Product
	product      marketplace.ProductDetails
	productErr   error
	order        marketplace.CreatedOrder
	orderErr     error
	filter        marketplace.ProductFilter
	productLookup string
	orderCustomer int64
	orderItems    []marketplace.OrderRequestItem
}

func (fake *fakeRepository) Health(context.Context) error { return fake.healthErr }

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
	handler := NewHandler(repository, nil)
	body := `{"customer_id":7,"items":[{"seller_offer_id":3,"quantity":1}]}`
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(body)))

	if recorder.Code != http.StatusCreated || repository.orderCustomer != 7 || len(repository.orderItems) != 1 {
		t.Fatalf("unexpected checkout: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"activation_code":"DEMO-KEY"`) {
		t.Fatalf("response did not include purchased key: %s", recorder.Body.String())
	}
}

func TestCreateOrderMapsInsufficientStockToConflict(t *testing.T) {
	repository := &fakeRepository{orderErr: marketplace.ErrInsufficientStock}
	handler := NewHandler(repository, nil)
	body := `{"customer_id":7,"items":[{"seller_offer_id":3,"quantity":2}]}`
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(body)))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected 409 for insufficient stock, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCreateOrderRejectsMalformedAndExtraJSON(t *testing.T) {
	for _, body := range []string{`{"customer_id":7}`, `{"customer_id":7,"items":[]} {}`, `{"customer_id":7,"items":[],"unknown":true}`} {
		handler := NewHandler(&fakeRepository{}, nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/orders", strings.NewReader(body)))
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("body %q: expected 400, got %d", body, recorder.Code)
		}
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