"use client";

import Link from "next/link";
import Image from "next/image";
import {
  Library,
  Users,
  Clock,
  RefreshCw,
  Gamepad2,
  TrendingUp,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { useStats } from "@/hooks/use-accounts";
import { useAccounts } from "@/hooks/use-accounts";
import { accountsApi } from "@/lib/api";
import { toast } from "@/hooks/use-toast";
import {
  formatPlaytime,
  formatRelativeTime,
  getPlatformDisplayName,
  getPlatformColor,
} from "@/lib/utils";

export default function DashboardPage() {
  const { stats, isLoading: statsLoading, mutate: mutateStats } = useStats();
  const { accounts, mutate: mutateAccounts } = useAccounts();

  const handleSyncAll = async () => {
    const enabledAccounts = accounts.filter((a) => a.is_enabled);
    if (enabledAccounts.length === 0) {
      toast({ title: "No enabled accounts", description: "Enable at least one account to sync." });
      return;
    }

    toast({ title: "Syncing…", description: `Syncing ${enabledAccounts.length} account(s)` });

    for (const account of enabledAccounts) {
      try {
        await accountsApi.sync(account.id);
      } catch {
        // Continue with other accounts
      }
    }

    await Promise.all([mutateStats(), mutateAccounts()]);
    toast({ title: "Sync complete", description: "All accounts have been synced." });
  };

  return (
    <div className="flex flex-col gap-6 p-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold">Dashboard</h1>
          <p className="text-sm text-muted-foreground">
            Overview of your game library
          </p>
        </div>
        <Button onClick={handleSyncAll} variant="outline">
          <RefreshCw className="mr-2 h-4 w-4" />
          Sync All
        </Button>
      </div>

      {/* Stats cards */}
      {statsLoading ? (
        <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
          {[1, 2, 3, 4].map((i) => (
            <div key={i} className="skeleton h-28 rounded-lg" />
          ))}
        </div>
      ) : (
        <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
          <Card>
            <CardHeader className="pb-2">
              <CardDescription className="flex items-center gap-1.5">
                <Library className="h-4 w-4" />
                Total Games
              </CardDescription>
            </CardHeader>
            <CardContent>
              <p className="text-3xl font-bold">
                {(stats?.total_games ?? 0).toLocaleString()}
              </p>
            </CardContent>
          </Card>

          <Card>
            <CardHeader className="pb-2">
              <CardDescription className="flex items-center gap-1.5">
                <Users className="h-4 w-4" />
                Accounts
              </CardDescription>
            </CardHeader>
            <CardContent>
              <p className="text-3xl font-bold">{stats?.total_accounts ?? 0}</p>
            </CardContent>
          </Card>

          <Card>
            <CardHeader className="pb-2">
              <CardDescription className="flex items-center gap-1.5">
                <Clock className="h-4 w-4" />
                Total Playtime
              </CardDescription>
            </CardHeader>
            <CardContent>
              <p className="text-3xl font-bold">
                {(stats?.total_playtime_hours ?? 0).toLocaleString()}h
              </p>
            </CardContent>
          </Card>

          <Card>
            <CardHeader className="pb-2">
              <CardDescription className="flex items-center gap-1.5">
                <TrendingUp className="h-4 w-4" />
                Last Sync
              </CardDescription>
            </CardHeader>
            <CardContent>
              <p className="text-lg font-semibold">
                {stats?.last_sync_at
                  ? formatRelativeTime(stats.last_sync_at)
                  : "Never"}
              </p>
            </CardContent>
          </Card>
        </div>
      )}

      <div className="grid gap-6 md:grid-cols-2">
        {/* Recently played */}
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Recently Played</CardTitle>
            <CardDescription>Your most recently played games</CardDescription>
          </CardHeader>
          <CardContent>
            {statsLoading ? (
              <div className="space-y-3">
                {[1, 2, 3].map((i) => (
                  <div key={i} className="skeleton h-12 rounded" />
                ))}
              </div>
            ) : (stats?.recently_played ?? []).length === 0 ? (
              <p className="text-sm text-muted-foreground">No recently played games</p>
            ) : (
              <div className="space-y-2">
                {(stats?.recently_played ?? []).slice(0, 8).map((game) => (
                  <Link
                    key={game.id}
                    href={`/games/${game.id}`}
                    className="flex items-center gap-3 rounded-md p-2 hover:bg-accent transition-colors"
                  >
                    <div className="relative h-10 w-7 shrink-0 overflow-hidden rounded">
                      {game.cover_portrait_url || game.cover_landscape_url ? (
                        <Image
                          src={(game.cover_portrait_url || game.cover_landscape_url)!}
                          alt={game.title}
                          fill
                          className="object-cover"
                          unoptimized
                        />
                      ) : (
                        <div className="flex h-full w-full items-center justify-center bg-muted">
                          <Gamepad2 className="h-4 w-4 text-muted-foreground/30" />
                        </div>
                      )}
                    </div>
                    <div className="flex-1 min-w-0">
                      <p className="truncate text-sm font-medium">{game.title}</p>
                      <p className="text-xs text-muted-foreground">
                        {formatPlaytime(game.playtime_minutes)} ·{" "}
                        {formatRelativeTime(game.last_played_at)}
                      </p>
                    </div>
                  </Link>
                ))}
              </div>
            )}
            <Button asChild variant="ghost" size="sm" className="mt-3 w-full">
              <Link href="/library">View all games →</Link>
            </Button>
          </CardContent>
        </Card>

        {/* Account status */}
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Account Status</CardTitle>
            <CardDescription>Sync status for each account</CardDescription>
          </CardHeader>
          <CardContent>
            {accounts.length === 0 ? (
              <div className="text-center py-4">
                <p className="text-sm text-muted-foreground">No accounts configured</p>
                <Button asChild variant="outline" size="sm" className="mt-3">
                  <Link href="/accounts">Add Account</Link>
                </Button>
              </div>
            ) : (
              <div className="space-y-3">
                {accounts.map((account) => (
                  <div
                    key={account.id}
                    className="flex items-center justify-between rounded-md border border-border p-3"
                  >
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-medium">{account.display_name}</span>
                        <Badge
                          className={`${getPlatformColor(account.platform)} text-white border-0 text-[10px]`}
                        >
                          {getPlatformDisplayName(account.platform)}
                        </Badge>
                        {!account.is_enabled && (
                          <Badge variant="outline" className="text-[10px]">Disabled</Badge>
                        )}
                      </div>
                      <p className="text-xs text-muted-foreground mt-0.5">
                        {account.game_count ?? 0} games ·{" "}
                        {account.last_sync_at
                          ? `Synced ${formatRelativeTime(account.last_sync_at)}`
                          : "Never synced"}
                      </p>
                      {account.last_error && (
                        <p className="text-xs text-destructive mt-0.5 truncate max-w-xs">
                          ⚠ {account.last_error}
                        </p>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
            <Button asChild variant="ghost" size="sm" className="mt-3 w-full">
              <Link href="/accounts">Manage accounts →</Link>
            </Button>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
