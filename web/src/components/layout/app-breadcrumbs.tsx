import { useMatches } from "@tanstack/react-router";
import { Fragment } from "react";

import { Link } from "@components/link";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@components/ui/breadcrumb";
import { cn } from "@lib/utils";

declare module "@tanstack/react-router" {
  interface StaticDataRouteOption {
    breadcrumb?: string;
  }
}

export function useBreadcrumbs() {
  return useMatches({
    select: (matches) => {
      const crumbs: { key: string; to: string; label: string }[] = [];
      for (const match of matches) {
        const label = match.staticData.breadcrumb;
        const crumb = { key: match.id, to: match.pathname };
        // The not-found page stands in for a missing route and its children.
        if (match.status === "notFound") {
          crumbs.push({ ...crumb, label: "Page Not Found" });
          break;
        }
        if (label) crumbs.push({ ...crumb, label });
      }
      return crumbs;
    },
  });
}

export function AppBreadcrumbs({ className }: { className?: string }) {
  const crumbs = useBreadcrumbs();

  if (crumbs.length === 0) return null;

  return (
    <Breadcrumb className={cn("min-w-0", className)}>
      <BreadcrumbList>
        {crumbs.map((crumb, i) => {
          const isLast = i === crumbs.length - 1;
          return (
            <Fragment key={crumb.key}>
              <BreadcrumbItem>
                {isLast || !crumb.to ? (
                  <BreadcrumbPage>{crumb.label}</BreadcrumbPage>
                ) : (
                  <BreadcrumbLink render={<Link to={crumb.to} />}>{crumb.label}</BreadcrumbLink>
                )}
              </BreadcrumbItem>
              {!isLast ? <BreadcrumbSeparator /> : null}
            </Fragment>
          );
        })}
      </BreadcrumbList>
    </Breadcrumb>
  );
}
