import { useCallback, useEffect, useState, type FormEvent } from "react";
import {
  BrowserRouter,
  Link,
  Navigate,
  NavLink,
  Route,
  Routes,
  useLocation,
  useNavigate,
  useParams,
  useSearchParams,
} from "react-router-dom";
import { ArrowLeft, Gamepad2, Search, ShoppingBag, Star } from "lucide-react";
import { useCart } from "./context/useCart";
import {
  createOrder,
  getCurrentUser,
  getHomepage,
  getOrders,
  getProduct,
  getProducts,
  loginUser,
  logoutUser,
  registerUser,
} from "./services/api";
import type { AuthSession, AuthUser, Homepage, OrderResponse, Product, ProductDetails, SellerOffer } from "./types";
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
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const searchQuery = searchParams.get("q") ?? "";
  const [authToken, setAuthToken] = useState(() => window.sessionStorage.getItem("pixelmarket_session"));
  const [currentUser, setCurrentUser] = useState<AuthUser | null>(null);
  const [authLoading, setAuthLoading] = useState(() => Boolean(window.sessionStorage.getItem("pixelmarket_session")));
  const [isCheckingOut, setIsCheckingOut] = useState(false);
  const [checkoutError, setCheckoutError] = useState("");
  const [orderResult, setOrderResult] = useState<OrderResponse | null>(null);
  const [mayHaveCompleted, setMayHaveCompleted] = useState(false);

  useEffect(() => {
    if (!authToken) {
      return;
    }
    let ignore = false;
    getCurrentUser(authToken)
      .then((user) => {
        if (!ignore) setCurrentUser(user);
      })
      .catch(() => {
        if (!ignore) {
          window.sessionStorage.removeItem("pixelmarket_session");
          setAuthToken(null);
          setCurrentUser(null);
        }
      })
      .finally(() => {
        if (!ignore) setAuthLoading(false);
      });
    return () => { ignore = true; };
  }, [authToken]);

  function acceptSession(session: AuthSession) {
    if (currentUser && currentUser.id !== session.user.id) cart.clearCart();
    if (authToken && authToken !== session.token) void logoutUser(authToken).catch(() => undefined);
    window.sessionStorage.setItem("pixelmarket_session", session.token);
    setAuthToken(session.token);
    setCurrentUser(session.user);
    setOrderResult(null);
    setCheckoutError("");
  }

  function signOut() {
    if (authToken) void logoutUser(authToken).catch(() => undefined);
    window.sessionStorage.removeItem("pixelmarket_session");
    setAuthToken(null);
    setCurrentUser(null);
    setOrderResult(null);
    setCheckoutError("");
    setMayHaveCompleted(false);
    cart.clearCart();
    navigate("/");
  }

  const expireSession = useCallback((from: string) => {
    window.sessionStorage.removeItem("pixelmarket_session");
    setAuthToken(null);
    setCurrentUser(null);
    setOrderResult(null);
    setCheckoutError("");
    navigate("/sign-in", { state: { from } });
  }, [navigate]);

  async function checkout() {
    if (!currentUser || !authToken) {
      navigate("/sign-in", { state: { from: "/cart" } });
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
        items: cart.items.map((item) => ({
          seller_offer_id: item.seller_offer.id,
          quantity: item.quantity,
        })),
      }, authToken);
      setOrderResult(order);
      cart.clearCart();
    } catch (error) {
      const message = error instanceof Error ? error.message : "Could not complete the order.";
      if (message.includes("session has expired") || message === "sign in to continue") {
        expireSession("/cart");
        return;
      }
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
        <form
          key={searchQuery}
          className="header-search"
          role="search"
          onSubmit={(event) => {
            event.preventDefault();
            const query = String(new FormData(event.currentTarget).get("q") ?? "").trim();
            navigate({ pathname: "/catalog", search: query ? `?q=${encodeURIComponent(query)}` : "" });
          }}
        >
          <Search size={18} aria-hidden="true" />
          <label className="visually-hidden" htmlFor="site-search">Search games and gift cards</label>
          <input
            id="site-search"
            name="q"
            type="search"
            defaultValue={searchQuery}
            placeholder="Search games and gift cards"
          />
          <button type="submit" aria-label="Search"><Search size={17} aria-hidden="true" /></button>
        </form>
        <nav className="main-nav" aria-label="Main navigation">
          <NavLink to="/" end className={({ isActive }) => isActive ? "nav-link active" : "nav-link"}>Discover</NavLink>
          <NavLink to="/catalog" className={({ isActive }) => isActive ? "nav-link active" : "nav-link"}>Catalog</NavLink>
          <NavLink to="/cart" className={({ isActive }) => isActive ? "nav-link active cart-nav" : "nav-link cart-nav"}>
            <ShoppingBag size={17} /> Cart <span className="cart-count">{cart.items.reduce((sum, item) => sum + item.quantity, 0)}</span>
          </NavLink>
          {!authLoading && currentUser ? (
            <>
              <NavLink to="/orders" className={({ isActive }) => isActive ? "nav-link active" : "nav-link"}>My orders</NavLink>
              <button className="nav-link sign-out-button" type="button" onClick={signOut}>Sign out</button>
            </>
          ) : !authLoading ? (
            <>
              <NavLink to="/sign-in" className={({ isActive }) => isActive ? "nav-link active" : "nav-link"}>Sign in</NavLink>
              <NavLink to="/register" className={({ isActive }) => isActive ? "nav-link active" : "nav-link"}>Register</NavLink>
            </>
          ) : null}
        </nav>
      </header>

      <main className="page-content">
        <Routes>
          <Route path="/" element={<HomepagePage />} />
          <Route path="/catalog" element={<CatalogPage />} />
          <Route path="/products/:idOrSlug" element={<ProductPage onAddOffer={addOffer} />} />
          <Route path="/sign-in" element={<AccountPage mode="login" onAuthenticated={acceptSession} />} />
          <Route path="/register" element={<AccountPage mode="register" onAuthenticated={acceptSession} />} />
          <Route
            path="/orders"
            element={authLoading ? <div className="state-panel" role="status">Checking your session…</div> : currentUser && authToken ? <OrderHistoryPage token={authToken} onSessionExpired={expireSession} /> : <Navigate to="/sign-in" replace state={{ from: "/orders" }} />}
          />
          <Route
            path="/cart"
            element={
              <CartPage
                isSignedIn={Boolean(currentUser && authToken)}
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

function HomepagePage() {
  const [homepage, setHomepage] = useState<Homepage | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    let ignore = false;
    getHomepage()
      .then((result) => {
        if (!ignore) setHomepage(result);
      })
      .catch((requestError: unknown) => {
        if (!ignore) setError(requestError instanceof Error ? requestError.message : "Could not load homepage.");
      })
      .finally(() => {
        if (!ignore) setLoading(false);
      });

    return () => { ignore = true; };
  }, [retry]);

  return (
    <div className="homepage-content">
      {loading && <div className="state-panel" role="status">Loading homepage…</div>}
      {!loading && error && (
        <div className="state-panel error-panel" role="alert">
          <strong>We couldn’t load the homepage.</strong>
          <span>{error}</span>
          <button className="button button-secondary" type="button" onClick={() => { setLoading(true); setError(""); setRetry((value) => value + 1); }}>Try again</button>
        </div>
      )}
      {!loading && !error && homepage && (
        <>
          {homepage.hero && <HomepageHeroView hero={homepage.hero} />}
          {homepage.blocks.map((block) => (
            <section className="homepage-block" key={block.key}>
              <div className="catalog-heading">
                <div><h2>{block.title}</h2></div>
                <Link className="text-link" to="/catalog">Browse catalog</Link>
              </div>
              {block.products.length > 0 ? (
                <div className="product-grid">
                  {block.products.map((product) => <ProductCard key={product.id} product={product} />)}
                </div>
              ) : (
                <div className="state-panel">No products are currently available.</div>
              )}
            </section>
          ))}
          <div className="homepage-catalog-link">
            <Link className="button button-primary" to="/catalog">Browse the full catalog</Link>
          </div>
        </>
      )}
    </div>
  );
}

function HomepageHeroView({ hero }: { hero: NonNullable<Homepage["hero"]> }) {
  return (
    <section className="homepage-hero">
      {hero.image_url && <img className="homepage-hero-image" src={hero.image_url} alt="" />}
      <div className="homepage-hero-copy">
        {hero.eyebrow && <p className="eyebrow">{hero.eyebrow}</p>}
        <h1>{hero.title}</h1>
        <p>{hero.description}</p>
        {hero.product && hero.cta_label && (
          <Link className="button button-primary" to={`/products/${encodeURIComponent(hero.product.slug || String(hero.product.id))}`}>
            {hero.cta_label}
          </Link>
        )}
      </div>
    </section>
  );
}

type CatalogSort = "recommended" | "price-asc" | "price-desc";

interface CatalogControls {
  platform: string;
  region: string;
  minPrice: string;
  maxPrice: string;
  sort: CatalogSort;
}

function CatalogPage() {
  const [searchParams] = useSearchParams();
  const searchQuery = searchParams.get("q") ?? "";
  const [filters, setFilters] = useState<CatalogControls>({
    platform: "",
    region: "",
    minPrice: "",
    maxPrice: "",
    sort: "recommended",
  });
  const [appliedFilters, setAppliedFilters] = useState({ platform: "", region: "" });
  const [priceRange, setPriceRange] = useState<{ min?: number; max?: number }>({});
  const [sortOrder, setSortOrder] = useState<CatalogSort>("recommended");
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [filterError, setFilterError] = useState("");
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    let ignore = false;
    getProducts({ platform: appliedFilters.platform, region: appliedFilters.region })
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
  }, [appliedFilters.platform, appliedFilters.region, retry]);

  function updateFilter<Key extends keyof CatalogControls>(key: Key, value: CatalogControls[Key]) {
    setFilters((current) => ({ ...current, [key]: value }));
  }

  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const minText = filters.minPrice.trim();
    const maxText = filters.maxPrice.trim();
    const min = minText ? Number(minText) : undefined;
    const max = maxText ? Number(maxText) : undefined;

    if ((min !== undefined && (!Number.isFinite(min) || min < 0)) ||
      (max !== undefined && (!Number.isFinite(max) || max < 0))) {
      setFilterError("Enter valid, non-negative prices.");
      return;
    }
    if (min !== undefined && max !== undefined && min > max) {
      setFilterError("Minimum price cannot be greater than maximum price.");
      return;
    }

    if (filters.platform !== appliedFilters.platform || filters.region !== appliedFilters.region) {
      setLoading(true);
      setError("");
    }
    setAppliedFilters({ platform: filters.platform, region: filters.region });
    setPriceRange({ min, max });
    setSortOrder(filters.sort);
    setFilterError("");
  }

  const visibleProducts = products.filter((product) => {
    if (!matchesSearch(product, searchQuery)) return false;
    const price = product.lowest_offer_price;
    if ((priceRange.min !== undefined || priceRange.max !== undefined) && price === null) return false;
    if (price !== null && priceRange.min !== undefined && price < priceRange.min) return false;
    if (price !== null && priceRange.max !== undefined && price > priceRange.max) return false;
    return true;
  });

  if (sortOrder !== "recommended") {
    visibleProducts.sort((first, second) => {
      const firstPrice = first.lowest_offer_price;
      const secondPrice = second.lowest_offer_price;
      if (firstPrice === null) return secondPrice === null ? 0 : 1;
      if (secondPrice === null) return -1;
      return sortOrder === "price-asc" ? firstPrice - secondPrice : secondPrice - firstPrice;
    });
  }

  return (
    <>
      <section className="catalog-intro">
        <p className="eyebrow">YOUR NEXT ADVENTURE STARTS HERE</p>
        <h1>Find your next favorite.</h1>
        <p>Games, add-ons and gift cards from trusted digital sellers.</p>
      </section>

      <form className="filter-bar" onSubmit={applyFilters}>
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
        <label className="filter-field">
          <span className="visually-hidden">Minimum price</span>
          <input type="number" min="0" step="0.01" value={filters.minPrice} onChange={(event) => updateFilter("minPrice", event.target.value)} placeholder="Min price" />
        </label>
        <label className="filter-field">
          <span className="visually-hidden">Maximum price</span>
          <input type="number" min="0" step="0.01" value={filters.maxPrice} onChange={(event) => updateFilter("maxPrice", event.target.value)} placeholder="Max price" />
        </label>
        <label className="filter-field">
          <span className="visually-hidden">Sort products</span>
          <select value={filters.sort} onChange={(event) => updateFilter("sort", event.target.value as CatalogSort)}>
            <option value="recommended">Recommended</option>
            <option value="price-asc">Price: low to high</option>
            <option value="price-desc">Price: high to low</option>
          </select>
        </label>
        <button className="button button-primary filter-submit" type="submit">Apply filters</button>
      </form>
      {filterError && <p className="filter-error" role="alert">{filterError}</p>}

      <div className="catalog-heading">
        <div>
          <p className="eyebrow">THE MARKETPLACE</p>
          <h2>Popular picks</h2>
        </div>
        {!loading && !error && <span className="result-count">{visibleProducts.length} {visibleProducts.length === 1 ? "item" : "items"}</span>}
      </div>

      {loading && <div className="state-panel" role="status">Loading games and offers…</div>}
      {!loading && error && (
        <div className="state-panel error-panel" role="alert">
          <strong>We couldn’t load the catalog.</strong>
          <span>{error}</span>
          <button className="button button-secondary" type="button" onClick={() => { setLoading(true); setError(""); setRetry((value) => value + 1); }}>Try again</button>
        </div>
      )}
      {!loading && !error && visibleProducts.length === 0 && (
        <div className="state-panel"><strong>No matching products.</strong><span>Try a different search or clear the filters.</span></div>
      )}
      {!loading && !error && visibleProducts.length > 0 && (
        <div className="product-grid">
          {visibleProducts.map((product) => <ProductCard key={product.id} product={product} />)}
        </div>
      )}
      {!loading && !error && visibleProducts.length > 0 && (
        <p className="catalog-price-note">Price filters and sorting compare amounts without currency conversion. Catalog prices omit currency; each seller offer shows its currency.</p>
      )}
    </>
  );
}

function matchesSearch(product: Product, query: string): boolean {
  const terms = normalizeSearchText(query).split(/[^a-z0-9]+/).filter(Boolean);
  if (terms.length === 0) return true;

  const words = normalizeSearchText(
    `${product.title} ${product.description} ${product.platform} ${product.region} ${product.category}`,
  ).split(/[^a-z0-9]+/).filter(Boolean);

  return terms.every((term) => words.some((word) =>
    word.includes(term) || (term.length >= 4 && isOneEditAway(word, term)),
  ));
}

function normalizeSearchText(value: string): string {
  return value.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();
}

function isOneEditAway(first: string, second: string): boolean {
  if (Math.abs(first.length - second.length) > 1) return false;

  if (first.length === second.length) {
    const differences: number[] = [];
    for (let index = 0; index < first.length; index += 1) {
      if (first[index] !== second[index]) differences.push(index);
    }
    if (differences.length <= 1) return true;
    const [left, right] = differences;
    return differences.length === 2 && right === left + 1 &&
      first[left] === second[right] && first[right] === second[left];
  }

  const shorter = first.length < second.length ? first : second;
  const longer = first.length < second.length ? second : first;
  let shortIndex = 0;
  let longIndex = 0;
  let skipped = false;
  while (shortIndex < shorter.length && longIndex < longer.length) {
    if (shorter[shortIndex] === longer[longIndex]) {
      shortIndex += 1;
      longIndex += 1;
    } else if (skipped) {
      return false;
    } else {
      skipped = true;
      longIndex += 1;
    }
  }
  return true;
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
  isSignedIn: boolean;
  checkout: () => Promise<void>;
  isCheckingOut: boolean;
  checkoutError: string;
  mayHaveCompleted: boolean;
  orderResult: OrderResponse | null;
  clearOrderResult: () => void;
}

function CartPage({ isSignedIn, checkout, isCheckingOut, checkoutError, mayHaveCompleted, orderResult, clearOrderResult }: CartPageProps) {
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
            {isSignedIn ? (
              <form onSubmit={(event) => { event.preventDefault(); void checkout(); }}>
                <p className="demo-note">Demo checkout only. No payment is processed.</p>
                <button className="button button-primary checkout-button" type="submit" disabled={isCheckingOut}>
                  {isCheckingOut ? "Placing order…" : "Place order"}
                </button>
              </form>
            ) : (
              <div className="sign-in-prompt">
                <p>Sign in or create an account to securely place this order.</p>
                <Link className="button button-primary checkout-button" to="/sign-in" state={{ from: "/cart" }}>Sign in to checkout</Link>
                <Link className="text-link" to="/register" state={{ from: "/cart" }}>Create an account</Link>
              </div>
            )}
          </aside>
        </div>
      )}
    </>
  );
}

function AccountPage({ mode, onAuthenticated }: { mode: "login" | "register"; onAuthenticated: (session: AuthSession) => void }) {
  const navigate = useNavigate();
  const location = useLocation();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const isRegister = mode === "register";

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const form = new FormData(event.currentTarget);
    const email = String(form.get("email") ?? "").trim();
    const password = String(form.get("password") ?? "");
    setBusy(true);
    setError("");
    try {
      const session = isRegister
        ? await registerUser({ email, password, display_name: String(form.get("display_name") ?? "").trim() })
        : await loginUser({ email, password });
      onAuthenticated(session);
      const requestedPath = (location.state as { from?: unknown } | null)?.from;
      const nextPath = typeof requestedPath === "string" && requestedPath.startsWith("/") && !requestedPath.startsWith("//")
        ? requestedPath
        : "/";
      navigate(nextPath, { replace: true });
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "Could not authenticate your account.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="account-panel">
      <p className="eyebrow">YOUR PIXEL MARKET ACCOUNT</p>
      <h1>{isRegister ? "Create your account" : "Welcome back"}</h1>
      <p>{isRegister ? "Register to check out and keep your purchase history together." : "Sign in to checkout and view your purchases."}</p>
      {error && <div className="checkout-error" role="alert">{error}</div>}
      <form className="account-form" onSubmit={(event) => { void submit(event); }}>
        {isRegister && <label>Display name<input name="display_name" type="text" autoComplete="name" maxLength={80} required /></label>}
        <label>Email<input name="email" type="email" autoComplete="email" maxLength={254} required /></label>
        <label>Password<input name="password" type="password" autoComplete={isRegister ? "new-password" : "current-password"} minLength={isRegister ? 8 : undefined} maxLength={72} required /></label>
        {isRegister && <p className="demo-note">Use at least 8 characters. Passwords are stored as bcrypt hashes.</p>}
        <button className="button button-primary" type="submit" disabled={busy}>{busy ? "Please wait…" : isRegister ? "Create account" : "Sign in"}</button>
      </form>
      <p className="account-switch">
        {isRegister ? "Already have an account? " : "New to Pixel Market? "}
        <Link to={isRegister ? "/sign-in" : "/register"} state={location.state}>{isRegister ? "Sign in" : "Create an account"}</Link>
      </p>
    </section>
  );
}

function OrderHistoryPage({ token, onSessionExpired }: { token: string; onSessionExpired: (from: string) => void }) {
  const [orders, setOrders] = useState<OrderResponse[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let ignore = false;
    getOrders(token)
      .then((result) => { if (!ignore) setOrders(result); })
      .catch((requestError: unknown) => {
        if (ignore) return;
        const message = requestError instanceof Error ? requestError.message : "Could not load order history.";
        if (message.includes("session has expired") || message === "sign in to continue") onSessionExpired("/orders");
        else setError(message);
      })
      .finally(() => { if (!ignore) setLoading(false); });
    return () => { ignore = true; };
  }, [token, onSessionExpired]);

  return (
    <section className="order-history">
      <div className="page-title-row"><div><p className="eyebrow">YOUR PURCHASES</p><h1>Order history</h1></div><Link className="text-link" to="/catalog">Browse catalog</Link></div>
      {loading && <div className="state-panel" role="status">Loading your orders…</div>}
      {!loading && error && <div className="state-panel error-panel" role="alert">{error}</div>}
      {!loading && !error && orders.length === 0 && <div className="state-panel">You haven’t placed an order yet.</div>}
      {!loading && !error && orders.map((order) => (
        <section className="order-confirmation history-order" key={order.id}>
          <div className="confirmation-heading"><div><p className="eyebrow">{order.status}</p><h2>{order.order_number}</h2><p>{new Date(order.placed_at).toLocaleString()}</p></div><strong className="order-total">{formatMoney(order.total, order.currency)}</strong></div>
          <h3>Purchased digital keys</h3>
          <div className="purchased-keys">
            {order.keys.map((key) => (
              <article className="purchased-key" key={key.digital_key_id}>
                <div><strong>{key.product_title}</strong><span>From {key.seller_name}</span></div>
                <code>{key.activation_code}</code>
              </article>
            ))}
          </div>
        </section>
      ))}
    </section>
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
