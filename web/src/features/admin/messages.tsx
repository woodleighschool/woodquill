import { Outlet, useMatch } from "@tanstack/react-router";
import { Check, Flag, MessagesSquare } from "lucide-react";
import { useLayoutEffect, useMemo, useRef, useState, useCallback } from "react";

import { DataTable } from "@components/data-table/data-table";
import { DataTableEmpty } from "@components/data-table/data-table-empty";
import { DataTableSearchInput } from "@components/data-table/data-table-search-input";
import { DataTableSkeleton } from "@components/data-table/data-table-skeleton";
import type { DataTableColumnDef } from "@components/data-table/types";
import { useDataTable } from "@components/data-table/use-data-table";
import { useDataTableSearch } from "@components/data-table/use-data-table-search";
import { FacetedFilter } from "@components/faceted-filter";
import { PageHeader, PageShell } from "@components/layout/page-layout";
import { Link } from "@components/link";
import { QueryError } from "@components/query-error";
import { RelativeTime } from "@components/relative-time";
import { Button } from "@components/ui/button";
import { HoverCard, HoverCardContent, HoverCardTrigger } from "@components/ui/hover-card";
import { useMessageFilters, useMessages } from "@features/admin/queries";
import { Excerpt } from "@features/chat/excerpt";
import type { Match, MessageFilter } from "@lib/api";
import { DEFAULT_PAGE_SIZE } from "@lib/pagination";

interface ReviewSearch {
  page: number;
  per_page: number;
  q?: string;
  sort?: string;
  sets?: string[];
  assistants?: string[];
  needsReview?: boolean;
}

export function MessagesPage() {
  const conversation = useMatch({
    from: "/_authenticated/admin/messages/$chatId",
    shouldThrow: false,
  });
  // Preserve review state when opening a conversation without putting
  // searches into URLs, browser history or request logs.
  const [search, update] = useState<ReviewSearch>({ page: 1, per_page: DEFAULT_PAGE_SIZE });
  const shell = useRef<HTMLDivElement>(null);
  const lastTurn = useRef<number | undefined>(undefined);
  useLayoutEffect(() => {
    if (conversation) lastTurn.current = conversation.search.turn;
  }, [conversation]);
  const restorePosition = useCallback(() => {
    if (lastTurn.current === undefined) return;
    document.getElementById("message-" + lastTurn.current)?.scrollIntoView({ block: "center" });
    lastTurn.current = undefined;
  }, []);
  if (conversation) return <Outlet />;
  return (
    <PageShell ref={shell}>
      <PageHeader title="Message Review" icon={<MessagesSquare />} />
      <MessageList
        search={search}
        update={(next) => {
          shell.current?.scrollIntoView({ block: "start" });
          update(next);
        }}
        restorePosition={restorePosition}
      />
    </PageShell>
  );
}

function MessageList({
  search,
  update,
  restorePosition,
}: {
  restorePosition: () => void;
  search: ReviewSearch;
  update: (updater: (previous: ReviewSearch) => ReviewSearch) => void;
}) {
  const tableSearch = useDataTableSearch({
    search,
    onSearchChange: update,
    scopeKeys: ["sets", "assistants", "needsReview"],
  });
  const filters = useMessageFilters();
  const results = useMessages({
    query: tableSearch.q,
    needs_review: search.needsReview,
    set_ids: search.sets?.map(Number),
    assistants: search.assistants,
    page: tableSearch.page,
    per_page: tableSearch.per_page,
    sort: tableSearch.sort,
  });
  const columns = useMemo(() => messageColumns(tableSearch.q), [tableSearch.q]);
  const items = useMemo(() => results.data?.items ?? [], [results.data?.items]);
  useLayoutEffect(() => {
    if (results.data) restorePosition();
  }, [restorePosition, results.data]);
  const total = results.data?.count ?? 0;
  const table = useDataTable({
    tableState: tableSearch,
    columns,
    data: items,
    rowCount: total,
    pageCount: results.data ? Math.ceil(total / tableSearch.per_page) : -1,
    initialState: { pagination: { pageIndex: 0, pageSize: DEFAULT_PAGE_SIZE } },
    getRowId: (row) => String(row.seq),
  });
  function filter(values: Partial<ReviewSearch>) {
    update((previous) => ({ ...previous, ...values, page: 1 }));
  }
  if (results.isPending) return <DataTableSkeleton columnCount={columns.length} filterCount={3} />;
  return (
    <>
      <QueryError error={filters.error} onRetry={() => void filters.refetch()} />
      <QueryError error={results.error} onRetry={() => void results.refetch()} />
      <DataTable
        table={table}
        pageSizeOptions={[25, 50, 100]}
        pending={results.isPlaceholderData}
        empty={
          !results.error && (
            <DataTableEmpty
              icon={<MessagesSquare />}
              title="No messages"
              description="New conversations will appear here."
              filtered={tableSearch.isFiltered}
            />
          )
        }
      >
        <DataTableSearchInput
          aria-label="Search messages"
          type="search"
          maxLength={200}
          placeholder="Search messages, people or sets…"
          value={tableSearch.q ?? ""}
          onValueChange={tableSearch.onQueryChange}
          loading={results.isPlaceholderData}
        />
        <MessageFilters filters={filters.data ?? []} search={search} filter={filter} />
        <Button
          size="sm"
          className="h-8"
          variant={search.needsReview ? "default" : "outline"}
          aria-pressed={!!search.needsReview}
          onClick={() => filter({ needsReview: search.needsReview ? undefined : true })}
        >
          <Flag />
          Needs Review
        </Button>
      </DataTable>
    </>
  );
}

function MessageFilters({
  filters,
  search,
  filter,
}: {
  filters: MessageFilter[];
  search: ReviewSearch;
  filter: (values: Partial<ReviewSearch>) => void;
}) {
  const sets = new Map(filters.map((f) => [String(f.set_id), f.set_name]));
  function available(selected?: string[]) {
    return new Set(
      filters
        .filter((f) => !selected?.length || selected.includes(String(f.set_id)))
        .map((f) => f.assistant),
    );
  }
  const assistants = Array.from(available(search.sets)).toSorted((a, b) => a.localeCompare(b));
  return (
    <div className="contents **:data-[slot=badge]:block **:data-[slot=badge]:min-w-0 **:data-[slot=badge]:shrink **:data-[slot=badge]:truncate **:data-[slot=button-group]:max-w-full **:data-[slot=combobox-trigger]:min-w-0 **:data-[slot=combobox-trigger]:shrink">
      <FacetedFilter
        title="Set"
        options={Array.from(sets, ([value, label]) => ({ value, label }))}
        value={search.sets}
        multiple
        onValueChange={(values) => {
          const choices = available(values);
          const retained = search.assistants?.filter((a) => choices.has(a));
          filter({
            sets: values.length ? values : undefined,
            assistants: retained?.length ? retained : undefined,
          });
        }}
      />
      <FacetedFilter
        title="Assistant"
        options={assistants.map((value) => ({ value, label: value }))}
        value={search.assistants}
        multiple
        onValueChange={(values) => filter({ assistants: values.length ? values : undefined })}
      />
    </div>
  );
}

function messageColumns(query?: string): DataTableColumnDef<Match>[] {
  return [
    {
      id: "message",
      header: "Message",
      enableSorting: false,
      size: 210,
      minSize: 150,
      cell: ({ row }) => <MessageCell message={row.original} query={query} />,
    },
    { id: "name", accessorKey: "name", header: "Person", size: 112, minSize: 92, maxSize: 220 },
    {
      id: "set_name",
      accessorKey: "set_name",
      header: "Set",
      size: 132,
      minSize: 96,
      maxSize: 280,
    },
    {
      id: "assistant",
      accessorKey: "assistant",
      header: "Assistant",
      size: 128,
      minSize: 100,
      maxSize: 260,
    },
    {
      id: "started_at",
      header: "Sent",
      accessorKey: "started_at",
      size: 132,
      minSize: 110,
      maxSize: 174,
      sortDescFirst: true,
      cell: ({ row }) => <RelativeTime value={row.original.started_at} />,
    },
  ];
}

function MessageCell({ message, query }: { message: Match; query?: string }) {
  const reply =
    message.reply || (message.status === "complete" ? "Generated image" : message.status);
  const term = query?.trim().toLowerCase();
  const replyMatch =
    term && !message.prompt.toLowerCase().includes(term) && reply.toLowerCase().includes(term);
  const status = message.reviewed_at ? "Reviewed" : message.review_reason;
  return (
    <HoverCard>
      <HoverCardTrigger
        render={
          <Link
            id={"message-" + message.seq}
            to="/admin/messages/$chatId"
            params={{ chatId: message.chat_id }}
            search={{ turn: message.seq }}
            className="flex min-w-0 items-center gap-1.5 rounded-sm py-1.5 font-medium outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
          />
        }
      >
        {status &&
          (message.reviewed_at ? (
            <Check aria-label={status} className="size-3.5 shrink-0" />
          ) : (
            <Flag aria-label={status} className="size-3.5 shrink-0" />
          ))}
        <span className="truncate">
          <Excerpt
            text={replyMatch || !message.prompt ? reply : message.prompt}
            query={query}
            compact
          />
        </span>
      </HoverCardTrigger>
      <HoverCardContent
        sideOffset={8}
        className="grid max-h-[min(45dvh,26rem)] w-[min(28rem,calc(100vw-2rem))] gap-3 overflow-y-auto overscroll-contain p-4 leading-relaxed wrap-anywhere whitespace-pre-wrap"
      >
        {status && <p className="text-xs font-medium">{status}</p>}
        <div>
          <p className="mb-1 text-xs font-medium text-muted-foreground">
            {message.name} · {message.set_name}
          </p>
          <p>
            <Excerpt text={message.prompt} query={query} />
          </p>
        </div>
        <div className="border-t pt-3">
          <p className="mb-1 text-xs font-medium text-muted-foreground">{message.assistant}</p>
          <p>
            <Excerpt text={reply} query={query} />
          </p>
        </div>
      </HoverCardContent>
    </HoverCard>
  );
}
