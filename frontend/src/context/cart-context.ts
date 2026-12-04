import { createContext } from "react";
import type { CartItem } from "../types";

export interface CartContextValue {
  items: CartItem[];
  total: number;
  currency: string | null;
  addToCart: (item: CartItem) => void;
  removeFromCart: (sellerOfferId: number) => void;
  updateQuantity: (sellerOfferId: number, quantity: number) => void;
  clearCart: () => void;
}

export const CartContext = createContext<CartContextValue | undefined>(undefined);