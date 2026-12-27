import type { ThreadComposerRuntime } from "@assistant-ui/react";

const prefix = "woodquill:draft:";

export type DraftTarget = { set: number; assistant: number };
export type DraftConflict = { target: DraftTarget; replace: boolean; files: boolean };

export function clearDrafts() {
  try {
    for (const key of Object.keys(sessionStorage)) {
      if (key.startsWith(prefix)) sessionStorage.removeItem(key);
    }
  } catch {
    // Session storage can be disabled on shared devices.
  }
}

export function createDrafts(user: number) {
  const account = prefix + user + ":";
  const fallback = new Map<string, string>();
  const sending = new Map<string, string>();
  let active: { key: string; input: ThreadComposerRuntime } | undefined;

  function newKey(target: DraftTarget) {
    return account + target.set + ":" + target.assistant;
  }
  function read(key: string) {
    const value = fallback.get(key);
    if (value !== undefined) return value;
    try {
      return sessionStorage.getItem(key) ?? "";
    } catch {
      return "";
    }
  }
  function write(key: string, text: string) {
    try {
      if (text) sessionStorage.setItem(key, text);
      else sessionStorage.removeItem(key);
      fallback.delete(key);
    } catch {
      fallback.set(key, text);
    }
  }

  function bind(input: ThreadComposerRuntime, target: DraftTarget, id?: string) {
    const key = id ? account + id : newKey(target);
    const draft = { input, key };
    active = draft;
    const saved = read(key);
    if (saved && sending.get(key) !== saved && !input.getState().text) input.setText(saved);
    const unsubscribe = input.unstable_on("textChange", ({ text, origin }) => {
      // The composer clears before the server accepts the message.
      if (origin !== "send") write(draft.key, text);
    });
    return () => {
      unsubscribe();
      if (active === draft) active = undefined;
    };
  }

  function submitting() {
    if (!active) return undefined;
    const draft = active;
    const { key } = draft;
    const submitted = read(key);
    sending.set(key, submitted);
    function accepted(id: string) {
      sending.delete(key);
      if (draft !== active) {
        if (read(key) === submitted) write(key, "");
        return;
      }
      // A follow-up typed during the first upload belongs to the new chat.
      draft.key = account + id;
      if (key !== draft.key) write(key, "");
      write(draft.key, draft.input.getState().text);
    }
    function failed() {
      sending.delete(key);
      // assistant-ui restores the message itself when the composer is still mounted.
      if (draft === active) return false;
      if (active?.key === key && !active.input.getState().text) active.input.setText(read(key));
      return true;
    }
    return { accepted, failed };
  }

  function move(target: DraftTarget, confirmed: boolean): DraftConflict | undefined {
    if (!active) return undefined;
    const { text, attachments } = active.input.getState();
    const key = newKey(target);
    const saved = read(key);
    const replace = !!text && !!saved && text !== saved;
    if (!confirmed && (attachments.length || replace)) {
      return { target, replace, files: !!attachments.length };
    }
    if (text && key !== active.key) {
      write(key, text);
      write(active.key, "");
    }
    return undefined;
  }

  return {
    bind,
    submitting,
    move,
    hasDraft: () => active && !active.input.getState().isEmpty,
    discard: () => {
      if (active) write(active.key, "");
    },
    remove: (id: string) => write(account + id, ""),
  };
}
