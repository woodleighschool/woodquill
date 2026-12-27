import { useBreadcrumbs } from "@components/layout/app-breadcrumbs";
import { runtime } from "@lib/runtime";

export function DocumentTitle({ title }: { title: string }) {
  return <title>{`${title} | ${runtime.name}`}</title>;
}

export function RouteTitle() {
  const title = useBreadcrumbs().at(-1)?.label;
  return title ? <DocumentTitle title={title} /> : null;
}
