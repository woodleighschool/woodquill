import { createFileRoute } from "@tanstack/react-router";

import { MessagesPage } from "@features/admin/messages";

export const Route = createFileRoute("/_authenticated/admin/messages")({
  staticData: { breadcrumb: "Message Review" },
  component: MessagesPage,
});
