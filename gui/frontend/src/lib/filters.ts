import type { Item } from "./api";

export interface Filter {
  id: string;
  label: string;
  matches: (item: Item) => boolean;
}

const status = (id: string, label: string): Filter => ({ id, label, matches: (item) => item.status === id });

export const views: Filter[] = [
  { id: "attention", label: "Needs attention", matches: (item) => item.attention },
  { id: "all", label: "All entries", matches: () => true },
  { id: "helpers", label: "Helpers", matches: (item) => item.status === "helper" },
];

export const problems: Filter[] = [
  status("missing", "Missing app"),
  status("stale-source", "Stale source"),
  status("broken", "Broken entry"),
  status("unknown", "Unknown"),
];

export function search(items: Item[], text: string): Item[] {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  return items.filter((item) => {
    const content = `${item.name} ${item.bundleId} ${item.label} ${item.gone.join(" ")}`.toLowerCase();
    return words.every((word) => content.includes(word));
  });
}
