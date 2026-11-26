import {
  queryOptions,
  infiniteQueryOptions,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../api";
import type {
  JumpserverBindingInput,
  JumpserverConnectionInput,
  JumpserverRequest,
} from "./jumpserver-schemas";
export * from "./jumpserver-schemas";

export const jumpserverAssetsOptions = (
  wsId: string,
  connectionId: string,
  search: string,
) =>
  infiniteQueryOptions({
    queryKey: ["jumpserver", wsId, connectionId, "assets", search],
    queryFn: ({ pageParam }) =>
      api.listJumpserverAssets(connectionId, search, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last, pages) => {
      const loaded = pages.reduce(
        (count, page) => count + page.results.length,
        0,
      );
      return last.results.length > 0 && loaded < last.count
        ? loaded
        : undefined;
    },
    enabled: !!wsId && !!connectionId,
  });
export const jumpserverAssetOptions = (
  wsId: string,
  connectionId: string,
  assetId: string,
) =>
  queryOptions({
    queryKey: ["jumpserver", wsId, connectionId, "asset", assetId],
    queryFn: () => api.getJumpserverAsset(connectionId, assetId),
    enabled: !!wsId && !!connectionId && !!assetId,
  });

export const jumpserverKeys = {
  connections: (wsId: string) => ["jumpserver", wsId, "connections"] as const,
  binding: (wsId: string, projectId: string) =>
    ["jumpserver", wsId, projectId, "binding"] as const,
  operations: (wsId: string, projectId: string) =>
    ["jumpserver", wsId, projectId, "operations"] as const,
};
export const jumpserverConnectionsOptions = (wsId: string) =>
  queryOptions({
    queryKey: jumpserverKeys.connections(wsId),
    queryFn: () => api.listJumpserverConnections(),
    enabled: !!wsId,
  });
export const jumpserverBindingOptions = (wsId: string, projectId: string) =>
  queryOptions({
    queryKey: jumpserverKeys.binding(wsId, projectId),
    queryFn: () => api.getJumpserverBinding(projectId),
    enabled: !!wsId && !!projectId,
  });
export const jumpserverOperationsOptions = (wsId: string, projectId: string) =>
  queryOptions({
    queryKey: jumpserverKeys.operations(wsId, projectId),
    queryFn: () => api.listJumpserverOperations(projectId),
    enabled: !!wsId && !!projectId,
    refetchInterval: 5000,
  });
export function useSaveJumpserverConnection(wsId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      data,
    }: {
      id?: string;
      data: JumpserverConnectionInput;
    }) => {
      try {
        return await api.saveJumpserverConnection(data, id);
      } finally {
        data.credentials.ops.secret = "";
        data.credentials.audit.secret = "";
      }
    },
    onSuccess: (data) => {
      qc.setQueryData(jumpserverKeys.connections(wsId), data);
    },
  });
}
export function useSaveJumpserverBinding(wsId: string, projectId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (data: JumpserverBindingInput) =>
      api.saveJumpserverBinding(projectId, data),
    onSuccess: (data) => {
      qc.setQueryData(jumpserverKeys.binding(wsId, projectId), data);
    },
  });
}
export function useSubmitJumpserverOperation(wsId: string, projectId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (data: JumpserverRequest) =>
      api.submitJumpserverOperation(projectId, data),
    onSuccess: () =>
      qc.invalidateQueries({
        queryKey: jumpserverKeys.operations(wsId, projectId),
      }),
  });
}
export function useReadJumpserverResult(wsId: string, projectId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: "refresh" | "audit" }) =>
      api.readJumpserverResult(id, action),
    onSuccess: () =>
      qc.invalidateQueries({
        queryKey: jumpserverKeys.operations(wsId, projectId),
      }),
  });
}

export const jumpserverHistoryOptions = (wsId: string, projectId: string, day: string) =>
  queryOptions({
    queryKey: ["jumpserver", wsId, projectId, "history", day],
    queryFn: () => api.getJumpserverHistory(projectId, day),
    enabled: !!wsId && !!projectId,
    refetchInterval: 5000,
  });
