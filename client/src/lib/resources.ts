// Helpers around Solid's `createResource` loading state.
import type { Resource } from "solid-js";

// True only while a resource is loading for the first time (no data yet).
//
// Solid's `resource.loading` is also true during a refetch (`state ===
// "refreshing"`), even though the previous value is still available. Using
// `loading` to hide content therefore unmounts and remounts it on every
// refetch — the source of the sort/filter flicker. Use this helper instead to
// keep stale content visible while a refetch is in flight.
export function isInitialLoading<T>(res: Resource<T>): boolean {
  return res.state === "pending";
}
