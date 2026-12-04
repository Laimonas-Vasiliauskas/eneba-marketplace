package marketplace

import "time"

// Product is the catalog view returned by both product endpoints.
type Product struct {
	ID               int64    `json:"id"`
	Slug             string   `json:"slug"`
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	Platform         string   `json:"platform"`
	Region           string   `json:"region"`
	Category         string   `json:"category"`
	CoverImageURL    *string  `json:"cover_image_url"`
	IsFeatured       bool     `json:"is_featured"`
	LowestOfferPrice *float64 `json:"lowest_offer_price"`
	AvailableStock   int64    `json:"available_stock"`
}

// SellerOffer includes the seller's current listing and available key count.
type SellerOffer struct {
	ID             int64   `json:"id"`
	SellerID       int64   `json:"seller_id"`
	SellerName     string  `json:"seller_name"`
	Price          float64 `json:"price"`
	Currency       string  `json:"currency"`
	SellerRating   float64 `json:"seller_rating"`
	RatingCount    int     `json:"rating_count"`
	IsActive       bool    `json:"is_active"`
	AvailableStock int64   `json:"available_stock"`
}

// ProductDetails adds all seller listings to the catalog product shape.
type ProductDetails struct {
	Product
	SellerOffers []SellerOffer `json:"seller_offers"`
}

// ProductFilter contains the optional query filters for product discovery.
type ProductFilter struct {
	Query    string
	Platform string
	Region   string
}

// OrderRequestItem asks checkout to allocate this many keys from an offer.
type OrderRequestItem struct {
	SellerOfferID int64 `json:"seller_offer_id"`
	Quantity      int   `json:"quantity"`
}

// PurchasedKey is returned only after checkout commits successfully.
type PurchasedKey struct {
	DigitalKeyID  int64   `json:"digital_key_id"`
	SellerOfferID int64   `json:"seller_offer_id"`
	ProductID     int64   `json:"product_id"`
	ProductTitle  string  `json:"product_title"`
	SellerName    string  `json:"seller_name"`
	ActivationCode string `json:"activation_code"`
	UnitPrice     float64 `json:"unit_price"`
	Currency      string  `json:"currency"`
}

// CreatedOrder is the completed demo checkout and its delivered keys.
type CreatedOrder struct {
	ID          int64          `json:"id"`
	OrderNumber string         `json:"order_number"`
	Status      string         `json:"status"`
	Currency    string         `json:"currency"`
	Total       float64        `json:"total"`
	PlacedAt    time.Time      `json:"placed_at"`
	Keys        []PurchasedKey `json:"keys"`
}