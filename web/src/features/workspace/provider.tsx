import type { ReactNode } from "react";

import { ConfirmDialog } from "@components/confirm-dialog";
import { NameDialog } from "@components/name-dialog";
import { useDeleteChat, useRenameChat } from "@features/chat/queries";
import { ChatSearch } from "@features/chat/search";
import { AddAssistant } from "@features/sets/add-assistant";
import { ManageSet } from "@features/sets/manage";
import { Resources } from "@features/sets/resources";
import { SetDialog } from "@features/sets/set-icon";
import { useWorkspaceState, WorkspaceContext } from "@features/workspace/state";

export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const state = useWorkspaceState();
  const { user, panel, location, set, workspace, sources, close, go, fresh } = state;
  const target =
    typeof panel === "object" && "setId" in panel
      ? workspace.sets.find((s) => s.id === panel.setId && s.manager)
      : undefined;
  const rename = useRenameChat();
  const remove = useDeleteChat();
  const chatAction = typeof panel === "object" && "chat" in panel ? panel : undefined;
  const deleting = chatAction?.action === "delete" ? chatAction.chat : undefined;
  return (
    <WorkspaceContext value={state}>
      {children}
      {panel === "search" && <ChatSearch />}
      <ConfirmDialog
        open={panel === "discard-draft"}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title="Discard This Draft?"
        description="Start a new chat without the unsent message."
        confirmLabel="Discard"
        variant="destructive"
        onConfirm={() => {
          state.drafts.discard();
          go({ set: state.setId, assistant: state.assistant?.id });
        }}
      />
      <ConfirmDialog
        open={!!state.discard}
        onOpenChange={(open) => {
          if (!open) state.setDiscard(undefined);
        }}
        title={state.discard?.replace ? "Replace the Other Draft?" : "Switch without Attachments?"}
        confirmLabel="Switch"
        description={
          <>
            {state.discard?.replace
              ? "The text you wrote will replace the draft for that assistant."
              : "Only draft text can move to the new chat."}
            {state.discard?.files && " Unsent attachments will be removed."}
          </>
        }
        onConfirm={() => {
          if (state.discard) state.switchAssistant(state.discard.target, true);
        }}
      />
      {panel === "new-set" && <SetDialog close={close} onCreated={(id) => go({ set: id })} />}
      {set && panel === "sources" && (
        <Resources set={set} resources={sources} close={close} sources />
      )}
      {typeof panel === "object" && target && panel.action === "new-assistant" && (
        <AddAssistant
          set={target}
          edit={(id) => go({ set: target.id, edit: true, reuse: id })}
          close={close}
        />
      )}
      {typeof panel === "object" && target && panel.action === "manage" && (
        <ManageSet
          set={target}
          userId={user.id}
          close={close}
          leave={(removed) => {
            if (target.id !== set?.id) return;
            if (removed) go({}, true, true);
            else if (location.edit) go({ set: target.id }, true, true);
          }}
        />
      )}
      {typeof panel === "object" && target && panel.action === "resources" && (
        <Resources set={target} close={close} />
      )}
      {chatAction?.action === "rename" && (
        <NameDialog
          title="Rename Chat"
          label="Title"
          initial={chatAction.chat.title}
          maxLength={120}
          action="Save"
          close={close}
          onSave={(title) => rename.mutateAsync({ id: chatAction.chat.id, title })}
        />
      )}
      <ConfirmDialog
        open={!!deleting}
        title="Delete Chat?"
        description={deleting && `This permanently deletes “${deleting.title}” and its messages.`}
        confirmLabel="Delete"
        variant="destructive"
        pending={remove.isPending}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        onConfirm={() => {
          if (!deleting) return;
          remove.mutate(deleting.id, {
            onSuccess: () => {
              state.drafts.remove(deleting.id);
              if (location.chat === deleting.id) fresh();
              else close();
            },
          });
        }}
      />
    </WorkspaceContext>
  );
}
