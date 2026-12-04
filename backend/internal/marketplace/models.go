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

// Homepage contains database-configured hero content and product sections.
type Homepage struct {
	Hero   *HomepageHero   `json:"hero"`
	Blocks []HomepageBlock `json:"blocks"`
}

type HomepageHero struct {
	Eyebrow     string   `json:"eyebrow"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	ImageURL    *string  `json:"image_url"`
	CTALabel    string   `json:"cta_label"`
	Product     *Product `json:"product"`
}

type HomepageBlock struct {
	Key      string    `json:"key"`
	Title    string    `json:"title"`
	Products []Product `json:"products"`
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

type User struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

type AuthSession struct {
	Token     string    `json:"token"`
	User      User      `json:"user"`
	ExpiresAt time.Time `json:"expires_at"`
}