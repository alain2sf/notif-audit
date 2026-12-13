// The only file that talks to the Go side. The generated types allow null for
// every list, because Go does; the service never sends null, and the types
// here say so.
import { Events } from "@wailsio/runtime";
import * as service from "../../bindings/github.com/alain2sf/notif-audit/gui/internal/service/service.js";
import type * as models from "../../bindings/github.com/alain2sf/notif-audit/gui/internal/service/models.js";

type Filled<T> = { [K in keyof T]: T[K] extends (infer E)[] | null ? Filled<E>[] : T[K] };

export type Scan = Filled<models.Scan>;
export type Item = Filled<models.Item>;
export type Check = models.Check;
export type Icons = Record<string, string | undefined>;

export async function scan(): Promise<Scan> {
  return (await service.Scan()) as Scan;
}

export async function loadIcons(scanId: number): Promise<Icons> {
  return (await service.LoadIcons(scanId)) ?? {};
}

export const openPrivacySettings = service.OpenPrivacySettings;

/** Calls back when the menu command is chosen; returns a function to stop. */
export const onRescan = (run: () => void) => Events.On("menu:rescan", run);
export const onFind = (run: () => void) => Events.On("menu:find", run);

export function message(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
