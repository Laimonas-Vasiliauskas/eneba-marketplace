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

func TestRegisterLoginSessionsExpireAndRevoke(t *testing.T) {
	store, pool := integrationStore(t)
	ctx := context.Background()
	user, err := store.RegisterUser(ctx, "New.User@Example.Test", "correct-horse-42", "New User")
	if err != nil {
		t.Fatalf("RegisterUser() error = %v", err)
	}
	if user.Email != "new.user@example.test" {
		t.Fatalf("email was not normalized: %q", user.Email)
	}
	if _, err := store.RegisterUser(ctx, "NEW.USER@example.test", "correct-horse-42", "Duplicate"); !errors.Is(err, ErrEmailExists) {
		t.Fatalf("case-insensitive duplicate email error = %v, want ErrEmailExists", err)
	}
	if _, err := store.AuthenticateUser(ctx, user.Email, "incorrect-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password error = %v, want ErrInvalidCredentials", err)
	}
	loggedIn, err := store.AuthenticateUser(ctx, "NEW.USER@EXAMPLE.TEST", "correct-horse-42")
	if err != nil || loggedIn.ID != user.ID {
		t.Fatalf("AuthenticateUser() = %+v, %v", loggedIn, err)
	}

	session, err := store.CreateSession(ctx, user)
	if err != nil || session.Token == "" {
		t.Fatalf("CreateSession() = %+v, %v", session, err)
	}
	var storedHash []byte
	if err := pool.QueryRow(ctx, `SELECT token_hash FROM auth_sessions WHERE user_id = $1`, user.ID).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if len(storedHash) != 32 {
		t.Fatalf("session token hash has unexpected length %d", len(storedHash))
	}
	if authenticated, err := store.GetSessionUser(ctx, session.Token); err != nil || authenticated.ID != user.ID {
		t.Fatalf("GetSessionUser() = %+v, %v", authenticated, err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE auth_sessions
		SET created_at = CURRENT_TIMESTAMP - INTERVAL '2 days',
		    expires_at = CURRENT_TIMESTAMP - INTERVAL '1 second'
		WHERE user_id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetSessionUser(ctx, session.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expired session error = %v, want ErrUnauthorized", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE auth_sessions SET expires_at = CURRENT_TIMESTAMP + INTERVAL '1 day' WHERE user_id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeSession(ctx, session.Token); err != nil {
		t.Fatalf("RevokeSession() error = %v", err)
	}
	if _, err := store.GetSessionUser(ctx, session.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("revoked session error = %v, want ErrUnauthorized", err)
	}
}

func TestOrderHistoryAndPurchasedKeysAreScopedToCustomer(t *testing.T) {
	store, _ := integrationStore(t)
	firstCustomer, firstOffer, _ := seedCheckout(t, store.pool, "history-first")
	secondCustomer, secondOffer, _ := seedCheckout(t, store.pool, "history-second")
	firstOrder, err := store.CreateOrder(context.Background(), firstCustomer, []OrderRequestItem{{SellerOfferID: firstOffer, Quantity: 1}})
	if err != nil {
		t.Fatalf("first CreateOrder() error = %v", err)
	}
	secondOrder, err := store.CreateOrder(context.Background(), secondCustomer, []OrderRequestItem{{SellerOfferID: secondOffer, Quantity: 1}})
	if err != nil {
		t.Fatalf("second CreateOrder() error = %v", err)
	}

	for _, owner := range []struct {
		customerID int64
		order      CreatedOrder
		other      CreatedOrder
	}{{firstCustomer, firstOrder, secondOrder}, {secondCustomer, secondOrder, firstOrder}} {
		orders, err := store.ListOrders(context.Background(), owner.customerID)
		if err != nil {
			t.Fatalf("ListOrders(%d) error = %v", owner.customerID, err)
		}
		if len(orders) != 1 || orders[0].ID != owner.order.ID || len(orders[0].Keys) != 1 || orders[0].Keys[0].DigitalKeyID != owner.order.Keys[0].DigitalKeyID {
			t.Fatalf("customer %d received another customer's order or keys: %+v", owner.customerID, orders)
		}
		if orders[0].ID == owner.other.ID || orders[0].Keys[0].ActivationCode == owner.other.Keys[0].ActivationCode {
			t.Fatalf("customer %d history exposed another customer's purchase", owner.customerID)
		}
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

func TestGetHomepageUsesSeededContentAndAvailableOffers(t *testing.T) {
	store, pool := integrationStore(t)
	homepage, err := store.GetHomepage(context.Background())
	if err != nil {
		t.Fatalf("GetHomepage() error = %v", err)
	}
	if homepage.Hero == nil || homepage.Hero.Title != "Your next adventure starts here" || homepage.Hero.Product == nil {
		t.Fatalf("unexpected seeded hero: %+v", homepage.Hero)
	}
	if len(homepage.Blocks) != 2 || homepage.Blocks[0].Title != "Best Sellers" || homepage.Blocks[1].Title != "Featured offers" {
		t.Fatalf("unexpected homepage blocks: %+v", homepage.Blocks)
	}
	if len(homepage.Blocks[0].Products) == 0 || homepage.Blocks[0].Products[0].ID != 1 {
		t.Fatalf("fresh best-seller fallback did not prefer featured stock: %+v", homepage.Blocks[0].Products)
	}
	if len(homepage.Blocks[1].Products) == 0 {
		t.Fatal("seeded featured offers should have available stock")
	}

	if _, err := pool.Exec(context.Background(), `
		UPDATE digital_keys
		SET status = 'sold', sold_at = CURRENT_TIMESTAMP
		WHERE seller_offer_id IN (SELECT id FROM seller_offers WHERE product_id = 1)`); err != nil {
		t.Fatal(err)
	}
	homepage, err = store.GetHomepage(context.Background())
	if err != nil {
		t.Fatalf("GetHomepage() after stock update error = %v", err)
	}
	for _, product := range homepage.Blocks[1].Products {
		if product.ID == 1 {
			t.Fatal("featured offer without available stock appeared on the homepage")
		}
	}
}

func TestGetHomepageRanksCompletedSales(t *testing.T) {
	store, pool := integrationStore(t)
	ctx := context.Background()
	var keyID, orderID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM digital_keys WHERE seller_offer_id = 5 AND status = 'available' ORDER BY id LIMIT 1`).Scan(&keyID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE digital_keys SET status = 'sold', sold_at = CURRENT_TIMESTAMP WHERE id = $1`, keyID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO orders (order_number, customer_id, status, currency)
		VALUES ('ORD-HOMEPAGE-TEST', 7, 'completed', 'EUR') RETURNING id`).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO order_items (order_id, line_number, seller_offer_id, product_id, digital_key_id, unit_price)
		VALUES ($1, 1, 5, 3, $2, 12.99)`, orderID, keyID); err != nil {
		t.Fatal(err)
	}

	homepage, err := store.GetHomepage(ctx)
	if err != nil {
		t.Fatalf("GetHomepage() error = %v", err)
	}
	if len(homepage.Blocks[0].Products) == 0 || homepage.Blocks[0].Products[0].ID != 3 {
		t.Fatalf("completed sales did not rank first: %+v", homepage.Blocks[0].Products)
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
	seedSQL, err := os.ReadFile(filepath.Join("..", "..", "db", "seed.sql"))
	if err != nil {
		testPool.Close()
		dropTestSchema(t, adminPool, schemaName)
		adminPool.Close()
		t.Fatalf("read seed.sql: %v", err)
	}
	if _, err := testPool.Exec(ctx, string(seedSQL)); err != nil {
		testPool.Close()
		dropTestSchema(t, adminPool, schemaName)
		adminPool.Close()
		t.Fatalf("apply seed.sql: %v", err)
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