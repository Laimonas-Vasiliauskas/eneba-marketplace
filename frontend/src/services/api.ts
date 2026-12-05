import type {
  CreateOrderRequest,
  AuthSession,
  AuthUser,
  Homepage,
  LoginRequest,
  OrderResponse,
  Product,
  ProductDetails,
  RegisterRequest,
} from "../types";

export interface ProductFilters {
  q?: string;
  platform?: string;
  region?: string;
}

const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL || "[https://eneba-marketplace-kgyg.onrender.com/api/homepage](https://eneba-marketplace-kgyg.onrender.com/api/homepage)").replace(/\/+$/, "");

async function requestJSON<T>(path: string, options?: RequestInit, token?: string): Promise<T> {
  const headers = new Headers(options?.headers);
  if (token) headers.set("Authorization", `Bearer ${token}`);
  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${path}`, { ...options, headers });
  } catch (error) {
    const detail = error instanceof Error ? `: ${error.message}` : "";
    throw new Error(`Network request failed${detail}. Check that the API server is running.`);
  }

  let body: unknown;
  try {
    body = await response.json();
  } catch {
    const status = response.statusText ? `${response.status} ${response.statusText}` : response.status;
    if (!response.ok) {
      throw new Error(`Request failed with HTTP ${status}.`);
    }
    throw new Error("The API returned an invalid JSON response.");
  }

  if (!response.ok) {
    const message =
      typeof body === "object" && body !== null && "error" in body && typeof body.error === "string"
        ? body.error
        : "";
    const status = response.statusText ? `${response.status} ${response.statusText}` : response.status;
    throw new Error(message || `Request failed with HTTP ${status}.`);
  }

  return body as T;
}

export function getProducts(filters: ProductFilters = {}): Promise<Product[]> {
  const query = new URLSearchParams();
  for (const key of ["q", "platform", "region"] as const) {
    const value = filters[key];
    if (value !== undefined && value.trim() !== "") {
      query.set(key, value);
    }
  }
  const queryString = query.toString();
  return requestJSON<Product[]>(`/api/products${queryString ? `?${queryString}` : ""}`);
}

export function getHomepage(): Promise<Homepage> {
  return requestJSON<Homepage>("/api/homepage");
}

export function getProduct(idOrSlug: number | string): Promise<ProductDetails> {
  return requestJSON<ProductDetails>(`/api/products/${encodeURIComponent(String(idOrSlug))}`);
}

export function registerUser(request: RegisterRequest): Promise<AuthSession> {
  return requestJSON<AuthSession>("/api/auth/register", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
}

export function loginUser(request: LoginRequest): Promise<AuthSession> {
  return requestJSON<AuthSession>("/api/auth/login", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
}

export function getCurrentUser(token: string): Promise<AuthUser> {
  return requestJSON<AuthUser>("/api/auth/me", undefined, token);
}

export function logoutUser(token: string): Promise<{ status: string }> {
  return requestJSON<{ status: string }>("/api/auth/logout", { method: "POST" }, token);
}

export function getOrders(token: string): Promise<OrderResponse[]> {
  return requestJSON<OrderResponse[]>("/api/orders", undefined, token);
}

export function createOrder(order: CreateOrderRequest, token: string): Promise<OrderResponse> {
  return requestJSON<OrderResponse>("/api/orders", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(order),
  }, token);
}