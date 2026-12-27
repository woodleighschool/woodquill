import { createFileRoute, redirect } from "@tanstack/react-router";

export const Route = createFileRoute("/_authenticated/admin")({
  beforeLoad: ({ context }) => {
    if (!context.currentUser.admin) throw redirect({ to: "/chat" });
  },
  staticData: { breadcrumb: "Administration" },
});
