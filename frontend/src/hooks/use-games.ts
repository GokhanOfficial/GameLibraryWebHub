"use client";
import useSWR from "swr";
import { gamesApi } from "@/lib/api";
import type { GameListParams, GameListResponse, GameDetail } from "@/lib/types";

const fetcher = (key: string) => {
  // Parse the key to extract params
  const url = new URL(key, "http://localhost");
  const params: GameListParams = {};
  url.searchParams.forEach((value, key) => {
    (params as Record<string, string>)[key] = value;
  });
  return gamesApi.list(params);
};

export function useGames(params: GameListParams = {}) {
  // Build a stable cache key from params
  const searchParams = new URLSearchParams();
  if (params.q) searchParams.set("q", params.q);
  if (params.account_id) searchParams.set("account_id", params.account_id);
  if (params.platform) searchParams.set("platform", params.platform);
  if (params.sort) searchParams.set("sort", params.sort);
  if (params.order) searchParams.set("order", params.order);
  if (params.deduplicate !== undefined)
    searchParams.set("deduplicate", String(params.deduplicate));
  if (params.limit !== undefined) searchParams.set("limit", String(params.limit));
  if (params.offset !== undefined) searchParams.set("offset", String(params.offset));

  const key = `/games?${searchParams.toString()}`;

  const { data, error, isLoading, mutate } = useSWR<GameListResponse>(
    key,
    () => gamesApi.list(params),
    {
      keepPreviousData: true,
      revalidateOnFocus: false,
    }
  );

  return {
    games: data?.games ?? [],
    total: data?.total ?? 0,
    isLoading,
    error,
    mutate,
  };
}

export function useGame(id: string | null) {
  const { data, error, isLoading } = useSWR<GameDetail>(
    id ? `/games/${id}` : null,
    () => gamesApi.get(id!),
    { revalidateOnFocus: false }
  );

  return { game: data, isLoading, error };
}
