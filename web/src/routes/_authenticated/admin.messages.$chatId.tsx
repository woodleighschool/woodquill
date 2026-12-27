import { createFileRoute } from "@tanstack/react-router";

import { ConversationPage } from "@features/admin/conversation";
import { z } from "@lib/zod";

export const Route = createFileRoute("/_authenticated/admin/messages/$chatId")({
  staticData: { breadcrumb: "Conversation" },
  validateSearch: z.object({ turn: z.number().int().positive().optional() }),
  component: ConversationPage,
});
