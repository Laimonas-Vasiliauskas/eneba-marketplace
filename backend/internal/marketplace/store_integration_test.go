package marketplace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCreateOrderCommitsKeysAndItems(t *testing.T) {
	store, pool := integrationStore(t)
	customerID, offerID, keyID := seedCheckout(t, pool, "success")

	order, err := store.CreateOrder(context.Background(), customerID, []OrderRequestItem{{SellerOfferID: offerID, Quantity: 1}})
	if err != nil {
		t.Fatalf("CreateOrder() error = %v", err)
	}
	if order.Status != "completed" || len(order.Keys) != 1 || order.Keys[0].DigitalKeyID != keyID || order.Keys[0].ActivationCode != "DEMO-success" {
		t.Fatalf("unexpected order response: %+v", order)
	}

	var keyStatus string
	var itemCount int
	if err := pool.QueryRow(context.Background(), `SELECT status FROM digital_keys WHERE id = $1`, keyID).Scan(&keyStatus); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM order_items WHERE order_id = $1`, order.ID).Scan(&itemCount); err != nil {
		t.Fatal(err)
	}
	if keyStatus != "sold" || itemCount != 1 {
		t.Fatalf("checkout was not persisted atomically: key=%s items=%d", keyStatus, itemCount)
	}
}

func TestCreateOrderRollsBackWhenStockIsInsufficient(t *testing.T) {
	store, pool := integrationStore(t)
	customerID, offerID, keyID := seedCheckout(t, pool, "rollback")

	_, err := store.CreateOrder(context.Background(), customerID, []OrderRequestItem{{SellerOfferID: offerID, Quantity: 2}})
	if !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("CreateOrder() error = %v, want ErrInsufficientStock", err)
	}

	var orderCount int
	var keyStatus string
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM orders`).Scan(&orderCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT status FROM digital_keys WHERE id = $1`, keyID).Scan(&keyStatus); err != nil {
		t.Fatal(err)
	}
	if orderCount != 0 || keyStatus != "available" {
		t.Fatalf("failed checkout left partial state: orders=%d key=%s", orderCount, keyStatus)
	}
}

func TestConcurrentCheckoutCannotSellSameKeyTwice(t *testing.T) {
	store, pool := integrationStore(t)
	customerID, offerID, keyID := seedCheckout(t, pool, "concurrent")

	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			_, err := store.CreateOrder(context.Background(), customerID, []OrderRequestItem{{SellerOfferID: offerID, Quantity: 1}})
			results <- err
		}()
	}
	close(start)
	wait.Wait()
	close(results)

	successes := 0
	stockConflicts := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrInsufficientStock):
			stockConflicts++
		default:
			t.Fatalf("unexpected concurrent checkout error: %v", err)
		}
	}
	var itemCount int
	var keyStatus string
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM order_items WHERE digital_key_id = $1`, keyID).Scan(&itemCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT status FROM digital_keys WHERE id = $1`, keyID).Scan(&keyStatus); err != nil {
		t.Fatal(err)
	}
	if successes != 1 || stockConflicts != 1 || itemCount != 1 || keyStatus != "sold" {
		t.Fatalf("key was not sold exactly once: successes=%d conflicts=%d items=%d status=%s", successes, stockConflicts, itemCount, keyStatus)
	}
}

func integrationStore(t *testing.T) (*Store, *pgxpool.Pool) {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run isolated PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	baseConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	adminPool, err := pgxpool.NewWithConfig(ctx, baseConfig)
	if err != nil {
		t.Fatalf("connect to TEST_DATABASE_URL: %v", err)
	}
	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		t.Fatalf("ping TEST_DATABASE_URL: %v", err)
	}

	schemaName := fmt.Sprintf("junie_test_%d", time.Now().UnixNano())
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		adminPool.Close()
		t.Fatalf("create test schema: %v", err)
	}

	isolatedConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		dropTestSchema(t, adminPool, schemaName)
		adminPool.Close()
		t.Fatalf("parse isolated test connection: %v", err)
	}
	if isolatedConfig.ConnConfig.RuntimeParams == nil {
		isolatedConfig.ConnConfig.RuntimeParams = make(map[string]string)
	}
	isolatedConfig.ConnConfig.RuntimeParams["search_path"] = schemaName
	isolatedConfig.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	testPool, err := pgxpool.NewWithConfig(ctx, isolatedConfig)
	if err != nil {
		dropTestSchema(t, adminPool, schemaName)
		adminPool.Close()
		t.Fatalf("create isolated test connection: %v", err)
	}
	if err := testPool.Ping(ctx); err != nil {
		testPool.Close()
		dropTestSchema(t, adminPool, schemaName)
		adminPool.Close()
		t.Fatalf("ping isolated test connection: %v", err)
	}

	schemaSQL, err := os.ReadFile(filepath.Join("..", "..", "db", "schema.sql"))
	if err != nil {
		testPool.Close()
		dropTestSchema(t, adminPool, schemaName)
		adminPool.Close()
		t.Fatalf("read schema.sql: %v", err)
	}
	if _, err := testPool.Exec(ctx, string(schemaSQL)); err != nil {
		testPool.Close()
		dropTestSchema(t, adminPool, schemaName)
		adminPool.Close()
		t.Fatalf("apply schema.sql: %v", err)
	}

	t.Cleanup(func() {
		testPool.Close()
		dropTestSchema(t, adminPool, schemaName)
		adminPool.Close()
	})
	return NewStore(testPool), testPool
}

func seedCheckout(t *testing.T, pool *pgxpool.Pool, suffix string) (int64, int64, int64) {
	t.Helper()
	ctx := context.Background()
	var customerID, sellerID, productID, offerID, keyID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name, account_type)
		VALUES ($1, 'test-hash', 'Test Customer', 'customer') RETURNING id`,
		"customer-"+suffix+"@example.test").Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name, account_type)
		VALUES ($1, 'test-hash', 'Test Seller', 'seller') RETURNING id`,
		"seller-"+suffix+"@example.test").Scan(&sellerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO products (title, description, platform, region, category)
		VALUES ('Test Game', 'Integration test product', 'Steam', 'Global', 'Game') RETURNING id`).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO seller_offers (product_id, seller_id, price, currency, seller_rating)
		VALUES ($1, $2, 12.34, 'EUR', 4.5) RETURNING id`, productID, sellerID).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO digital_keys (seller_offer_id, activation_code)
		VALUES ($1, $2) RETURNING id`, offerID, "DEMO-"+suffix).Scan(&keyID); err != nil {
		t.Fatal(err)
	}
	return customerID, offerID, keyID
}

func dropTestSchema(t *testing.T, pool *pgxpool.Pool, schemaName string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, "DROP SCHEMA "+schemaName+" CASCADE"); err != nil {
		t.Errorf("drop integration test schema: %v", err)
	}
}