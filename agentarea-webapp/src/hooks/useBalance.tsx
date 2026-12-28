"use client";

import { createContext, useContext, type ReactNode } from "react";
import type { BalanceState } from "@/lib/balance";

const BalanceContext = createContext<BalanceState>({ status: "none" });
const PayerContext = createContext<string | null>(null);

/** The balance the workspace layout read on the server, and whose account pays it. */
export function BalanceProvider({
  balance,
  payer,
  children,
}: {
  balance: BalanceState;
  payer: string | null;
  children: ReactNode;
}) {
  return (
    <BalanceContext.Provider value={balance}>
      <PayerContext.Provider value={payer}>{children}</PayerContext.Provider>
    </BalanceContext.Provider>
  );
}

export function useBalance(): BalanceState {
  return useContext(BalanceContext);
}

/** Whose account pays for the workspace; null when unknown or nothing is sold. */
export function usePayer(): string | null {
  return useContext(PayerContext);
}
