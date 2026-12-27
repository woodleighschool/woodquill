import { getRouteApi } from "@tanstack/react-router";
import { ArrowLeft, Check, Flag, RotateCcw } from "lucide-react";
import { useEffect, useRef } from "react";

import { AsyncButton } from "@components/async-button";
import { Busy } from "@components/common";
import { PageHeader, PageShell } from "@components/layout/page-layout";
import { Link } from "@components/link";
import { QueryError } from "@components/query-error";
import { Button } from "@components/ui/button";
import { Empty, EmptyHeader, EmptyTitle } from "@components/ui/empty";
import { useConversation, useReview } from "@features/admin/queries";
import type { Match } from "@lib/api";
import { cn, formatDateTime, modelName } from "@lib/utils";

const routeApi = getRouteApi("/_authenticated/admin/messages/$chatId");

export function ConversationPage() {
  const { chatId } = routeApi.useParams();
  const { turn } = routeApi.useSearch();
  const { messages, results } = useConversation(chatId);
  const latest = messages[0];
  const oldest = messages.at(-1)?.seq;
  const scrolledTo = useRef<number | undefined>(undefined);
  const { hasNextPage, isFetching, fetchNextPage, isError } = results;
  useEffect(() => {
    if (!turn || !oldest || isError || scrolledTo.current === turn) return;
    if (turn < oldest && hasNextPage) {
      if (!isFetching) void fetchNextPage();
      return;
    }
    const target = document.getElementById("turn-" + turn);
    if (target) {
      target.scrollIntoView({ block: "nearest" });
      scrolledTo.current = turn;
    }
  }, [turn, oldest, hasNextPage, isFetching, isError, fetchNextPage]);
  return (
    <PageShell className="max-w-4xl">
      <Button
        className="-ml-2 self-start"
        variant="ghost"
        size="sm"
        nativeButton={false}
        render={<Link to="/admin/messages" />}
      >
        <ArrowLeft />
        Message Review
      </Button>
      {results.error ? (
        <QueryError error={results.error} onRetry={() => void results.refetch()} />
      ) : results.isPending ? (
        <Busy />
      ) : !latest ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>Conversation unavailable</EmptyTitle>
          </EmptyHeader>
        </Empty>
      ) : (
        <>
          <PageHeader
            title={latest.name}
            description={[latest.set_name, latest.assistant, modelName(latest.model)].join(" · ")}
          />
          {results.hasNextPage && (
            <AsyncButton
              variant="outline"
              className="self-center"
              onClick={() => void results.fetchNextPage()}
              isPending={results.isFetchingNextPage}
            >
              Load Earlier Exchanges
            </AsyncButton>
          )}
          <div className="divide-y">
            {messages.toReversed().map((message) => (
              <article
                key={message.seq}
                id={"turn-" + message.seq}
                className={cn(
                  "grid scroll-mt-4 gap-4 py-5 text-sm/6 wrap-anywhere",
                  turn === message.seq &&
                    messages.length > 1 &&
                    "border-l-2 border-foreground pl-4",
                )}
              >
                <div className="flex flex-wrap items-center gap-2">
                  <time className="text-xs text-muted-foreground" dateTime={message.started_at}>
                    {formatDateTime(message.started_at)}
                  </time>
                  {message.review_reason && <ReviewAction message={message} />}
                </div>
                <p className="justify-self-end rounded-2xl bg-muted px-4 py-2.5 whitespace-pre-wrap">
                  {message.prompt}
                </p>
                <p className="whitespace-pre-wrap">
                  {message.reply ||
                    (message.status === "complete" ? "Generated image" : message.status)}
                </p>
              </article>
            ))}
          </div>
        </>
      )}
    </PageShell>
  );
}

function ReviewAction({ message }: { message: Match }) {
  const review = useReview();
  const reviewed = !!message.reviewed_at;
  return (
    <>
      <span className="inline-flex items-center gap-1.5 text-xs font-medium">
        <Flag className="size-3.5" />
        {message.review_reason}
      </span>
      {message.reviewed_at && (
        <span className="text-xs text-muted-foreground" title={formatDateTime(message.reviewed_at)}>
          Reviewed by {message.reviewed_by}
        </span>
      )}
      <AsyncButton
        size="sm"
        className="ml-auto"
        variant="outline"
        icon={reviewed ? <RotateCcw /> : <Check />}
        isPending={review.isPending}
        onClick={() => review.mutate({ seq: message.seq, reviewed: !reviewed })}
      >
        {reviewed ? "Reopen" : "Mark Reviewed"}
      </AsyncButton>
    </>
  );
}
