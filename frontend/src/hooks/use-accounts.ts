"use client";
import useSWR from "swr";
import { accountsApi, statsApi } from "@/lib/api";
import type { Account, Stats } from "@/lib/types";

export function useAccounts() {
  const { data, error, isLoading, mutate } = useSWR(
    "/accounts",
    () => accountsApi.list(),
    { revalidateOnFocus: false }
  );

  return {
    accounts: data?.accounts ?? [],
    total: data?.total ?? 0,
    isLoading,
    error,
    mutate,
  };
}

export function useStats() {
  const { data, error, isLoading, mutate } = useSWR<Stats>(
    "/stats",
    () => statsApi.get(),
    {
      revalidateOnFocus: false,
      refreshInterval: 60_000, // Refresh every minute
    }
  );

  return { stats: data, isLoading, error, mutate };
}
