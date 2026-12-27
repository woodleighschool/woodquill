import { AlertCircle } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@components/ui/alert";
import { Button } from "@components/ui/button";
import { Spinner } from "@components/ui/spinner";
import { Tooltip, TooltipContent, TooltipTrigger } from "@components/ui/tooltip";

export function Busy() {
  return (
    <output className="grid size-full min-h-24 place-items-center text-muted-foreground">
      <Spinner className="size-5" />
      <span className="sr-only">Loading</span>
    </output>
  );
}

export function Failure({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  return (
    <Alert variant="destructive" className="wrap-anywhere">
      <AlertCircle />
      <AlertTitle>Something went wrong</AlertTitle>
      <AlertDescription>
        {error instanceof Error ? error.message : "Try again."}
        {onRetry && (
          <Button size="sm" variant="outline" onClick={onRetry}>
            Retry
          </Button>
        )}
      </AlertDescription>
    </Alert>
  );
}

export function Tip({ label, children }: { label: string; children: React.ReactElement }) {
  return (
    <Tooltip>
      <TooltipTrigger render={children} />
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}
