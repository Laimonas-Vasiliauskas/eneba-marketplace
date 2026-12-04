import { useState } from "react";
import type { ReactNode } from "react";
import type { CartItem } from "../types";
import { CartContext } from "./cart-context";
import type { CartContextValue } from "./cart-context";

export function CartProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<CartItem[]>([]);

  function addToCart(item: CartItem) {
    if (!Number.isInteger(item.quantity) || item.quantity < 1) {
      return;
    }

    // Checkout accepts one currency per order, so additions in another currency are ignored.
    setItems((currentItems) => {
      const currentCurrency = currentItems[0]?.seller_offer.currency;
      if (
        currentCurrency &&
        currentCurrency.toUpperCase() !== item.seller_offer.currency.toUpperCase()
      ) {
        return currentItems;
      }

      const existingItem = currentItems.find(
        (cartItem) => cartItem.seller_offer.id === item.seller_offer.id,
      );
      if (existingItem) {
        return currentItems.map((cartItem) =>
          cartItem.seller_offer.id === item.seller_offer.id
            ? { ...cartItem, quantity: cartItem.quantity + item.quantity }
            : cartItem,
        );
      }

      return [...currentItems, item];
    });
  }

  function removeFromCart(sellerOfferId: number) {
    setItems((currentItems) =>
      currentItems.filter((item) => item.seller_offer.id !== sellerOfferId),
    );
  }

  function updateQuantity(sellerOfferId: number, quantity: number) {
    if (!Number.isInteger(quantity) || quantity < 0) {
      return;
    }
    if (quantity === 0) {
      removeFromCart(sellerOfferId);
      return;
    }

    setItems((currentItems) =>
      currentItems.map((item) =>
        item.seller_offer.id === sellerOfferId ? { ...item, quantity } : item,
      ),
    );
  }

  function clearCart() {
    setItems([]);
  }

  const totalInCents = items.reduce(
    (sum, item) => sum + Math.round(item.seller_offer.price * 100) * item.quantity,
    0,
  );
  const value: CartContextValue = {
    items,
    total: totalInCents / 100,
    currency: items[0]?.seller_offer.currency ?? null,
    addToCart,
    removeFromCart,
    updateQuantity,
    clearCart,
  };

  return <CartContext.Provider value={value}>{children}</CartContext.Provider>;
}