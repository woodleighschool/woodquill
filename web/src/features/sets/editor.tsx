import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useBlocker } from "@tanstack/react-router";
import {
  ArrowLeft,
  BookOpen,
  WandSparkles,
  Copy,
  Ellipsis,
  LockKeyhole,
  Plus,
  RotateCcw,
  Trash2,
} from "lucide-react";
import { useState, type ReactNode } from "react";

import { Thread } from "@components/assistant-ui/elements/thread.aui";
import { AsyncButton } from "@components/async-button";
import { Busy, Failure, Tip } from "@components/common";
import { ConfirmDialog } from "@components/confirm-dialog";
import { Topbar } from "@components/layout/app-topbar";
import { DocumentTitle } from "@components/layout/document-title";
import { Alert, AlertDescription } from "@components/ui/alert";
import {
  Attachment,
  AttachmentAction,
  AttachmentActions,
  AttachmentTrigger,
} from "@components/ui/attachment";
import { Button } from "@components/ui/button";
import { Checkbox } from "@components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogHeader,
  DialogFooter,
  DialogClose,
} from "@components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@components/ui/dropdown-menu";
import { Field, FieldLabel, FieldDescription } from "@components/ui/field";
import { Input } from "@components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@components/ui/select";
import { Spinner } from "@components/ui/spinner";
import { Switch } from "@components/ui/switch";
import { Tabs, TabsList, TabsTrigger } from "@components/ui/tabs";
import { Textarea } from "@components/ui/textarea";
import { chatQuery } from "@features/chat/queries";
import { sendTurn } from "@features/chat/runtime";
import { useDraftAssistant, useSaveAssistant, useRemoveAssistant } from "@features/sets/queries";
import { ResourceSummary, Resources } from "@features/sets/resources";
import { SetIcon } from "@features/sets/set-icon";
import { useIsMobile } from "@hooks/use-mobile";
import { useOverlay } from "@hooks/use-overlay";
import type { Reusable, Assistant, Draft, Model, Resource, Set } from "@lib/api";
import { cn, countLabel, modelName } from "@lib/utils";

interface Props {
  set: Set;
  assistant?: Assistant;
  reuse?: Reusable;
  warning?: ReactNode;
  resources: Resource[];
  models: Model[];
  onSave: (id?: number) => void;
  close: () => void;
}

function initialDraft(current: Assistant | undefined, models: Model[], reuse?: Reusable): Draft {
  const assistant = current ?? reuse;
  return {
    opening: assistant?.opening ?? "",
    name: assistant?.name ?? "",
    description: assistant?.description ?? "",
    instructions: assistant?.instructions ?? "",
    provider: current?.provider ?? models[0]?.provider ?? "openai",
    starters: assistant?.starters ?? [],
    resource_ids: current?.resource_ids ?? [],
    show_sources: current?.show_sources ?? false,
  };
}

function ModelSelect({
  models,
  value,
  change,
}: {
  models: Model[];
  value: Draft["provider"];
  change: (value: Draft["provider"]) => void;
}) {
  const active = models.find((m) => m.provider === value);
  return (
    <Field>
      <FieldLabel htmlFor="provider">Model for This Set</FieldLabel>
      <Select
        value={value}
        onValueChange={(v) => {
          if (v) change(v);
        }}
        disabled={!models.length}
      >
        <SelectTrigger id="provider" aria-label="Model for this Set" className="h-9 w-full">
          <SelectValue className="min-w-0 truncate">
            {active
              ? modelName(active.id) + " · " + active.destination
              : models.length
                ? "Choose an available model"
                : "No model configured"}
          </SelectValue>
        </SelectTrigger>
        <SelectContent>
          {models.map((m) => (
            <SelectItem value={m.provider} key={m.provider}>
              {modelName(m.id)} · {m.destination}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </Field>
  );
}

function DraftFromBrief({
  setId,
  models,
  initial,
  close,
  apply,
}: {
  setId: number;
  models: Model[];
  initial: Draft["provider"];
  close: () => void;
  apply: (draft: Draft) => void;
}) {
  const dialog = useOverlay(close);
  const [provider, select] = useState(initial);
  const [text, setText] = useState("");
  const [controller] = useState(() => new AbortController());
  const generate = useDraftAssistant(setId, controller.signal);
  return (
    <Dialog
      {...dialog}
      onOpenChange={(next) => {
        if (!next) controller.abort();
        dialog.onOpenChange(next);
      }}
    >
      <DialogContent className="max-h-[90dvh] gap-5 overflow-y-auto p-6 sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Draft from a Brief</DialogTitle>
        </DialogHeader>
        <form
          className="grid min-w-0 gap-5"
          onSubmit={(event) => {
            event.preventDefault();
            if (generate.isPending || !text.trim()) return;
            generate.mutate(
              { provider, text: text.trim() },
              {
                onSuccess: (result) => {
                  if (controller.signal.aborted) return;
                  apply(result);
                  dialog.onOpenChange(false);
                },
              },
            );
          }}
        >
          <Field>
            <FieldLabel htmlFor="brief">What should this assistant help with?</FieldLabel>
            <Textarea
              id="brief"
              className="min-h-36 leading-relaxed"
              value={text}
              onChange={(event) => setText(event.target.value)}
              readOnly={generate.isPending}
              required
              maxLength={6000}
              placeholder="Describe a task, how the assistant should respond and an example of a good answer."
            />
          </Field>
          <fieldset disabled={generate.isPending} className="min-w-0">
            <ModelSelect models={models} value={provider} change={select} />
          </fieldset>
          {generate.error && <Failure error={generate.error} />}
          <DialogFooter>
            <DialogClose render={<Button type="button" variant="outline" />}>Cancel</DialogClose>
            <Button type="submit" disabled={!text.trim() || generate.isPending}>
              {generate.isPending ? (
                <>
                  <Spinner />
                  <span className="motion-safe:shimmer">Drafting…</span>
                </>
              ) : (
                <>
                  <WandSparkles />
                  Create
                </>
              )}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function Editor({
  set,
  assistant,
  reuse,
  models,
  resources,
  onSave,
  close,
  warning,
}: Props) {
  const qc = useQueryClient();
  const mobile = useIsMobile();
  const [original] = useState(() => initialDraft(assistant, models, reuse));
  const [fields, setFields] = useState(original);
  const [starterText, setStarters] = useState(original.starters.join("\n"));
  const [copy, setCopy] = useState(false);
  const [tab, setTab] = useState("edit");
  const [modal, setModal] = useState<"remove" | "library" | "brief" | Resource>();
  const [previewChat, setPreviewChat] = useState<{ id: string; version: string }>();
  const [revision, setRevision] = useState(0);
  const [showSources, setShowSources] = useState(false);
  const preview = useQuery(chatQuery(previewChat?.id ?? ""));
  const shared = (assistant?.set_count ?? 0) > 1;
  const readOnly = !!reuse || (shared && !assistant?.author && !copy);
  const selected = resources.filter((r) => fields.resource_ids.includes(r.id));
  const textBytes = selected.reduce((total, resource) => total + resource.bytes, 0);
  const imageCount = selected.filter((resource) => resource.kind === "image").length;
  const exceedsLimit = textBytes > 80_000 || imageCount > 4 || selected.length > 32;
  const starters = readOnly ? original.starters.join("\n") : starterText;
  const draft: Draft = {
    ...(readOnly ? original : fields),
    provider: fields.provider,
    show_sources: !!selected.length && fields.show_sources,
    starters: starters
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean),
    resource_ids: selected.map((r) => r.id),
  };
  const sharedEdits =
    draft.opening !== original.opening ||
    draft.name !== original.name ||
    draft.description !== original.description ||
    draft.instructions !== original.instructions ||
    starters !== original.starters.join("\n");
  const edited =
    sharedEdits ||
    draft.provider !== original.provider ||
    draft.show_sources !== original.show_sources ||
    JSON.stringify(draft.resource_ids) !== JSON.stringify(original.resource_ids) ||
    copy;
  const save = useSaveAssistant(set.id, onSave);
  const remove = useRemoveAssistant(set.id, onSave);
  const saving = save.isPending || remove.isPending;
  const blocker = useBlocker({
    shouldBlockFn: ({ next }) => next.pathname !== "/login",
    disabled: !edited || saving,
    withResolver: true,
  });
  const version = JSON.stringify([
    draft.name,
    draft.opening,
    draft.instructions,
    draft.provider,
    draft.show_sources,
    selected.map((r) => r.version_id),
  ]);
  const changed = previewChat && previewChat.version !== version;
  const provider = models.find((m) => m.provider === draft.provider);
  const available = !models.length || !!provider;
  const canTry = draft.name.trim() && draft.instructions.trim() && available && !exceedsLimit;
  const patch = (data: Partial<Draft>) => setFields((f) => ({ ...f, ...data }));
  const sourceCount = preview.data?.sources.length ?? (draft.show_sources ? selected.length : 0);
  const last = preview.data?.turns.at(-1);
  const repeat = useMutation({
    mutationFn: async (prompt: string) => {
      const chat = await sendTurn(set.id, { preview: draft }, { id: crypto.randomUUID(), prompt });
      return { chat, version };
    },
    onSuccess: ({ chat, version: previewVersion }) => {
      qc.setQueryData(chatQuery(chat.id).queryKey, chat);
      setPreviewChat({ id: chat.id, version: previewVersion });
      setRevision((r) => r + 1);
    },
  });
  const running = last?.status === "running" || repeat.isPending;
  function fresh() {
    setPreviewChat(undefined);
    setRevision((r) => r + 1);
  }
  function toggle(resource: Resource, checked: boolean) {
    patch({
      resource_ids: checked
        ? [...draft.resource_ids, resource.id]
        : draft.resource_ids.filter((id) => id !== resource.id),
    });
  }
  const submit = (
    <AsyncButton
      form="assistant-form"
      isPending={save.isPending}
      type="submit"
      disabled={!available || exceedsLimit || (!!assistant && !edited)}
    >
      {reuse
        ? "Add"
        : copy
          ? "Save Copy"
          : shared && sharedEdits
            ? "Save to " + assistant?.set_count + " Sets"
            : assistant
              ? "Save"
              : "Create"}
    </AsyncButton>
  );
  return (
    <div className="@container/editor flex h-full min-h-0 flex-col overflow-hidden">
      <DocumentTitle title={assistant?.name ?? reuse?.name ?? "New Assistant"} />
      <Topbar>
        <Tip label="Back to Chat">
          <Button
            size="icon"
            variant="ghost"
            className="sm:-ml-2"
            aria-label="Back to Chat"
            disabled={saving}
            onClick={close}
          >
            <ArrowLeft />
          </Button>
        </Tip>
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-sm font-semibold sm:text-base">
            {reuse ? "Reuse Assistant" : assistant ? "Edit Assistant" : "New Assistant"}
          </h1>
          <div className="truncate text-xs text-muted-foreground">{set.name}</div>
        </div>
        {assistant && (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  size="icon"
                  variant="ghost"
                  aria-label="Assistant Options"
                  disabled={saving}
                />
              }
            >
              <Ellipsis />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {shared && (
                <DropdownMenuItem onClick={() => setCopy(!copy)}>
                  <Copy />
                  {copy ? "Keep Shared Assistant" : "Make a Local Copy"}
                </DropdownMenuItem>
              )}
              <DropdownMenuItem variant="destructive" onClick={() => setModal("remove")}>
                <Trash2 />
                Remove from Set
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
        {!mobile && submit}
      </Topbar>
      {warning}
      <div className="flex shrink-0 items-center gap-2 border-b p-2 @3xl/editor:hidden">
        <Tabs value={tab} onValueChange={(v) => setTab(String(v))} className="min-w-0 flex-1">
          <TabsList className="w-full">
            <TabsTrigger value="edit">Edit</TabsTrigger>
            <TabsTrigger value="preview">Preview</TabsTrigger>
          </TabsList>
        </Tabs>
        {mobile && submit}
      </div>
      <div
        inert={saving}
        className="grid min-h-0 flex-1 @3xl/editor:grid-cols-[minmax(24rem,43%)_1fr]"
      >
        <form
          id="assistant-form"
          className={cn(
            "min-w-0 overflow-y-auto px-5 py-6 motion-safe:animate-content-in @3xl/editor:border-r @3xl/editor:px-8",
            tab !== "edit" && "hidden @3xl/editor:block",
          )}
          onSubmit={(e) => {
            e.preventDefault();
            if (saving || exceedsLimit || !available || (assistant && !edited)) return;
            if (reuse) save.mutate({ action: "reuse", id: reuse.id, body: draft });
            else if (assistant)
              save.mutate({ action: "update", id: assistant.id, copy, body: draft });
            else save.mutate({ action: "create", body: draft });
          }}
          onInvalidCapture={() => setTab("edit")}
        >
          <div className="mx-auto flex max-w-xl flex-col gap-5 pb-6">
            {!assistant && !reuse && !sharedEdits && provider && (
              <Button
                type="button"
                variant="outline"
                className="w-fit"
                onClick={() => setModal("brief")}
              >
                <WandSparkles />
                Draft from a Brief
              </Button>
            )}
            {(shared || readOnly || copy) && (
              <Alert>
                <Copy />
                <AlertDescription className="grid gap-2">
                  {reuse
                    ? "Review the model and select resources. This assistant will share instructions after you add it to this set."
                    : copy
                      ? "Saving replaces this assistant in this set with your own copy. Current chats become read-only."
                      : readOnly
                        ? "Another author owns these instructions. You can change this set’s model and sources."
                        : "The assistant’s text is shared across " +
                          assistant?.set_count +
                          " sets. Model and resources apply only to this set."}
                  {!reuse && (
                    <Button
                      type="button"
                      variant="outline"
                      className="mr-auto"
                      size="sm"
                      onClick={() => setCopy(!copy)}
                    >
                      {copy ? "Keep Shared Assistant" : "Make a Local Copy"}
                    </Button>
                  )}
                </AlertDescription>
              </Alert>
            )}
            <Field>
              <FieldLabel htmlFor="assistant-name">Name</FieldLabel>
              <Input
                id="assistant-name"
                value={draft.name}
                onChange={(e) => patch({ name: e.target.value })}
                required
                readOnly={readOnly}
                placeholder="Give this assistant a name"
                maxLength={100}
                className="h-9"
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="description">Description</FieldLabel>
              <Textarea
                id="description"
                value={draft.description}
                onChange={(e) => patch({ description: e.target.value })}
                readOnly={readOnly}
                placeholder="What can people ask about?"
                maxLength={500}
                className="min-h-10 leading-relaxed"
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="opening">Opening Message</FieldLabel>
              <Textarea
                id="opening"
                className="min-h-16 leading-relaxed"
                value={draft.opening ?? ""}
                onChange={(e) => patch({ opening: e.target.value })}
                readOnly={readOnly}
                maxLength={2000}
                placeholder="Optional first message or question from the assistant"
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="instructions">Instructions</FieldLabel>
              <Textarea
                id="instructions"
                className="min-h-36 leading-relaxed"
                value={draft.instructions}
                onChange={(e) => patch({ instructions: e.target.value })}
                required
                readOnly={readOnly}
                maxLength={12000}
                placeholder="Describe how to respond, what to ask and when to use the sources. Markdown is supported."
              />
            </Field>
            <ModelSelect
              models={models}
              value={fields.provider}
              change={(value) => patch({ provider: value })}
            />
            <section className="space-y-2">
              <div className="flex items-center gap-2">
                <h2 className="text-sm font-medium">Resources</h2>
                <Button
                  className="ml-auto"
                  size="sm"
                  variant="outline"
                  type="button"
                  onClick={() => setModal("library")}
                >
                  <Plus />
                  Add
                </Button>
              </div>
              {selected.length > 0 && (
                <p
                  className={cn(
                    "text-xs text-muted-foreground",
                    exceedsLimit && "font-medium text-destructive",
                  )}
                >
                  {Math.ceil(textBytes / 100) / 10} of 80 KB · {imageCount} of 4 images
                  {selected.length > 32
                    ? " · Select up to 32 resources"
                    : exceedsLimit && " · Select fewer resources"}
                </p>
              )}
              {resources.length ? (
                <div className="grid min-w-0 gap-2">
                  {resources.map((r) => (
                    <Attachment
                      key={r.id}
                      className="w-full min-w-0 flex-nowrap gap-3 has-data-checked:border-foreground/30"
                      state={r.readable ? "done" : "error"}
                    >
                      <Checkbox
                        id={"source-" + r.id}
                        className="ml-1"
                        aria-label={r.name}
                        disabled={!r.readable}
                        checked={draft.resource_ids.includes(r.id)}
                        onCheckedChange={(checked) => toggle(r, checked)}
                      />
                      <ResourceSummary resource={r} />
                      <AttachmentTrigger
                        render={
                          <label htmlFor={"source-" + r.id}>
                            <span className="sr-only">{r.name}</span>
                          </label>
                        }
                        className={r.readable ? "cursor-pointer" : "cursor-not-allowed"}
                      />
                      <AttachmentActions>
                        <Tip label="View Source">
                          <AttachmentAction
                            type="button"
                            aria-label={"View " + r.name}
                            size="icon-sm"
                            onClick={() => setModal(r)}
                          >
                            <BookOpen />
                          </AttachmentAction>
                        </Tip>
                      </AttachmentActions>
                    </Attachment>
                  ))}
                </div>
              ) : (
                <p className="text-sm text-muted-foreground">
                  Add a file, note or link to this set.
                </p>
              )}
              {selected.length > 0 && (
                <Field orientation="horizontal" className="py-1">
                  <Switch
                    id="show-sources"
                    checked={!!draft.show_sources}
                    onCheckedChange={(checked) => patch({ show_sources: checked })}
                  />
                  <FieldLabel htmlFor="show-sources">Let members open these sources</FieldLabel>
                </Field>
              )}
              {assistant?.resource_ids.some((id) => !draft.resource_ids.includes(id)) && (
                <p className="text-xs/5 text-muted-foreground">
                  Chats that used a deselected resource will become read-only.
                </p>
              )}
            </section>
            <Field>
              <FieldLabel htmlFor="starters">Conversation Starters</FieldLabel>
              <Textarea
                id="starters"
                className="min-h-20 leading-relaxed"
                value={starters}
                onChange={(e) => setStarters(e.target.value)}
                readOnly={readOnly}
                maxLength={3005}
                placeholder="One suggested message per line"
              />
              <FieldDescription>Up to 6 starters, one per line.</FieldDescription>
            </Field>
          </div>
        </form>
        <section
          className={cn(
            "flex min-h-0 min-w-0 flex-col motion-safe:animate-content-in",
            tab !== "preview" && "hidden @3xl/editor:flex",
          )}
        >
          <div className="flex min-h-14 items-center gap-2 border-b px-4 sm:px-6">
            <LockKeyhole className="hidden size-4 text-muted-foreground @3xl/editor:block" />
            <h2 className="hidden truncate font-medium @3xl/editor:block">Preview</h2>
            <span className="mr-auto truncate text-sm text-muted-foreground">
              {preview.data
                ? modelName(preview.data.model)
                : provider
                  ? modelName(provider.id)
                  : null}
            </span>
            {sourceCount > 0 && (
              <Button
                variant="ghost"
                size="sm"
                aria-label={countLabel(sourceCount, "source")}
                onClick={() => setShowSources(true)}
              >
                <BookOpen />
                <span className="hidden @5xl/editor:inline">
                  {countLabel(sourceCount, "source")}
                </span>
                <span className="@5xl/editor:hidden">{sourceCount}</span>
              </Button>
            )}
            {previewChat && (
              <Button variant="outline" size="sm" onClick={fresh} disabled={running}>
                <RotateCcw />
                Start Fresh
              </Button>
            )}
          </div>
          {changed && (
            <div className="flex flex-wrap items-center justify-between gap-2 bg-accent px-5 py-2 text-sm">
              Previewing an earlier draft
              {last && !last.generated && !last.images.length && !last.files.length && (
                <Button
                  size="sm"
                  disabled={!canTry || running}
                  onClick={() => repeat.mutate(last.prompt)}
                >
                  {repeat.isPending && <Spinner />}
                  Ask Again with Changes
                </Button>
              )}
            </div>
          )}
          {preview.error ? (
            <Failure error={preview.error} />
          ) : previewChat && preview.isPending ? (
            <Busy />
          ) : !canTry && !previewChat ? (
            <div className="m-auto max-w-sm space-y-3 p-8 text-center text-muted-foreground">
              <SetIcon icon={set.icon} className="mx-auto size-8" />
              <p>
                {exceedsLimit
                  ? "Select fewer resources to preview."
                  : !available
                    ? "Choose an available model to preview."
                    : "Add a name and instructions to try the assistant before saving."}
              </p>
            </div>
          ) : (
            <Thread
              key={revision}
              set={set}
              chat={preview.data}
              preview={draft}
              model={models.find((m) => m.provider === (preview.data?.provider ?? draft.provider))}
              onOpen={(id) => setPreviewChat({ id, version })}
              fresh={fresh}
            />
          )}
        </section>
      </div>
      {modal === "brief" && (
        <DraftFromBrief
          setId={set.id}
          models={models}
          initial={draft.provider}
          close={() => setModal(undefined)}
          apply={(suggestion) => {
            patch({
              name: suggestion.name,
              description: suggestion.description,
              instructions: suggestion.instructions,
              provider: suggestion.provider,
              opening: suggestion.opening ?? "",
            });
            setStarters(suggestion.starters.join("\n"));
          }}
        />
      )}
      {(modal === "library" || typeof modal === "object") && (
        <Resources
          set={set}
          resources={resources}
          onAdded={(r) => setFields((f) => ({ ...f, resource_ids: [...f.resource_ids, r.id] }))}
          initial={modal === "library" ? undefined : modal}
          close={() => setModal(undefined)}
        />
      )}
      {showSources && (
        <Resources
          set={set}
          resources={preview.data?.sources ?? selected}
          sources
          close={() => setShowSources(false)}
        />
      )}
      <ConfirmDialog
        open={blocker.status === "blocked"}
        title="Discard Changes?"
        description="Your unsaved edits will be lost."
        confirmLabel="Discard"
        variant="destructive"
        onOpenChange={(open) => {
          if (!open) blocker.reset?.();
        }}
        onConfirm={() => blocker.proceed?.()}
      />
      <ConfirmDialog
        open={modal === "remove" && !!assistant}
        onOpenChange={(open) => {
          if (!open) setModal(undefined);
        }}
        title={`Remove ${assistant?.name}?`}
        confirmLabel="Remove"
        variant="destructive"
        description="This removes the assistant from this set and makes its chats read-only. Other sets keep their copy of the instructions."
        pending={remove.isPending}
        onConfirm={() => {
          if (assistant) remove.mutate(assistant.id);
        }}
      />
    </div>
  );
}
