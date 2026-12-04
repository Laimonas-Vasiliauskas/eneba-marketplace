// Product fields returned by GET /api/products and GET /api/products/{idOrSlug}.
export interface Product {
  id: number;
  slug: string;
  title: string;
  description: string;
  platform: string;
  region: string;
  category: string;
  cover_image_url: string | null;
  is_featured: boolean;
  lowest_offer_price: number | null;
  available_stock: number;
}

// A seller's current listing and the number of keys available for it.
export interface SellerOffer {
  id: number;
  seller_id: number;
  seller_name: string;
  price: number;
  currency: string;
  seller_rating: number;
  rating_count: number;
  is_active: boolean;
  available_stock: number;
}

// Product details include the product fields and all seller listings.
export interface ProductDetails extends Product {
  seller_offers: SellerOffer[];
}

export interface Homepage {
  hero: HomepageHero | null;
  blocks: HomepageBlock[];
}

export interface HomepageHero {
  eyebrow: string;
  title: string;
  description: string;
  image_url: string | null;
  cta_label: string;
  product: Product | null;
}

export interface HomepageBlock {
  key: string;
  title: string;
  products: Product[];
}

// Frontend cart state for a product selected from a particular seller offer.
export interface CartItem {
  product: Product;
  seller_offer: SellerOffer;
  quantity: number;
}

// Each checkout line requests a quantity of keys from one seller offer.
export interface CreateOrderItem {
  seller_offer_id: number;
  quantity: number;
}

// Request body accepted by POST /api/orders.
export interface CreateOrderRequest {
  items: CreateOrderItem[];
}

// A key delivered by a successfully completed order.
export interface PurchasedKey {
  digital_key_id: number;
  seller_offer_id: number;
  product_id: number;
  product_title: string;
  seller_name: string;
  activation_code: string;
  unit_price: number;
  currency: string;
}

// Response returned by POST /api/orders; placed_at is an ISO JSON timestamp.
export interface OrderResponse {
  id: number;
  order_number: string;
  status: string;
  currency: string;
  total: number;
  placed_at: string;
  keys: PurchasedKey[];
}

export interface AuthUser {
  id: number;
  email: string;
  display_name: string;
}

export interface AuthSession {
  token: string;
  user: AuthUser;
  expires_at: string;
}

export interface RegisterRequest {
  email: string;
  password: string;
  display_name: string;
}

export interface LoginRequest {
  email: string;
  password: string;
}