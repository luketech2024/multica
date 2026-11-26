"use client";

import { useEffect, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useWorkspaceId } from "@multica/core/hooks";
import {
  jumpserverAssetsOptions,
  jumpserverAssetOptions,
} from "@multica/core/workbench/jumpserver";
import { Button } from "@multica/ui/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@multica/ui/components/ui/popover";
import {
  Command,
  CommandInput,
  CommandList,
  CommandEmpty,
  CommandItem,
} from "@multica/ui/components/ui/command";
import { useT } from "../../i18n";

export function JumpserverTargetPicker({
  connectionId,
  assetId,
  account,
  onChange,
}: {
  connectionId: string;
  assetId: string;
  account: string;
  onChange: (assetId: string, account: string) => void;
}) {
  const { t } = useT("projects");
  const wsId = useWorkspaceId();
  const [assetOpen, setAssetOpen] = useState(false);
  const [accountOpen, setAccountOpen] = useState(false);
  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => setDebouncedSearch(search), 250);
    return () => clearTimeout(timer);
  }, [search]);
  const assets = useInfiniteQuery({
    ...jumpserverAssetsOptions(wsId, connectionId, debouncedSearch),
    enabled: !!wsId && !!connectionId && assetOpen,
  });
  const detail = useQuery(jumpserverAssetOptions(wsId, connectionId, assetId));
  const items = assets.data?.pages.flatMap((page) => page.results) ?? [];
  const selected = detail.data ?? items.find((item) => item.id === assetId);
  const pendingSearch = search !== debouncedSearch || assets.isFetching;
  const selectedLabel = selected
    ? `${selected.name} · ${selected.address}`
    : assetId;
  return (
    <>
      <div className="grid min-w-0 flex-1 gap-1">
        <span>{t(($) => $.jumpserver.asset)}</span>
        <Popover open={assetOpen} onOpenChange={setAssetOpen}>
          <PopoverTrigger
            render={
              <Button
                type="button"
                variant="outline"
                role="combobox"
                aria-label={t(($) => $.jumpserver.asset)}
                aria-expanded={assetOpen}
                disabled={!connectionId}
                className="w-full justify-start"
              />
            }
          >
            <span className="truncate">
              {selectedLabel || t(($) => $.jumpserver.select_asset)}
            </span>
          </PopoverTrigger>
          <PopoverContent
            align="start"
            className="w-96 max-w-[calc(100vw-2rem)] p-0"
          >
            <Command shouldFilter={false}>
              <CommandInput
                value={search}
                onValueChange={setSearch}
                placeholder={t(($) => $.jumpserver.search_assets)}
                aria-label={t(($) => $.jumpserver.search_assets)}
                maxLength={200}
              />
              <CommandList aria-busy={pendingSearch}>
                {pendingSearch && (
                  <p role="status" className="p-3">
                    {t(($) => $.jumpserver.loading)}
                  </p>
                )}
                {assets.error ? (
                  <p role="alert" className="p-3">
                    {assets.error.message}
                  </p>
                ) : (
                  !pendingSearch && (
                    <CommandEmpty>
                      {t(($) => $.jumpserver.no_matches)}
                    </CommandEmpty>
                  )
                )}
                {search === debouncedSearch &&
                  items.map((asset) => (
                    <CommandItem
                      key={asset.id}
                      value={asset.id}
                      data-checked={asset.id === assetId}
                      onSelect={() => {
                        if (asset.id !== assetId) onChange(asset.id, "");
                        setAssetOpen(false);
                      }}
                    >
                      <div className="min-w-0">
                        <div className="break-all">
                          {asset.name} · {asset.address}
                        </div>
                        <div className="text-caption text-muted-foreground">
                          {asset.id}
                        </div>
                      </div>
                    </CommandItem>
                  ))}
              </CommandList>
              {assets.error && (
                <Button
                  type="button"
                  variant="ghost"
                  onClick={() => void assets.refetch()}
                >
                  {t(($) => $.jumpserver.refresh)}
                </Button>
              )}
              {assets.hasNextPage && (
                <Button
                  type="button"
                  variant="ghost"
                  disabled={pendingSearch}
                  onClick={() => void assets.fetchNextPage()}
                >
                  {t(($) => $.jumpserver.load_more)}
                </Button>
              )}
            </Command>
          </PopoverContent>
        </Popover>
      </div>
      <div className="grid min-w-0 flex-1 gap-1">
        <span>{t(($) => $.jumpserver.account)}</span>
        <Popover open={accountOpen} onOpenChange={setAccountOpen}>
          <PopoverTrigger
            render={
              <Button
                type="button"
                variant="outline"
                role="combobox"
                aria-label={t(($) => $.jumpserver.account)}
                aria-expanded={accountOpen}
                disabled={!connectionId || !assetId}
                className="w-full justify-start"
              />
            }
          >
            <span className="truncate">
              {account || t(($) => $.jumpserver.select_account)}
            </span>
          </PopoverTrigger>
          <PopoverContent
            align="start"
            className="w-80 max-w-[calc(100vw-2rem)] p-0"
          >
            <Command>
              <CommandInput
                placeholder={t(($) => $.jumpserver.search_accounts)}
                aria-label={t(($) => $.jumpserver.search_accounts)}
              />
              <CommandList>
                {detail.isPending ? (
                  <p role="status" className="p-3">
                    {t(($) => $.jumpserver.loading)}
                  </p>
                ) : (
                  !detail.error && (
                    <CommandEmpty>
                      {t(($) => $.jumpserver.no_matches)}
                    </CommandEmpty>
                  )
                )}
                {(detail.data?.accounts ?? []).map((item) => (
                  <CommandItem
                    key={item.username}
                    value={item.username}
                    keywords={[item.name]}
                    data-checked={item.username === account}
                    onSelect={() => {
                      onChange(assetId, item.username);
                      setAccountOpen(false);
                    }}
                  >
                    <span className="break-all">
                      {item.name} · {item.username}
                    </span>
                  </CommandItem>
                ))}
              </CommandList>
            </Command>
          </PopoverContent>
        </Popover>
        {detail.error && (
          <div role="alert" className="text-caption">
            {detail.error.message}
            <Button
              type="button"
              variant="ghost"
              onClick={() => void detail.refetch()}
            >
              {t(($) => $.jumpserver.refresh)}
            </Button>
          </div>
        )}
      </div>
    </>
  );
}
