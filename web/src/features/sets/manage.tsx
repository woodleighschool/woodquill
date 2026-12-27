import { ArrowLeft, Check, ChevronDown, Pencil, Plus, Users } from "lucide-react";
import { useMemo, useRef, useState } from "react";

import { ConfirmDialog } from "@components/confirm-dialog";
import { DataTable } from "@components/data-table/data-table";
import { DataTableEmpty } from "@components/data-table/data-table-empty";
import { DataTableSearchInput } from "@components/data-table/data-table-search-input";
import { DataTableSkeleton } from "@components/data-table/data-table-skeleton";
import type { DataTableCellContext, DataTableColumnDef } from "@components/data-table/types";
import { useDataTable } from "@components/data-table/use-data-table";
import { useDataTableSearch } from "@components/data-table/use-data-table-search";
import { QueryError } from "@components/query-error";
import { Button } from "@components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@components/ui/dropdown-menu";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@components/ui/sheet";
import { Spinner } from "@components/ui/spinner";
import { useChangeMembership, usePeople } from "@features/sets/queries";
import { SetDialog, SetIcon } from "@features/sets/set-icon";
import { useOverlay } from "@hooks/use-overlay";
import type { Membership, Person, Set } from "@lib/api";
import { DEFAULT_PAGE_SIZE } from "@lib/pagination";

interface MemberRow {
  person: Person;
  self: boolean;
  available: boolean;
  busy: boolean;
  pending: boolean;
  change: (person: Person, role: Membership | null) => void;
}

function RoleCell({ row }: DataTableCellContext<MemberRow>) {
  const { person, available, busy, pending, change } = row.original;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant={available ? "outline" : "ghost"}
            size="sm"
            disabled={busy}
            aria-label={(available ? "Add " : "Access for ") + person.name}
          />
        }
      >
        {pending && <Spinner />}
        {available ? "Add" : person.manager ? "Manager" : "Member"}
        <ChevronDown />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-40">
        <DropdownMenuItem onClick={() => change(person, { manager: false })}>
          Member{!available && !person.manager && <Check className="ml-auto" />}
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => change(person, { manager: true })}>
          Manager{person.manager && <Check className="ml-auto" />}
        </DropdownMenuItem>
        {!available && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="destructive" onClick={() => change(person, null)}>
              Remove
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

const memberColumns: DataTableColumnDef<MemberRow>[] = [
  {
    id: "name",
    accessorFn: (row) => row.person.name,
    header: "Name",
    size: 150,
    cell: ({ row }) => (
      <>
        <span className="font-medium">{row.original.person.name}</span>
        <span className="ml-2 text-muted-foreground">
          {row.original.self ? "(you)" : "#" + row.original.person.id}
        </span>
      </>
    ),
  },
  {
    id: "manager",
    header: "Role",
    accessorFn: (row) => row.person.manager,
    size: 136,
    minSize: 136,
    maxSize: 136,
    enableResizing: false,
    cell: RoleCell,
  },
];
const availableColumns: DataTableColumnDef<MemberRow>[] = [
  memberColumns[0],
  { ...memberColumns[1], enableSorting: false },
];

interface MembersProps {
  set: Set;
  userId: number;
  leave: (removed: boolean) => void;
}

export function ManageSet({ set, userId, close, leave }: MembersProps & { close: () => void }) {
  const sheet = useOverlay(close);
  const [editing, setEditing] = useState(false);
  const [adding, setAdding] = useState(false);
  return (
    <Sheet {...sheet}>
      <SheetContent className="w-full! gap-0 sm:max-w-2xl!">
        <SheetHeader className="flex-row items-center gap-2 border-b px-5 py-3 pr-14">
          <SetIcon icon={set.icon} className="size-5" />
          <SheetTitle className="min-w-0 flex-1 truncate" title={set.name}>
            {set.name}
          </SheetTitle>
          <Button variant="ghost" size="sm" onClick={() => setEditing(true)}>
            <Pencil />
            Edit
          </Button>
        </SheetHeader>
        <MemberList
          key={adding ? "add" : "members"}
          set={set}
          userId={userId}
          available={adding}
          onSwitch={() => setAdding(!adding)}
          leave={(removed) => {
            close();
            leave(removed);
          }}
        />
        {editing && <SetDialog set={set} close={() => setEditing(false)} />}
      </SheetContent>
    </Sheet>
  );
}

interface PeopleSearch {
  q?: string;
  page: number;
  per_page: number;
  sort?: string;
}

function MemberList({
  set,
  userId,
  available,
  onSwitch,
  leave,
}: MembersProps & { available: boolean; onSwitch: () => void }) {
  const scroller = useRef<HTMLDivElement>(null);
  const [search, update] = useState<PeopleSearch>({ page: 1, per_page: DEFAULT_PAGE_SIZE });
  const [confirm, setConfirm] = useState<{ person: Person; role: Membership | null }>();
  const tableSearch = useDataTableSearch({
    search,
    onSearchChange: (updater) => {
      scroller.current?.scrollTo({ top: 0 });
      update(updater);
    },
  });
  const people = usePeople(set.id, { ...search, available });
  const { mutate, isPending, variables, error, reset } = useChangeMembership(set.id, userId, leave);
  const rows = useMemo<MemberRow[]>(() => {
    function change(person: Person, role: Membership | null) {
      if (!available && role?.manager === person.manager) return;
      if (!role || (person.id === userId && !role.manager)) {
        reset();
        setConfirm({ person, role });
      } else {
        mutate({ id: person.id, role }, { onError: () => scroller.current?.scrollTo({ top: 0 }) });
      }
    }
    return (
      people.data?.items.map((person) => ({
        person,
        self: person.id === userId,
        available,
        busy: isPending || people.isPlaceholderData,
        pending: isPending && variables?.id === person.id,
        change,
      })) ?? []
    );
  }, [
    available,
    isPending,
    mutate,
    people.data,
    people.isPlaceholderData,
    reset,
    scroller,
    userId,
    variables,
  ]);
  const total = people.data?.count ?? 0;
  const columns = available ? availableColumns : memberColumns;
  const table = useDataTable({
    tableState: tableSearch,
    data: rows,
    columns,
    rowCount: total,
    pageCount: people.data ? Math.ceil(total / tableSearch.per_page) : -1,
    initialState: { pagination: { pageIndex: 0, pageSize: DEFAULT_PAGE_SIZE } },
    getRowId: (row) => String(row.person.id),
  });
  const self = confirm?.person.id === userId;
  return (
    <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-4 sm:p-5">
      <div className="mb-3 flex items-center gap-2">
        {available && (
          <Button variant="ghost" size="icon-sm" aria-label="Back to Members" onClick={onSwitch}>
            <ArrowLeft />
          </Button>
        )}
        <h2 className="flex-1 text-base font-medium">{available ? "Add Members" : "Members"}</h2>
        {!available && (
          <Button size="sm" onClick={onSwitch}>
            <Plus />
            Add
          </Button>
        )}
      </div>
      <QueryError error={people.error} onRetry={() => void people.refetch()} />
      {!confirm && <QueryError title="Could not update access" error={error} />}
      {people.isPending ? (
        <DataTableSkeleton columnCount={columns.length} filterCount={1} />
      ) : (
        <DataTable
          table={table}
          pending={people.isPlaceholderData}
          empty={
            !people.error && (
              <DataTableEmpty
                icon={<Users />}
                title={available ? "Everyone has access" : "No members"}
                description={
                  available
                    ? "There are no more accounts to add."
                    : "Add a member to share this set."
                }
                filtered={tableSearch.isFiltered}
              />
            )
          }
        >
          <DataTableSearchInput
            type="search"
            aria-label={available ? "Search accounts" : "Search members"}
            placeholder={available ? "Search accounts…" : "Search members…"}
            value={tableSearch.q ?? ""}
            onValueChange={tableSearch.onQueryChange}
            loading={people.isPlaceholderData}
          />
        </DataTable>
      )}
      <ConfirmDialog
        open={!!confirm}
        title={confirm?.role ? "Give Up Manager Access?" : self ? "Leave Set?" : "Remove Member?"}
        description={
          <>
            {confirm?.role
              ? "You will keep your chats but lose the ability to manage members, assistants and resources."
              : self
                ? `You will lose access to ${set.name} and its chats.`
                : `${confirm?.person.name} will lose access to ${set.name} and its chats.`}
            {error && (
              <span role="alert" className="mt-2 block text-destructive first-letter:uppercase">
                {error.message}
              </span>
            )}
          </>
        }
        confirmLabel={confirm?.role ? "Change Role" : self ? "Leave" : "Remove"}
        variant="destructive"
        pending={isPending}
        onOpenChange={(open) => {
          if (!open) {
            reset();
            setConfirm(undefined);
          }
        }}
        onConfirm={() => {
          if (confirm)
            mutate(
              { id: confirm.person.id, role: confirm.role },
              {
                onSuccess: () => setConfirm(undefined),
              },
            );
        }}
      />
    </div>
  );
}
