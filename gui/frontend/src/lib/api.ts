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
export type Review = Filled<models.Review>;
export type Removal = Filled<models.Removal>;
export type Outcome = Filled<models.Outcome>;
export type Step = models.Step;
export type Icons = Record<string, string | undefined>;

export async function scan(): Promise<Scan> {
  return (await service.Scan()) as Scan;
}

export async function loadIcons(scanId: number): Promise<Icons> {
  return (await service.LoadIcons(scanId)) ?? {};
}

export async function review(scanId: number, keys: string[]): Promise<Review> {
  return (await service.Review(scanId, keys)) as Review;
}

export async function apply(reviewId: number): Promise<Outcome> {
  return (await service.Apply(reviewId)) as Outcome;
}

/** The last removal, or undefined if there is nothing to undo. */
export async function lastRemoval(): Promise<Removal | undefined> {
  return ((await service.LastRemoval()) as Removal | null) ?? undefined;
}

export async function undo(removalId: number): Promise<Outcome> {
  return (await service.Undo(removalId)) as Outcome;
}

export const openPrivacySettings = service.OpenPrivacySettings;
export const openNotificationSettings = service.OpenNotificationSettings;
export const showBackups = service.ShowBackups;

/** Each calls back on an event, and returns a function to stop. */
export const onRescan = (run: () => void) => Events.On("menu:rescan", run);
export const onFind = (run: () => void) => Events.On("menu:find", run);
export const onReview = (run: () => void) => Events.On("menu:review", run);
export const onUndo = (run: () => void) => Events.On("menu:undo", run);
export const onSettings = (run: () => void) => Events.On("menu:settings", run);
export const onStep = (run: (step: Step) => void) => Events.On("change:step", (event) => run(event.data));
export const onStillBusy = (run: () => void) => Events.On("change:busy", run);

export function message(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
