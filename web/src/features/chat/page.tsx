import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { Bot, Layers, Plus } from "lucide-react";
import { useState } from "react";

import { Thread } from "@components/assistant-ui/elements/thread.aui";
import { Topbar } from "@components/layout/app-topbar";
import { ChatToolbar } from "@components/layout/chat-toolbar";
import { DocumentTitle } from "@components/layout/document-title";
import { QueryError } from "@components/query-error";
import { Button } from "@components/ui/button";
import { Empty, EmptyHeader, EmptyMedia, EmptyTitle, EmptyDescription } from "@components/ui/empty";
import { Skeleton } from "@components/ui/skeleton";
import { Editor } from "@features/sets/editor";
import { reusableQuery } from "@features/sets/queries";
import { useWorkspace } from "@features/workspace/state";
import { ApiError } from "@lib/api";

export function ChatPage() {
  const navigate = useNavigate({ from: "/chat" });
  const {
    location,
    set,
    setId,
    assistant,
    chat,
    model,
    resources,
    workspace,
    revision,
    drafts,
    go,
    fresh,
    setPanel,
    library,
    selected,
  } = useWorkspace();
  // Keep the composer through the first acknowledgement only. Going back to
  // New chat must not reuse its follow-up text or attachments.
  const [thread, setThread] = useState<{ chat?: string; opening?: string; key: number }>({
    chat: location.chat,
    key: 0,
  });
  if (thread.chat !== location.chat) {
    const opening = location.chat && location.chat === thread.opening;
    setThread({ chat: location.chat, key: opening ? thread.key : thread.key + 1 });
  }
  const reusable = useQuery({
    ...reusableQuery(setId),
    enabled: !!(location.edit && location.reuse && set?.manager),
  });
  const reuse = reusable.isEnabled
    ? reusable.data?.find((a) => a.id === location.reuse)
    : undefined;
  const queries = [library, selected, reusable].filter((query) => query.isEnabled);
  const pending = queries.some((query) => query.isPending);
  // Keep the draft mounted across transient refresh failures. A denied
  // request must stop showing cached content even if a previous read succeeded.
  const failed = queries.find(
    ({ error, isLoadingError }) =>
      isLoadingError || (error instanceof ApiError && error.status >= 400 && error.status < 500),
  );
  const refresh = queries.find((query) => query.isRefetchError);
  const warning = refresh && !failed && (
    <QueryError
      title="Failed to refresh"
      error={refresh.error}
      onRetry={() => void refresh.refetch()}
    />
  );
  const missing =
    (location.reuse && !reuse) ||
    (location.set && !set) ||
    (location.chat && !chat) ||
    (location.assistant && !assistant && !chat) ||
    (location.edit && !set?.manager);
  if (set?.manager && location.edit && !pending && !missing && !failed) {
    return (
      <Editor
        set={set}
        key={[set.id, assistant?.id, reuse?.id].join("-")}
        reuse={reuse}
        warning={warning}
        assistant={assistant}
        models={workspace.models}
        resources={resources}
        onSave={(id) => go({ set: set.id, assistant: id }, true, true)}
        close={() => go({ set: set.id, assistant: assistant?.id }, true)}
      />
    );
  }
  return (
    <div className="flex h-full min-h-0 flex-col">
      <DocumentTitle title={chat?.title || assistant?.name || set?.name || "Chat"} />
      <Topbar>
        <ChatToolbar />
      </Topbar>
      {warning}
      {pending ? (
        <output
          aria-label="Loading conversation"
          className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-3 px-5 py-7"
        >
          {location.chat ? (
            <>
              <Skeleton className="mb-4 h-10 w-2/5 self-end rounded-xl" />
              <Skeleton className="h-5 w-5/6" />
              <Skeleton className="h-5 w-3/5" />
            </>
          ) : (
            <>
              <Skeleton className="size-11 rounded-xl" />
              <Skeleton className="my-2 h-7 w-2/5" />
              <Skeleton className="h-5 w-2/3" />
            </>
          )}
          <Skeleton className="mt-auto h-14 w-full rounded-2xl" />
        </output>
      ) : failed || missing ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>Unavailable</EmptyTitle>
            <EmptyDescription>
              {failed?.error?.message ??
                "This item may have moved or your access may have changed."}
            </EmptyDescription>
          </EmptyHeader>
          <Button variant="outline" onClick={() => go({})}>
            Back to Chat
          </Button>
        </Empty>
      ) : set && (assistant || chat) ? (
        <Thread
          key={[set.id, thread.key, assistant?.id, revision].join("-")}
          set={set}
          target={location.turn}
          drafts={drafts}
          assistant={assistant}
          chat={chat}
          model={model}
          onOpen={(id) => {
            setThread({ ...thread, opening: id });
            return navigate({ search: { set: set.id, chat: id } });
          }}
          fresh={fresh}
        />
      ) : (
        <Empty>
          <EmptyHeader>
            <EmptyMedia variant="icon">{set ? <Bot /> : <Layers />}</EmptyMedia>
            <EmptyTitle>
              {set
                ? set.manager
                  ? "Add your first assistant"
                  : "No assistants yet"
                : workspace.can_create
                  ? "Create your first set"
                  : "No sets yet"}
            </EmptyTitle>
            <EmptyDescription>
              {set
                ? set.manager
                  ? "Choose how it responds and which resources it can use."
                  : "A manager can add an assistant to this set."
                : workspace.can_create
                  ? "A set brings people, resources and assistants together."
                  : "Ask a manager to add your account to a set."}
            </EmptyDescription>
          </EmptyHeader>
          {set?.manager ? (
            <Button onClick={() => setPanel({ action: "new-assistant", setId })}>
              <Plus />
              Add Assistant
            </Button>
          ) : !set && workspace.can_create ? (
            <Button onClick={() => setPanel("new-set")}>
              <Plus />
              Create Set
            </Button>
          ) : null}
        </Empty>
      )}
    </div>
  );
}
