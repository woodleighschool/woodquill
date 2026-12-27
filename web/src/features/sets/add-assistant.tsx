import { useQuery } from "@tanstack/react-query";
import { Bot, Plus } from "lucide-react";
import { useEffect } from "react";

import { QueryError } from "@components/query-error";
import { Button } from "@components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@components/ui/dialog";
import { reusableQuery } from "@features/sets/queries";
import { useOverlay } from "@hooks/use-overlay";
import { type Set } from "@lib/api";

export function AddAssistant({
  set,
  edit,
  close,
}: {
  set: Set;
  edit: (id?: number) => void;
  close: () => void;
}) {
  const available = useQuery(reusableQuery(set.id));
  const dialog = useOverlay(close);
  const create = available.isSuccess && !available.isFetching && available.data.length === 0;
  useEffect(() => {
    if (create) edit();
  }, [create, edit]);

  if (create || available.isLoading) return null;
  return (
    <Dialog {...dialog}>
      <DialogContent className="max-h-[90dvh] gap-5 overflow-y-auto p-6 sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Add Assistant</DialogTitle>
          <DialogDescription className="wrap-anywhere">{set.name}</DialogDescription>
        </DialogHeader>
        <Button size="lg" onClick={() => edit()}>
          <Plus />
          Create
        </Button>
        {available.error ? (
          <QueryError error={available.error} onRetry={() => void available.refetch()} />
        ) : available.data?.length ? (
          <div className="grid min-w-0 gap-4 border-t pt-4">
            <div className="grid gap-1">
              <h3 className="font-medium">Reuse an Assistant</h3>
              <p className="text-sm/relaxed text-muted-foreground">
                Share the instructions with this set. No sources are selected until you add them
                here.
              </p>
            </div>

            {available.data.map((a) => (
              <div className="flex min-w-0 items-center gap-3" key={a.id}>
                <Bot className="size-4 shrink-0 text-muted-foreground" />
                <div className="min-w-0 flex-1">
                  <div className="truncate font-medium">{a.name}</div>
                  <div className="truncate text-xs text-muted-foreground">{a.description}</div>
                </div>
                <Button variant="outline" size="sm" onClick={() => edit(a.id)}>
                  Reuse
                </Button>
              </div>
            ))}
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
