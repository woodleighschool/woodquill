import { createStore } from "@tanstack/react-store";

import { z } from "@lib/zod";

export const sidebarWidth = { min: 240, initial: 340, max: 480 };

const preferences = z.object({
  open: z.boolean().catch(true),
  width: z.number().int().min(sidebarWidth.min).max(sidebarWidth.max).catch(sidebarWidth.initial),
  grouped: z.boolean().catch(false),
  expanded: z.record(z.string(), z.boolean()).catch({}),
});

export function createPreferences(userID: number) {
  const key = "woodquill:preferences:" + userID;
  let saved;
  try {
    saved = preferences.parse(JSON.parse(localStorage.getItem(key) ?? "{}"));
  } catch {
    saved = preferences.parse({});
  }
  const store = createStore(saved);
  store.subscribe((value) => {
    try {
      localStorage.setItem(key, JSON.stringify(value));
    } catch {
      // The in-memory preference still works if the browser blocks storage.
    }
  });
  return store;
}
