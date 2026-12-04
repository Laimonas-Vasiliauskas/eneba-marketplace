package marketplace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound           = errors.New("product not found")
	ErrInsufficientStock  = errors.New("not enough available keys")
	ErrInvalidOrder       = errors.New("invalid order")
	ErrCurrencyMismatch   = errors.New("all offers in an order must use the same currency")
	ErrInvalidRegistration = errors.New("invalid registration")
	ErrEmailExists         = errors.New("email already registered")
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrUnauthorized        = errors.New("invalid or expired session")
)

// Repository is the set of database operations used by the HTTP API.
type Repository interface {
	Health(context.Context) error
	RegisterUser(context.Context, string, string, string) (User, error)
	AuthenticateUser(context.Context, string, string) (User, error)
	CreateSession(context.Context, User) (AuthSession, error)
	GetSessionUser(context.Context, string) (User, error)
	RevokeSession(context.Context, string) error
	ListOrders(context.Context, int64) ([]CreatedOrder, error)
	GetHomepage(context.Context) (Homepage, error)
	ListProducts(context.Context, ProductFilter) ([]Product, error)
	GetProduct(context.Context, string) (ProductDetails, error)
	CreateOrder(context.Context, int64, []OrderRequestItem) (CreatedOrder, error)
}

// Store implements the marketplace repository using PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Health(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) GetHomepage(ctx context.Context) (Homepage, error) {
	type sectionContent struct {
		key         string
		title       string
		eyebrow     string
		description string
		imageURL    pgtype.Text
		ctaLabel    string
		productID   pgtype.Int8
	}

	rows, err := s.pool.Query(ctx, `
		SELECT section_key, title, COALESCE(eyebrow, ''), COALESCE(description, ''),
		       image_url, COALESCE(cta_label, ''), product_id
		FROM homepage_sections
		WHERE is_active = TRUE
		ORDER BY display_order, section_key`)
	if err != nil {
		return Homepage{}, fmt.Errorf("load homepage sections: %w", err)
	}

	sections := make([]sectionContent, 0)
	for rows.Next() {
		var section sectionContent
		if err := rows.Scan(&section.key, &section.title, &section.eyebrow,
			&section.description, &section.imageURL, &section.ctaLabel, &section.productID); err != nil {
			rows.Close()
			return Homepage{}, fmt.Errorf("read homepage section: %w", err)
		}
		sections = append(sections, section)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Homepage{}, fmt.Errorf("iterate homepage sections: %w", err)
	}
	rows.Close()

	homepage := Homepage{Blocks: make([]HomepageBlock, 0)}
	for _, section := range sections {
		switch section.key {
		case "hero":
			hero := &HomepageHero{
				Eyebrow: section.eyebrow, Title: section.title, Description: section.description,
				CTALabel: section.ctaLabel,
			}
			if section.imageURL.Valid {
				imageURL := section.imageURL.String
				hero.ImageURL = &imageURL
			}
			if section.productID.Valid {
				product, err := s.findProductByID(ctx, section.productID.Int64)
				if err != nil {
					return Homepage{}, fmt.Errorf("load homepage hero product: %w", err)
				}
				hero.Product = &product
			}
			homepage.Hero = hero
		case "best_sellers", "featured_offers":
			products, err := s.homepageProducts(ctx, section.key)
			if err != nil {
				return Homepage{}, err
			}
			homepage.Blocks = append(homepage.Blocks, HomepageBlock{
				Key: section.key, Title: section.title, Products: products,
			})
		}
	}
	return homepage, nil
}

func (s *Store) homepageProducts(ctx context.Context, sectionKey string) ([]Product, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+productFields+`
		FROM products AS p
		`+productInventoryJoin+`
		LEFT JOIN (
			SELECT oi.product_id, COUNT(*) AS units_sold
			FROM order_items AS oi
			JOIN orders AS o ON o.id = oi.order_id
			WHERE o.status = 'completed'
			GROUP BY oi.product_id
		) AS sales ON sales.product_id = p.id
		WHERE COALESCE(inventory.available_stock, 0) > 0
		  AND ($1 <> 'featured_offers' OR p.is_featured = TRUE)
		ORDER BY
			CASE WHEN $1 = 'best_sellers' THEN COALESCE(sales.units_sold, 0) ELSE 0 END DESC,
			CASE WHEN $1 = 'best_sellers' AND p.is_featured THEN 1 ELSE 0 END DESC,
			CASE WHEN $1 = 'featured_offers' THEN inventory.lowest_offer_price END ASC NULLS LAST,
			p.id
		LIMIT 8`, sectionKey)
	if err != nil {
		return nil, fmt.Errorf("load homepage products: %w", err)
	}
	defer rows.Close()

	products := make([]Product, 0)
	for rows.Next() {
		product, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("read homepage product: %w", err)
		}
		product.Slug = productSlug(product.Title, product.ID)
		products = append(products, product)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate homepage products: %w", err)
	}
	return products, nil
}

const productFields = `
	p.id, p.title, p.description, p.platform, p.region, p.category,
	p.cover_image_url, p.is_featured,
	inventory.lowest_offer_price, COALESCE(inventory.available_stock, 0)::bigint
`

const productInventoryJoin = `
	LEFT JOIN LATERAL (
		SELECT MIN(so.price)::float8 AS lowest_offer_price, COUNT(dk.id)::bigint AS available_stock
		FROM seller_offers AS so
		JOIN digital_keys AS dk ON dk.seller_offer_id = so.id AND dk.status = 'available'
		WHERE so.product_id = p.id AND so.is_active = TRUE
	) AS inventory ON TRUE
`

func (s *Store) ListProducts(ctx context.Context, filter ProductFilter) ([]Product, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+productFields+`
		FROM products AS p
		`+productInventoryJoin+`
		WHERE ($1 = '' OR p.title ILIKE '%' || $1 || '%' OR p.description ILIKE '%' || $1 || '%')
		  AND ($2 = '' OR p.platform ILIKE $2)
		  AND ($3 = '' OR p.region ILIKE $3)
		ORDER BY p.id`,
		strings.TrimSpace(filter.Query), strings.TrimSpace(filter.Platform), strings.TrimSpace(filter.Region))
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	products := make([]Product, 0)
	for rows.Next() {
		product, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("read product: %w", err)
		}
		products = append(products, product)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}
	return products, nil
}

func (s *Store) GetProduct(ctx context.Context, idOrSlug string) (ProductDetails, error) {
	var product Product
	var err error

	if id, parseErr := strconv.ParseInt(idOrSlug, 10, 64); parseErr == nil && id > 0 {
		product, err = s.findProductByID(ctx, id)
	} else if id, ok := productIDFromSlug(idOrSlug); ok {
		product, err = s.findProductByID(ctx, id)
		if err == nil && product.Slug != idOrSlug {
			err = ErrNotFound
		}
	} else {
		product, err = s.findProductBySlug(ctx, idOrSlug)
	}
	if err != nil {
		return ProductDetails{}, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT so.id, so.seller_id, u.display_name, so.price::float8, so.currency,
		       so.seller_rating::float8, so.rating_count, so.is_active,
		       COUNT(dk.id)::bigint AS available_stock
		FROM seller_offers AS so
		JOIN users AS u ON u.id = so.seller_id
		LEFT JOIN digital_keys AS dk ON dk.seller_offer_id = so.id AND dk.status = 'available'
		WHERE so.product_id = $1
		GROUP BY so.id, u.display_name
		ORDER BY so.price, so.id`, product.ID)
	if err != nil {
		return ProductDetails{}, fmt.Errorf("get seller offers: %w", err)
	}
	defer rows.Close()

	offers := make([]SellerOffer, 0)
	for rows.Next() {
		var offer SellerOffer
		if err := rows.Scan(&offer.ID, &offer.SellerID, &offer.SellerName, &offer.Price,
			&offer.Currency, &offer.SellerRating, &offer.RatingCount, &offer.IsActive,
			&offer.AvailableStock); err != nil {
			return ProductDetails{}, fmt.Errorf("read seller offer: %w", err)
		}
		offers = append(offers, offer)
	}
	if err := rows.Err(); err != nil {
		return ProductDetails{}, fmt.Errorf("iterate seller offers: %w", err)
	}

	return ProductDetails{Product: product, SellerOffers: offers}, nil
}

func (s *Store) findProductByID(ctx context.Context, id int64) (Product, error) {
	product, err := scanProduct(s.pool.QueryRow(ctx, `
		SELECT `+productFields+`
		FROM products AS p
		`+productInventoryJoin+`
		WHERE p.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrNotFound
	}
	if err != nil {
		return Product{}, fmt.Errorf("get product: %w", err)
	}
	product.Slug = productSlug(product.Title, product.ID)
	return product, nil
}

func (s *Store) findProductBySlug(ctx context.Context, slug string) (Product, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+productFields+`
		FROM products AS p
		`+productInventoryJoin+`
		WHERE trim(both '-' from regexp_replace(lower(p.title), '[^a-z0-9]+', '-', 'g')) = $1
		ORDER BY p.id
		LIMIT 2`, strings.ToLower(slug))
	if err != nil {
		return Product{}, fmt.Errorf("find product slug: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return Product{}, fmt.Errorf("find product slug: %w", err)
		}
		return Product{}, ErrNotFound
	}
	product, err := scanProduct(rows)
	if err != nil {
		return Product{}, fmt.Errorf("read product slug: %w", err)
	}
	if rows.Next() {
		return Product{}, ErrNotFound
	}
	if err := rows.Err(); err != nil {
		return Product{}, fmt.Errorf("iterate product slug: %w", err)
	}
	product.Slug = productSlug(product.Title, product.ID)
	return product, nil
}

type rowScanner interface {
	Scan(...any) error
}

func scanProduct(row rowScanner) (Product, error) {
	var product Product
	var lowestPrice pgtype.Float8
	err := row.Scan(&product.ID, &product.Title, &product.Description, &product.Platform,
		&product.Region, &product.Category, &product.CoverImageURL, &product.IsFeatured,
		&lowestPrice, &product.AvailableStock)
	if err != nil {
		return Product{}, err
	}
	product.Slug = productSlug(product.Title, product.ID)
	if lowestPrice.Valid {
		product.LowestOfferPrice = &lowestPrice.Float64
	}
	return product, nil
}

var slugSeparators = regexp.MustCompile(`[^a-z0-9]+`)

func productSlug(title string, id int64) string {
	base := slugSeparators.ReplaceAllString(strings.ToLower(title), "-")
	base = strings.Trim(base, "-")
	if base == "" {
		base = "product"
	}
	return fmt.Sprintf("%s-%d", base, id)
}

var trailingProductID = regexp.MustCompile(`-(\d+)$`)

func productIDFromSlug(slug string) (int64, bool) {
	match := trailingProductID.FindStringSubmatch(slug)
	if len(match) != 2 {
		return 0, false
	}
	id, err := strconv.ParseInt(match[1], 10, 64)
	return id, err == nil && id > 0
}

func (s *Store) CreateOrder(ctx context.Context, customerID int64, requestedItems []OrderRequestItem) (CreatedOrder, error) {
	quantities, offerIDs, err := normalizeOrderItems(customerID, requestedItems)
	if err != nil {
		return CreatedOrder{}, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return CreatedOrder{}, fmt.Errorf("begin checkout: %w", err)
	}
	defer tx.Rollback(ctx)

	var customerExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND account_type = 'customer')`, customerID).Scan(&customerExists); err != nil {
		return CreatedOrder{}, fmt.Errorf("validate customer: %w", err)
	}
	if !customerExists {
		return CreatedOrder{}, ErrInvalidOrder
	}

	selected := make([]selectedKey, 0)
	var currency string
	var totalCents int64
	for _, offerID := range offerIDs {
		offer, err := lockOffer(ctx, tx, offerID)
		if err != nil {
			return CreatedOrder{}, err
		}
		if currency == "" {
			currency = offer.currency
		} else if !strings.EqualFold(currency, offer.currency) {
			return CreatedOrder{}, ErrCurrencyMismatch
		}

		keys, err := lockAvailableKeys(ctx, tx, offerID, quantities[offerID])
		if err != nil {
			return CreatedOrder{}, err
		}
		if len(keys) != quantities[offerID] {
			return CreatedOrder{}, ErrInsufficientStock
		}
		for _, key := range keys {
			selected = append(selected, selectedKey{
				key: key, offerID: offerID, productID: offer.productID,
				productTitle: offer.productTitle, unitPriceCents: offer.priceCents,
				currency: offer.currency, sellerName: offer.sellerName,
			})
			totalCents += offer.priceCents
		}
	}

	orderNumber, err := newOrderNumber()
	if err != nil {
		return CreatedOrder{}, fmt.Errorf("create order number: %w", err)
	}
	var order CreatedOrder
	order.Currency = currency
	order.Status = "completed"
	order.Keys = make([]PurchasedKey, 0, len(selected))
	if err := tx.QueryRow(ctx, `
		INSERT INTO orders (order_number, customer_id, status, currency)
		VALUES ($1, $2, 'completed', $3)
		RETURNING id, order_number, placed_at`, orderNumber, customerID, currency).
		Scan(&order.ID, &order.OrderNumber, &order.PlacedAt); err != nil {
		return CreatedOrder{}, fmt.Errorf("create order: %w", err)
	}

	for index, item := range selected {
		result, err := tx.Exec(ctx, `
			UPDATE digital_keys
			SET status = 'sold', sold_at = CURRENT_TIMESTAMP
			WHERE id = $1 AND status = 'available'`, item.key.id)
		if err != nil {
			return CreatedOrder{}, fmt.Errorf("mark key sold: %w", err)
		}
		if result.RowsAffected() != 1 {
			return CreatedOrder{}, ErrInsufficientStock
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO order_items
				(order_id, line_number, seller_offer_id, product_id, digital_key_id, unit_price)
			VALUES ($1, $2, $3, $4, $5, (SELECT price FROM seller_offers WHERE id = $3))`,
			order.ID, index+1, item.offerID, item.productID, item.key.id); err != nil {
			return CreatedOrder{}, fmt.Errorf("save order item: %w", err)
		}

		order.Keys = append(order.Keys, PurchasedKey{
			DigitalKeyID: item.key.id, SellerOfferID: item.offerID,
			ProductID: item.productID, ProductTitle: item.productTitle,
			SellerName: item.sellerName, ActivationCode: item.key.activationCode,
			UnitPrice: float64(item.unitPriceCents) / 100,
			Currency: item.currency,
		})
	}
	order.Total = float64(totalCents) / 100

	if err := tx.Commit(ctx); err != nil {
		return CreatedOrder{}, fmt.Errorf("commit checkout: %w", err)
	}
	return order, nil
}

type offerForCheckout struct {
	productID    int64
	productTitle string
	priceCents   int64
	currency     string
	sellerName   string
}

type availableKey struct {
	id             int64
	activationCode string
}

type selectedKey struct {
	key          availableKey
	offerID      int64
	productID    int64
	productTitle string
	unitPriceCents int64
	currency     string
	sellerName   string
}

func lockOffer(ctx context.Context, tx pgx.Tx, offerID int64) (offerForCheckout, error) {
	var offer offerForCheckout
	var priceText string
	err := tx.QueryRow(ctx, `
		SELECT so.product_id, p.title, so.price::text, so.currency, u.display_name
		FROM seller_offers AS so
		JOIN products AS p ON p.id = so.product_id
		JOIN users AS u ON u.id = so.seller_id
		WHERE so.id = $1 AND so.is_active = TRUE
		FOR SHARE OF so`, offerID).
		Scan(&offer.productID, &offer.productTitle, &priceText, &offer.currency, &offer.sellerName)
	if errors.Is(err, pgx.ErrNoRows) {
		return offerForCheckout{}, ErrInvalidOrder
	}
	if err != nil {
		return offerForCheckout{}, fmt.Errorf("load seller offer: %w", err)
	}
	offer.priceCents, err = numericCents(priceText)
	if err != nil {
		return offerForCheckout{}, fmt.Errorf("parse seller offer price: %w", err)
	}
	offer.currency = strings.TrimSpace(offer.currency)
	return offer, nil
}

func numericCents(value string) (int64, error) {
	parts := strings.SplitN(value, ".", 2)
	if len(parts) != 2 || len(parts[1]) > 2 {
		return 0, fmt.Errorf("unexpected NUMERIC(10,2) value %q", value)
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, err
	}
	fraction := parts[1]
	if len(fraction) == 1 {
		fraction += "0"
	}
	if fraction == "" {
		fraction = "00"
	}
	cents, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil {
		return 0, err
	}
	return whole*100 + cents, nil
}

func lockAvailableKeys(ctx context.Context, tx pgx.Tx, offerID int64, quantity int) ([]availableKey, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, activation_code
		FROM digital_keys
		WHERE seller_offer_id = $1 AND status = 'available'
		ORDER BY id
		LIMIT $2
		FOR UPDATE SKIP LOCKED`, offerID, quantity)
	if err != nil {
		return nil, fmt.Errorf("reserve available keys: %w", err)
	}
	defer rows.Close()

	keys := make([]availableKey, 0, quantity)
	for rows.Next() {
		var key availableKey
		if err := rows.Scan(&key.id, &key.activationCode); err != nil {
			return nil, fmt.Errorf("read reserved key: %w", err)
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reserved keys: %w", err)
	}
	return keys, nil
}

func normalizeOrderItems(customerID int64, items []OrderRequestItem) (map[int64]int, []int64, error) {
	if customerID < 1 || len(items) == 0 || len(items) > 50 {
		return nil, nil, ErrInvalidOrder
	}
	quantities := make(map[int64]int, len(items))
	for _, item := range items {
		if item.SellerOfferID < 1 || item.Quantity < 1 || item.Quantity > 20 {
			return nil, nil, ErrInvalidOrder
		}
		quantities[item.SellerOfferID] += item.Quantity
		if quantities[item.SellerOfferID] > 1000 {
			return nil, nil, ErrInvalidOrder
		}
	}
	offerIDs := make([]int64, 0, len(quantities))
	for offerID := range quantities {
		offerIDs = append(offerIDs, offerID)
	}
	sort.Slice(offerIDs, func(i, j int) bool { return offerIDs[i] < offerIDs[j] })
	return quantities, offerIDs, nil
}

func newOrderNumber() (string, error) {
	var bytes [12]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return "ORD-" + strings.ToUpper(hex.EncodeToString(bytes[:])), nil
}

func (s *Store) ListOrders(ctx context.Context, customerID int64) ([]CreatedOrder, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT o.id, o.order_number, o.status, o.currency, o.placed_at,
		       COALESCE(SUM(oi.unit_price) OVER (PARTITION BY o.id), 0)::float8,
	       dk.id, oi.seller_offer_id, oi.product_id, p.title, u.display_name,
	       dk.activation_code, oi.unit_price::float8
		FROM orders AS o
		JOIN order_items AS oi ON oi.order_id = o.id
		JOIN digital_keys AS dk ON dk.id = oi.digital_key_id
		JOIN products AS p ON p.id = oi.product_id
		JOIN seller_offers AS so ON so.id = oi.seller_offer_id
		JOIN users AS u ON u.id = so.seller_id
		WHERE o.customer_id = $1
		ORDER BY o.placed_at DESC, o.id DESC, oi.line_number`, customerID)
	if err != nil {
		return nil, fmt.Errorf("load customer order history: %w", err)
	}
	defer rows.Close()

	orders := make([]CreatedOrder, 0)
	for rows.Next() {
		var order CreatedOrder
		var key PurchasedKey
		if err := rows.Scan(&order.ID, &order.OrderNumber, &order.Status, &order.Currency,
			&order.PlacedAt, &order.Total, &key.DigitalKeyID, &key.SellerOfferID,
			&key.ProductID, &key.ProductTitle, &key.SellerName, &key.ActivationCode,
			&key.UnitPrice); err != nil {
			return nil, fmt.Errorf("read customer order history: %w", err)
		}
		key.Currency = order.Currency
		if len(orders) == 0 || orders[len(orders)-1].ID != order.ID {
			order.Keys = make([]PurchasedKey, 0, 1)
			orders = append(orders, order)
		}
		orders[len(orders)-1].Keys = append(orders[len(orders)-1].Keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate customer order history: %w", err)
	}
	return orders, nil
}

// ensure compile-time conformance for the HTTP dependency.
var _ Repository = (*Store)(nil)