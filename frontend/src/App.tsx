import { useEffect, useState } from "react";
import {
  BrowserRouter,
  Link,
  NavLink,
  Route,
  Routes,
  useNavigate,
  useParams,
} from "react-router-dom";
import { ArrowLeft, Gamepad2, Search, ShoppingBag, Star } from "lucide-react";
import { useCart } from "./context/useCart";
import { createOrder, getProduct, getProducts } from "./services/api";
import type { ProductFilters } from "./services/api";
import type { OrderResponse, Product, ProductDetails, SellerOffer } from "./types";
import "./App.css";

const platforms = ["Steam", "PSN", "Xbox", "Nintendo"];
const regions = ["Global", "Europe"];

function App() {
  return (
    <BrowserRouter>
      <Marketplace />
    </BrowserRouter>
  );
}

function Marketplace() {
  const cart = useCart();
  const [customerId, setCustomerId] = useState("7");
  const [isCheckingOut, setIsCheckingOut] = useState(false);
  const [checkoutError, setCheckoutError] = useState("");
  const [orderResult, setOrderResult] = useState<OrderResponse | null>(null);
  const [mayHaveCompleted, setMayHaveCompleted] = useState(false);

  async function checkout() {
    const parsedCustomerId = Number(customerId);
    if (!Number.isInteger(parsedCustomerId) || parsedCustomerId < 1) {
      setCheckoutError("Enter a valid customer ID.");
      return;
    }
    if (cart.items.length === 0 || isCheckingOut) {
      return;
    }

    setIsCheckingOut(true);
    setCheckoutError("");
    setMayHaveCompleted(false);
    try {
      const order = await createOrder({
        customer_id: parsedCustomerId,
        items: cart.items.map((item) => ({
          seller_offer_id: item.seller_offer.id,
          quantity: item.quantity,
        })),
      });
      setOrderResult(order);
      cart.clearCart();
    } catch (error) {
      const message = error instanceof Error ? error.message : "Could not complete the order.";
      setCheckoutError(message);
      setMayHaveCompleted(message.startsWith("Network request failed") || message.includes("invalid JSON"));
    } finally {
      setIsCheckingOut(false);
    }
  }

  function addOffer(product: Product, offer: SellerOffer): string {
    if (!offer.is_active || offer.available_stock < 1) {
      return "This offer is currently unavailable.";
    }
    const existing = cart.items.find((item) => item.seller_offer.id === offer.id);
    if (existing && existing.quantity >= Math.min(20, offer.available_stock)) {
      return "The cart already has the maximum available quantity for this offer.";
    }
    if (
      cart.currency &&
      cart.currency.toUpperCase() !== offer.currency.toUpperCase()
    ) {
      return `Your cart uses ${cart.currency}. Remove those items before adding ${offer.currency} offers.`;
    }

    cart.addToCart({ product, seller_offer: offer, quantity: 1 });
    setOrderResult(null);
    setCheckoutError("");
    return `${product.title} from ${offer.seller_name} added to your cart.`;
  }

  return (
    <div className="app-shell">
      <header className="site-header">
        <Link className="brand" to="/" aria-label="Pixel Market home">
          <span className="brand-mark"><Gamepad2 size={22} /></span>
          <span>pixel<span className="brand-accent">market</span></span>
        </Link>
        <nav className="main-nav" aria-label="Main navigation">
          <NavLink to="/" end className={({ isActive }) => isActive ? "nav-link active" : "nav-link"}>Discover</NavLink>
          <NavLink to="/cart" className={({ isActive }) => isActive ? "nav-link active cart-nav" : "nav-link cart-nav"}>
            <ShoppingBag size={17} /> Cart <span className="cart-count">{cart.items.reduce((sum, item) => sum + item.quantity, 0)}</span>
          </NavLink>
        </nav>
      </header>

      <main className="page-content">
        <Routes>
          <Route path="/" element={<CatalogPage />} />
          <Route path="/products/:idOrSlug" element={<ProductPage onAddOffer={addOffer} />} />
          <Route
            path="/cart"
            element={
              <CartPage
                customerId={customerId}
                setCustomerId={setCustomerId}
                checkout={checkout}
                isCheckingOut={isCheckingOut}
                checkoutError={checkoutError}
                mayHaveCompleted={mayHaveCompleted}
                orderResult={orderResult}
                clearOrderResult={() => setOrderResult(null)}
              />
            }
          />
          <Route path="*" element={<NotFoundPage />} />
        </Routes>
      </main>
      <footer className="site-footer">A small marketplace demo · Checkout does not process payments.</footer>
    </div>
  );
}

function CatalogPage() {
  const [filters, setFilters] = useState<ProductFilters>({ q: "", platform: "", region: "" });
  const [appliedFilters, setAppliedFilters] = useState<ProductFilters>({});
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    let ignore = false;
    getProducts(appliedFilters)
      .then((result) => {
        if (!ignore) setProducts(result);
      })
      .catch((requestError: unknown) => {
        if (!ignore) setError(requestError instanceof Error ? requestError.message : "Could not load products.");
      })
      .finally(() => {
        if (!ignore) setLoading(false);
      });

    return () => { ignore = true; };
  }, [appliedFilters, retry]);

  function updateFilter(key: keyof ProductFilters, value: string) {
    setFilters((current) => ({ ...current, [key]: value }));
  }

  return (
    <>
      <section className="catalog-intro">
        <p className="eyebrow">YOUR NEXT ADVENTURE STARTS HERE</p>
        <h1>Find your next favorite.</h1>
        <p>Games, add-ons and gift cards from trusted digital sellers.</p>
      </section>

      <form className="filter-bar" onSubmit={(event) => { event.preventDefault(); setLoading(true); setError(""); setAppliedFilters({ ...filters }); }}>
        <label className="search-field">
          <Search size={19} aria-hidden="true" />
          <span className="visually-hidden">Search products</span>
          <input value={filters.q ?? ""} onChange={(event) => updateFilter("q", event.target.value)} placeholder="Search games and gift cards" />
        </label>
        <label className="filter-field">
          <span className="visually-hidden">Filter by platform</span>
          <select value={filters.platform ?? ""} onChange={(event) => updateFilter("platform", event.target.value)}>
            <option value="">All platforms</option>
            {platforms.map((platform) => <option key={platform} value={platform}>{platform}</option>)}
          </select>
        </label>
        <label className="filter-field">
          <span className="visually-hidden">Filter by region</span>
          <select value={filters.region ?? ""} onChange={(event) => updateFilter("region", event.target.value)}>
            <option value="">All regions</option>
            {regions.map((region) => <option key={region} value={region}>{region}</option>)}
          </select>
        </label>
        <button className="button button-primary search-button" type="submit">Search</button>
      </form>

      <div className="catalog-heading">
        <div>
          <p className="eyebrow">THE MARKETPLACE</p>
          <h2>Popular picks</h2>
        </div>
        {!loading && !error && <span className="result-count">{products.length} {products.length === 1 ? "item" : "items"}</span>}
      </div>

      {loading && <div className="state-panel" role="status">Loading games and offers…</div>}
      {!loading && error && (
        <div className="state-panel error-panel" role="alert">
          <strong>We couldn’t load the catalog.</strong>
          <span>{error}</span>
          <button className="button button-secondary" type="button" onClick={() => { setLoading(true); setError(""); setRetry((value) => value + 1); }}>Try again</button>
        </div>
      )}
      {!loading && !error && products.length === 0 && (
        <div className="state-panel"><strong>No matching products.</strong><span>Try a different search or clear the filters.</span></div>
      )}
      {!loading && !error && products.length > 0 && (
        <div className="product-grid">
          {products.map((product) => <ProductCard key={product.id} product={product} />)}
        </div>
      )}
      {!loading && !error && products.length > 0 && (
        <p className="catalog-price-note">Catalog prices omit currency; each seller offer shows its currency.</p>
      )}
    </>
  );
}

function ProductCard({ product }: { product: Product }) {
  return (
    <Link className="product-card" to={`/products/${encodeURIComponent(product.slug || String(product.id))}`}>
      <div className="product-art">
        {product.cover_image_url && <img src={product.cover_image_url} alt="" loading="lazy" onError={(event) => { event.currentTarget.style.visibility = "hidden"; }} />}
        {product.is_featured && <span className="featured-label">Featured</span>}
        <span className="platform-label">{product.platform}</span>
      </div>
      <div className="product-card-content">
        <div className="product-meta"><span>{product.category}</span><span>{product.region}</span></div>
        <h3>{product.title}</h3>
        <div className="card-price-row">
          <div><span className="subtle-label">From</span><strong>{product.lowest_offer_price === null ? "—" : product.lowest_offer_price.toFixed(2)}</strong></div>
          <span className={product.available_stock > 0 ? "stock-label" : "stock-label out-of-stock"}>
            {product.available_stock > 0 ? `${product.available_stock} in stock` : "Out of stock"}
          </span>
        </div>
        <span className="card-link-label">View offers <span aria-hidden="true">→</span></span>
      </div>
    </Link>
  );
}

function ProductPage({ onAddOffer }: { onAddOffer: (product: Product, offer: SellerOffer) => string }) {
  const { idOrSlug } = useParams();
  const navigate = useNavigate();
  const [product, setProduct] = useState<ProductDetails | null>(null);
  const [loadedProductId, setLoadedProductId] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const loading = idOrSlug !== loadedProductId;

  useEffect(() => {
    if (!idOrSlug) return;
    let ignore = false;
    getProduct(idOrSlug)
      .then((result) => {
        if (!ignore) {
          setProduct(result);
          setError("");
          setLoadedProductId(idOrSlug);
        }
      })
      .catch((requestError: unknown) => {
        if (!ignore) {
          setProduct(null);
          setError(requestError instanceof Error ? requestError.message : "Could not load this product.");
          setLoadedProductId(idOrSlug);
        }
      });
    return () => { ignore = true; };
  }, [idOrSlug]);

  if (loading) return <div className="state-panel" role="status">Loading product details…</div>;
  if (error || !product) {
    return (
      <div className="state-panel error-panel" role="alert">
        <strong>We couldn’t find this product.</strong><span>{error || "Product details are unavailable."}</span>
        <Link className="button button-secondary" to="/">Back to catalog</Link>
      </div>
    );
  }

  const eligibleOffers = product.seller_offers.filter((offer) => offer.is_active && offer.available_stock > 0);
  return (
    <>
      <button className="back-link" type="button" onClick={() => navigate(-1)}><ArrowLeft size={17} /> Back</button>
      <section className="detail-layout">
        <div className="detail-art">
          {product.cover_image_url && <img src={product.cover_image_url} alt={`${product.title} cover`} onError={(event) => { event.currentTarget.style.visibility = "hidden"; }} />}
          <span className="platform-label">{product.platform}</span>
        </div>
        <div className="detail-copy">
          <div className="product-meta"><span>{product.category}</span><span>{product.region}</span></div>
          <h1>{product.title}</h1>
          <p className="detail-description">{product.description}</p>
          <div className="detail-facts"><span>{product.available_stock} keys available</span><span>{eligibleOffers.length} active offers</span></div>
          <a className="text-link" href="#seller-offers">Compare seller offers <span aria-hidden="true">↓</span></a>
        </div>
      </section>

      <section className="offers-section" id="seller-offers">
        <div className="section-heading"><div><p className="eyebrow">COMPARE AND CHOOSE</p><h2>Seller offers</h2></div><span className="result-count">{eligibleOffers.length} available</span></div>
        {notice && <p className="notice" role="status">{notice}</p>}
        {product.seller_offers.length === 0 ? (
          <div className="state-panel">There are no seller offers for this product yet.</div>
        ) : (
          <div className="offer-list">
            {product.seller_offers.map((offer) => {
              const available = offer.is_active && offer.available_stock > 0;
              return (
                <article className="offer-row" key={offer.id}>
                  <div className="seller-name"><strong>{offer.seller_name}</strong><span><Star size={14} fill="currentColor" /> {offer.seller_rating.toFixed(2)} <span className="rating-count">({offer.rating_count})</span></span></div>
                  <div className="offer-stock">{available ? `${offer.available_stock} available` : "Unavailable"}</div>
                  <div className="offer-price"><strong>{formatMoney(offer.price, offer.currency)}</strong><span>per key</span></div>
                  <button className="button button-primary" type="button" disabled={!available} onClick={() => setNotice(onAddOffer(product, offer))}>
                    {available ? "Add to cart" : "Sold out"}
                  </button>
                </article>
              );
            })}
          </div>
        )}
      </section>
    </>
  );
}

interface CartPageProps {
  customerId: string;
  setCustomerId: (value: string) => void;
  checkout: () => Promise<void>;
  isCheckingOut: boolean;
  checkoutError: string;
  mayHaveCompleted: boolean;
  orderResult: OrderResponse | null;
  clearOrderResult: () => void;
}

function CartPage({ customerId, setCustomerId, checkout, isCheckingOut, checkoutError, mayHaveCompleted, orderResult, clearOrderResult }: CartPageProps) {
  const cart = useCart();
  const navigate = useNavigate();

  return (
    <>
      <div className="page-title-row"><div><p className="eyebrow">READY WHEN YOU ARE</p><h1>Your cart</h1></div><Link className="text-link" to="/">Continue shopping <span aria-hidden="true">→</span></Link></div>
      {orderResult && <OrderConfirmation order={orderResult} onShopAgain={() => { clearOrderResult(); navigate("/"); }} />}
      {checkoutError && (
        <div className="checkout-error" role="alert">
          <strong>Checkout didn’t finish.</strong><span>{checkoutError}</span>
          {mayHaveCompleted && <p>If the connection dropped, the order may still have completed. Check your order before trying again.</p>}
        </div>
      )}

      {cart.items.length === 0 ? (
        orderResult ? null : <div className="empty-cart state-panel"><ShoppingBag size={28} /><strong>Your cart is empty.</strong><span>Find a game or gift card to get started.</span><Link className="button button-primary" to="/">Browse products</Link></div>
      ) : (
        <div className="cart-layout">
          <section className="cart-lines" aria-label="Cart items">
            {cart.items.map((item) => (
              <article className="cart-line" key={item.seller_offer.id}>
                <div className="cart-item-art">{item.product.cover_image_url && <img src={item.product.cover_image_url} alt="" />}</div>
                <div className="cart-item-description"><Link to={`/products/${encodeURIComponent(item.product.slug || String(item.product.id))}`}>{item.product.title}</Link><span>{item.seller_offer.seller_name} · {item.product.platform}</span><button className="remove-button" type="button" onClick={() => cart.removeFromCart(item.seller_offer.id)}>Remove</button></div>
                <div className="quantity-control" aria-label={`Quantity for ${item.product.title}`}>
                  <button type="button" aria-label="Decrease quantity" disabled={item.quantity <= 1} onClick={() => cart.updateQuantity(item.seller_offer.id, item.quantity - 1)}>−</button>
                  <span>{item.quantity}</span>
                  <button type="button" aria-label="Increase quantity" disabled={item.quantity >= 20} onClick={() => cart.updateQuantity(item.seller_offer.id, item.quantity + 1)}>+</button>
                </div>
                <strong className="cart-line-price">{formatMoney(item.seller_offer.price * item.quantity, item.seller_offer.currency)}</strong>
              </article>
            ))}
            <p className="cart-stock-note">Prices and stock are confirmed by the server at checkout. Up to 20 keys can be ordered per seller offer.</p>
          </section>

          <aside className="checkout-card">
            <h2>Order summary</h2>
            <div className="summary-row"><span>Items ({cart.items.reduce((sum, item) => sum + item.quantity, 0)})</span><strong>{cart.currency ? formatMoney(cart.total, cart.currency) : "—"}</strong></div>
            <div className="summary-row total-row"><span>Total</span><strong>{cart.currency ? formatMoney(cart.total, cart.currency) : "—"}</strong></div>
            <form onSubmit={(event) => { event.preventDefault(); void checkout(); }}>
              <label className="customer-id-field">Customer ID<input type="number" min="1" step="1" value={customerId} onChange={(event) => setCustomerId(event.target.value)} required /></label>
              <p className="demo-note">Demo checkout only. No account sign-in or payment is required; the sample customer ID is 7.</p>
              <button className="button button-primary checkout-button" type="submit" disabled={isCheckingOut}>
                {isCheckingOut ? "Placing order…" : "Place order"}
              </button>
            </form>
          </aside>
        </div>
      )}
    </>
  );
}

function OrderConfirmation({ order, onShopAgain }: { order: OrderResponse; onShopAgain: () => void }) {
  return (
    <section className="order-confirmation" aria-live="polite">
      <div className="confirmation-heading"><div><p className="eyebrow">ORDER COMPLETE</p><h2>Thanks for your purchase.</h2><p>Order <strong>{order.order_number}</strong> · {new Date(order.placed_at).toLocaleString()}</p></div><strong className="order-total">{formatMoney(order.total, order.currency)}</strong></div>
      <h3>Your digital keys</h3>
      <div className="purchased-keys">
        {order.keys.map((key) => (
          <article className="purchased-key" key={key.digital_key_id}>
            <div><strong>{key.product_title}</strong><span>From {key.seller_name}</span></div>
            <code>{key.activation_code}</code>
          </article>
        ))}
      </div>
      <p className="key-warning">Keep these activation codes private. Demo keys are fictional and cannot be redeemed.</p>
      <button className="button button-secondary" type="button" onClick={onShopAgain}>Continue shopping</button>
    </section>
  );
}

function NotFoundPage() {
  return <div className="state-panel"><strong>That page isn’t here.</strong><Link className="button button-primary" to="/">Back to catalog</Link></div>;
}

function formatMoney(amount: number, currency: string): string {
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency }).format(amount);
  } catch {
    return `${currency} ${amount.toFixed(2)}`;
  }
}

export default App;
