import {
  AssistantRuntimeProvider,
  ComposerPrimitive,
  MessagePrimitive,
  ThreadPrimitive,
  useAui,
  useAuiState,
} from "@assistant-ui/react";
import {
  ArrowDown,
  ArrowUp,
  ArrowUpRight,
  Check,
  Copy,
  Flag,
  RotateCcw,
  Square,
} from "lucide-react";
import { useEffect, useMemo, useState, lazy, Suspense, type ReactNode } from "react";

import {
  ComposerAddAttachment,
  ComposerAttachments,
  ImagePreview,
  DocumentPreview,
} from "@components/assistant-ui/elements/attachment.aui";
import { Failure, Tip } from "@components/common";
import { ConfirmDialog } from "@components/confirm-dialog";
import { Bubble, BubbleContent } from "@components/ui/bubble";
import { Button } from "@components/ui/button";
import { Message, MessageContent, MessageFooter } from "@components/ui/message";
import { Spinner } from "@components/ui/spinner";
import { toast } from "@components/ui/toast";
import type { createDrafts } from "@features/chat/drafts";
import { useReportTurn } from "@features/chat/queries";
import { ResourceLinks } from "@features/chat/resource-links";
import { useChatRuntime } from "@features/chat/runtime";
import { SetIcon } from "@features/sets/set-icon";
import {
  type Assistant,
  type Conversation,
  type Draft,
  type Model,
  type Set,
  type Turn,
} from "@lib/api";
import { isChatImage, maxAttachments, maxDocumentBytes, messageTooLong } from "@lib/uploads";
import { cn } from "@lib/utils";

const MarkdownText = lazy(async () => ({
  default: (await import("@components/assistant-ui/elements/markdown-text")).MarkdownText,
}));

interface ThreadProps {
  set: Set;
  target?: string;
  drafts?: ReturnType<typeof createDrafts>;
  assistant?: Assistant;
  preview?: Draft;
  chat?: Conversation;
  model?: Model;
  onOpen: (id: string) => void | Promise<void>;
  fresh: () => void;
}

export function Thread({
  set,
  target,
  drafts,
  assistant,
  preview,
  chat,
  model,
  onOpen,
  fresh,
}: ThreadProps) {
  const setId = set.id;
  const turns = useMemo(() => new Map(chat?.turns.map((t) => [t.id, t])), [chat?.turns]);
  const bot = preview ?? assistant;
  const start = preview ? { preview } : { assistant_id: assistant?.id };
  const ready =
    !!model && (!chat || (model.id === chat.model && model.destination === chat.destination));
  const input = useChatRuntime({
    setId,
    start,
    chat,
    vision: ready && model.vision,
    onOpen,
    drafts,
  });
  const assistantID = assistant?.id;
  useEffect(() => {
    if (ready && assistantID && drafts && !chat?.closed) {
      return drafts.bind(
        input.runtime.thread.composer,
        { set: setId, assistant: assistantID },
        chat?.id,
      );
    }
    return undefined;
  }, [input.runtime, assistantID, setId, drafts, ready, chat?.id, chat?.closed]);
  const { phase, reconnect, text } = input.progress;
  const empty = !chat?.turns.length && !input.sending;
  const last = chat?.turns.at(-1);
  const starters = bot?.starters ?? [];
  const title = chat?.assistant_name || bot?.name.trim() || "New Assistant";
  const opening = chat ? chat.opening : bot?.opening?.trim();
  const destination = target && turns.has(target) ? target : undefined;
  useEffect(() => {
    if (!destination) return undefined;
    const frame = requestAnimationFrame(() => {
      const row = document.getElementById("turn-" + destination);
      if (!row) return;
      row.scrollIntoView({ block: "center" });
      if (window.matchMedia("(prefers-reduced-motion: no-preference)").matches) {
        row.animate([{ opacity: 0.55 }, { opacity: 1 }], { duration: 580, easing: "ease-out" });
      }
    });
    return () => cancelAnimationFrame(frame);
  }, [destination]);
  let composer: ReactNode;
  if (chat?.closed) {
    composer = (
      <div className="flex flex-wrap items-center justify-center gap-3 rounded-xl border p-4 text-sm">
        A source or assistant was withdrawn. This chat is read-only.
        <Button variant="outline" onClick={fresh}>
          New Chat
        </Button>
      </div>
    );
  } else if (!ready) {
    composer = (
      <output className="rounded-xl border p-4 text-center text-sm text-muted-foreground">
        {chat
          ? "The saved model is unavailable. Start a new chat to use the current model."
          : "No model is available for this chat."}
        {chat && (
          <Button className="ml-2" variant="outline" onClick={fresh}>
            New Chat
          </Button>
        )}
      </output>
    );
  } else {
    composer = (
      <Composer
        vision={model.vision}
        preview={!!preview}
        running={!!input.running}
        pending={input.pending}
        error={input.error}
        title={title}
      />
    );
  }
  return (
    <AssistantRuntimeProvider runtime={input.runtime}>
      <ResourceLinks set={set} sources={chat?.sources ?? []}>
        <ThreadPrimitive.Root className="relative flex min-h-0 w-full min-w-0 flex-1 flex-col bg-background">
          <ThreadPrimitive.Viewport
            turnAnchor="bottom"
            autoScroll={!empty && (!destination || !!input.running || !!input.sending)}
            scrollToBottomOnInitialize={!empty && !destination}
            className="flex min-h-0 flex-1 flex-col overflow-x-hidden overflow-y-auto overscroll-contain"
          >
            {empty && (
              <section
                className={cn(
                  "mx-auto w-full max-w-3xl px-4 pt-10 pb-6 sm:px-6 sm:pt-[clamp(2rem,9dvh,6rem)]",
                  !preview && "motion-safe:animate-content-in",
                )}
              >
                <div className="mb-5 grid size-11 place-items-center rounded-xl border bg-card shadow-xs">
                  <SetIcon icon={set.icon} className="size-5" />
                </div>
                <h1 className="text-2xl font-semibold tracking-tight wrap-anywhere sm:text-[28px]">
                  {title}
                </h1>
                {(opening || bot?.description) && (
                  <p
                    className={cn(
                      "mt-3 max-w-[62ch] text-base/7 text-pretty wrap-anywhere whitespace-pre-wrap",
                      !opening && "text-muted-foreground",
                    )}
                  >
                    {opening || bot?.description}
                  </p>
                )}
              </section>
            )}
            {!empty && (
              <div className="mx-auto flex w-full max-w-3xl flex-col gap-6 px-4 pt-6 pb-8 sm:px-6">
                {opening && (
                  <Message>
                    <MessageContent className="max-w-[68ch] text-base/7 wrap-anywhere whitespace-pre-wrap">
                      {opening}
                    </MessageContent>
                  </Message>
                )}
                <ThreadPrimitive.Messages>
                  {() => (
                    <TranscriptMessage
                      turns={turns}
                      chatId={chat?.id}
                      boundary={chat?.context_boundary}
                    />
                  )}
                </ThreadPrimitive.Messages>
                {input.sending && (
                  <Message align="end" className="motion-safe:animate-content-in">
                    <Bubble align="end" variant="muted" className="max-w-[88%]">
                      <BubbleContent className="space-y-3 rounded-2xl px-4 py-2.5 text-[15px]/6 whitespace-pre-wrap">
                        {input.sending.message.attachments?.map(({ id, file }) =>
                          file ? (
                            isChatImage(file) ? (
                              <ImagePreview key={id} src={file} label={file.name} />
                            ) : (
                              <DocumentPreview key={id} name={file.name} bytes={file.size} />
                            )
                          ) : null,
                        )}
                        {input.sending.prompt}
                      </BubbleContent>
                    </Bubble>
                  </Message>
                )}
                {input.running && (!text || phase !== "generating") && (
                  <Progress phase={phase} reconnect={reconnect} />
                )}
                {last &&
                  !chat?.closed &&
                  ready &&
                  ["failed", "cancelled"].includes(last.status) && (
                    <Button
                      className="-mt-4 mr-auto"
                      variant="outline"
                      size="sm"
                      disabled={input.pending}
                      onClick={input.retry}
                    >
                      <RotateCcw />
                      Retry
                    </Button>
                  )}
              </div>
            )}
            {empty && (
              <div className="mx-auto mt-auto w-full max-w-3xl px-4 sm:px-6">
                {ready && starters.length > 0 && <Starters starters={starters} />}
              </div>
            )}
            <ThreadPrimitive.ViewportFooter
              className={cn(
                "sticky bottom-0 mx-auto flex w-full max-w-3xl flex-col bg-background px-4 pt-2 pb-4 sm:px-6 sm:pb-6",
                !empty && "mt-auto",
              )}
            >
              {!empty && (
                <ThreadPrimitive.ScrollToBottom
                  render={
                    <Button
                      variant="outline"
                      size="icon"
                      className="absolute -top-12 z-10 self-center rounded-full shadow-sm disabled:invisible"
                      aria-label="Scroll to bottom"
                    />
                  }
                >
                  <ArrowDown />
                </ThreadPrimitive.ScrollToBottom>
              )}
              {!!chat?.omitted_images && (
                <p className="mb-2 text-center text-xs text-muted-foreground">
                  Only the last 4 images are in context.
                </p>
              )}
              {composer}
            </ThreadPrimitive.ViewportFooter>
          </ThreadPrimitive.Viewport>
        </ThreadPrimitive.Root>
      </ResourceLinks>
    </AssistantRuntimeProvider>
  );
}

function Starters({ starters }: { starters: string[] }) {
  const aui = useAui();
  const empty = useAuiState((s) => s.composer.isEmpty);
  if (!empty) return null;
  return (
    <div className="mb-3 flex w-full flex-col gap-1 motion-safe:animate-content-in">
      {starters.map((text, index) => (
        <Button
          key={index}
          variant="ghost"
          className="h-auto min-h-11 min-w-0 justify-start gap-3 rounded-xl px-3 py-2 text-left font-normal whitespace-normal text-foreground/85"
          onClick={() => {
            aui.composer.setText(text);
            aui.composer.send();
          }}
        >
          <ArrowUpRight className="size-4 text-muted-foreground" />
          <span className="wrap-anywhere">{text}</span>
        </Button>
      ))}
    </div>
  );
}

function Progress({ phase, reconnect }: { phase: string; reconnect: () => void }) {
  if (phase === "interrupted")
    return (
      <div role="alert" className="flex items-center gap-2 text-sm">
        Connection interrupted.
        <Button size="sm" variant="outline" onClick={reconnect}>
          Reconnect
        </Button>
      </div>
    );
  const label =
    phase === "checking"
      ? "Checking reply…"
      : phase === "preparing"
        ? "Preparing…"
        : phase === "imaging"
          ? "Creating image…"
          : "Thinking…";
  return (
    <output className="-mt-5 text-muted-foreground">
      <span className="motion-safe:shimmer">{label}</span>
    </output>
  );
}

function PlainText({ text }: { text: string }) {
  return <p>{text}</p>;
}

function TranscriptMessage({
  turns,
  chatId,
  boundary,
}: {
  turns: Map<string, Turn>;
  chatId?: string;
  boundary?: string;
}) {
  const id = useAuiState((s) => s.message.id);
  const user = useAuiState((s) => s.message.role === "user");
  const turn = turns.get(user ? id.slice(0, -5) : id);
  const text = useAuiState((s) => s.message.content.find((part) => part.type === "text")?.text);
  if (!turn || (!user && turn.status === "running" && !text)) return null;
  if (user)
    return (
      <MessagePrimitive.Root
        id={"turn-" + turn.id}
        render={<Message align="end" className="motion-safe:animate-content-in" />}
      >
        <Bubble align="end" variant="muted" className="max-w-[88%]">
          <BubbleContent className="space-y-3 rounded-2xl px-4 py-2.5 text-[15px]/6 whitespace-pre-wrap">
            {turn.files.map((file) => (
              <DocumentPreview key={file.id} {...file} />
            ))}
            {turn.images.map((file, index) => (
              <ImagePreview
                src={"/api/files/" + file}
                key={file}
                label={"Attached image " + (index + 1)}
              />
            ))}
            <MessagePrimitive.Parts components={{ Text: PlainText }} />
          </BubbleContent>
        </Bubble>
      </MessagePrimitive.Root>
    );
  return (
    <>
      <MessagePrimitive.Root render={<Message className="motion-safe:animate-content-in" />}>
        <MessageContent>
          {text && (
            <Suspense fallback={<span className="whitespace-pre-wrap">{text}</span>}>
              <MessagePrimitive.Parts components={{ Text: MarkdownText }} />
            </Suspense>
          )}
          {turn.generated && (
            <ImagePreview src={"/api/files/" + turn.generated} label="Generated image" />
          )}
          {turn.error && <output className="text-sm text-muted-foreground">{turn.error}</output>}
          {(turn.reply || turn.generated) && (
            <MessageFooter className="-ml-1.5 gap-1 px-0">
              {turn.reply && <CopyAction text={turn.reply} />}
              {chatId && <ReportAction turn={turn} chatId={chatId} />}
            </MessageFooter>
          )}
        </MessageContent>
      </MessagePrimitive.Root>
      {boundary === turn.id && (
        <div className="flex items-center gap-3 text-xs text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
          Earlier messages are outside the current context
        </div>
      )}
    </>
  );
}

function ReportAction({ turn, chatId }: { turn: Turn; chatId: string }) {
  const [open, setOpen] = useState(false);
  const label = turn.reported ? "Reported" : "Report Reply";
  return (
    <>
      <Tip label={label}>
        <Button
          aria-label={label}
          size="icon-sm"
          variant="ghost"
          disabled={turn.reported}
          onClick={() => setOpen(true)}
        >
          <Flag className={turn.reported ? "fill-current" : undefined} />
        </Button>
      </Tip>
      {open && <ReportDialog chatId={chatId} turnId={turn.id} close={() => setOpen(false)} />}
    </>
  );
}

function ReportDialog({
  chatId,
  turnId,
  close,
}: {
  chatId: string;
  turnId: string;
  close: () => void;
}) {
  const report = useReportTurn(chatId);
  return (
    <ConfirmDialog
      open
      title="Report Reply?"
      confirmLabel="Report"
      description="Send this exchange to an administrator for review?"
      onOpenChange={(open) => {
        if (!open) close();
      }}
      pending={report.isPending}
      onConfirm={() => report.mutate(turnId, { onSuccess: close })}
    />
  );
}

function CopyAction({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <Tip label={copied ? "Copied" : "Copy Reply"}>
      <Button
        aria-label="Copy Reply"
        size="icon-sm"
        variant="ghost"
        onClick={() => {
          void navigator.clipboard
            .writeText(text)
            .then(() => {
              setCopied(true);
              return setTimeout(() => setCopied(false), 1600);
            })
            .catch(() => toast.add({ title: "Could not copy this reply.", type: "error" }));
        }}
      >
        {copied ? <Check /> : <Copy />}
      </Button>
    </Tip>
  );
}

function focusMessage(input: HTMLTextAreaElement | null) {
  if (input && window.matchMedia("(pointer: fine)").matches) input.focus({ preventScroll: true });
}

function Composer({
  title,
  preview,
  vision,
  running,
  pending,
  error,
}: {
  title: string;
  preview: boolean;
  vision: boolean;
  running: boolean;
  pending: boolean;
  error: Error | null;
}) {
  const aui = useAui();
  const tooMany = useAuiState((s) => s.composer.attachments.length > maxAttachments);
  const tooLong = useAuiState((s) => messageTooLong(s.composer.text));
  const invalid = tooMany || tooLong;
  useEffect(
    () =>
      aui.on("composer.attachmentAddError", () => {
        toast.add({
          type: "error",
          title: "Could not attach this file.",
          description: vision
            ? "Choose Markdown, plain text, a PDF, PNG, JPEG or WebP."
            : "Choose Markdown, plain text or a PDF.",
        });
      }),
    [aui, vision],
  );
  return (
    <div className="grid min-w-0 gap-2">
      {invalid ? (
        <p role="alert" className="text-sm text-destructive">
          {tooMany
            ? "Attach up to 4 files per message."
            : "Shorten the message to 8,000 characters or attach it as a file."}
        </p>
      ) : (
        error && <Failure error={error} />
      )}
      <ComposerPrimitive.Root
        className="flex min-w-0 flex-col"
        onSubmitCapture={(event) => {
          if (invalid) {
            event.preventDefault();
            event.stopPropagation();
          }
        }}
      >
        <ComposerPrimitive.AttachmentDropzone
          render={
            <div className="@container flex w-full min-w-0 flex-col rounded-2xl border bg-card p-2 shadow-[0_2px_14px_rgb(0_0_0/0.045)] transition-[box-shadow,border-color] duration-200 focus-within:border-foreground/20 focus-within:shadow-[0_4px_24px_rgb(0_0_0/0.075)] data-[dragging=true]:border-dashed data-[dragging=true]:border-primary data-[dragging=true]:bg-accent" />
          }
        >
          <ComposerAttachments />
          <div className="flex min-w-0 items-end gap-1">
            <ComposerAddAttachment />
            <ComposerPrimitive.Input
              aria-label="Message"
              ref={preview ? undefined : focusMessage}
              unstable_insertNewlineOnTouchEnter
              rows={1}
              placeholder={"Ask " + title}
              submitMode={invalid ? "none" : "enter"}
              addAttachmentOnPaste
              onPasteCapture={async (event) => {
                if (
                  event.clipboardData.files.length ||
                  aui.composer.getState().attachments.length >= maxAttachments
                )
                  return;
                const pasted = event.clipboardData.getData("text/plain");
                if (!messageTooLong(pasted)) return;
                const file = new File([pasted], "Pasted text.md", { type: "text/markdown" });
                if (file.size > maxDocumentBytes) return;
                event.preventDefault();
                const { value, selectionStart, selectionEnd } = event.currentTarget;
                try {
                  await aui.composer.addAttachment(file);
                  if (selectionStart !== selectionEnd && aui.composer.getState().text === value) {
                    aui.composer.setText(
                      value.slice(0, selectionStart) + value.slice(selectionEnd),
                    );
                  }
                } catch {
                  aui.composer.setText(
                    value.slice(0, selectionStart) + pasted + value.slice(selectionEnd),
                  );
                }
              }}
              className="max-h-[min(28dvh,14rem)] min-h-10 min-w-0 flex-1 resize-none overflow-y-auto bg-transparent px-1 py-2 text-base/6 outline-none placeholder:text-muted-foreground"
            />
            {pending ? (
              <Button
                type="button"
                size="icon-lg"
                className="rounded-xl motion-safe:animate-appear"
                disabled
                aria-label="Sending"
              >
                <Spinner />
              </Button>
            ) : running ? (
              <ComposerPrimitive.Cancel
                render={
                  <Button
                    type="button"
                    size="icon-lg"
                    className="rounded-xl motion-safe:animate-appear"
                    aria-label="Stop generating"
                  />
                }
              >
                <Square className="size-3.5 fill-current" />
              </ComposerPrimitive.Cancel>
            ) : (
              <ComposerPrimitive.Send
                disabled={invalid}
                render={
                  <Button
                    type="button"
                    size="icon-lg"
                    className="rounded-xl disabled:opacity-50"
                    aria-label="Send message"
                  />
                }
              >
                <ArrowUp className="size-5" />
              </ComposerPrimitive.Send>
            )}
          </div>
        </ComposerPrimitive.AttachmentDropzone>
      </ComposerPrimitive.Root>
    </div>
  );
}
