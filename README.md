# woodquill 🪶

[![CI](https://github.com/woodleighschool/woodquill/actions/workflows/ci.yaml/badge.svg?branch=main)](https://github.com/woodleighschool/woodquill/actions/workflows/ci.yaml)
[![Go](https://img.shields.io/github/go-mod/go-version/woodleighschool/woodquill?logo=go)](https://github.com/woodleighschool/woodquill/blob/main/go.mod)
[![License](https://img.shields.io/github/license/woodleighschool/woodquill)](https://github.com/woodleighschool/woodquill/blob/main/LICENSE)

Chat with assistants that use shared resources.

## 🌱 What's inside

- Sets with members, managers, resources and assistants
- Reusable instructions with a separate model and resource selection in each set
- Streaming chat, file attachments and private previews
- Personal chat search and administrator message review

## 🚀 Usage

### Docker Compose

Copy the example environment, then configure OpenAI, Anthropic or a local model in `.env`.

```bash
cp .env.example .env
```

Use Compose for local testing. Start the app and create the first administrator. The command prompts for a password.

```bash
docker compose up -d --build
docker compose exec woodquill /woodquill user create \
  --email you@example.com \
  --name "Your Name" \
  --role admin
```

Open [Woodquill](http://127.0.0.1:8277). Create other accounts without `--role admin`.

For OIDC, set the issuer URL, client ID and client secret. Register `/api/auth/sso/callback` on the same origin. Use `--subject` in place of `--email` to admit an account by issuer and subject.

### Sets and assistants

Create a set and add a file, note or link under **Resources**. Add an assistant, select its resources and try a question in **Preview**.

Start a new assistant with **Draft from a Brief** or write the instructions yourself. An optional opening message can introduce an activity or ask the first question. Opening an assistant makes no model request. The chat appears in **Recents** once you reply.

Select the assistant name above the chat to search across your sets and take an unsent question to a new chat. Opening a different chat from the sidebar leaves a follow-up in its original chat. Draft text stays in the browser tab until sent or signed out. Attachments aren't saved with drafts.

Use **Search Chats** (Cmd+K or Ctrl+K) to find a message, title, assistant or set in your chats. Pin a chat from its menu or group **Recents** by assistant. Drag the sidebar edge to resize it or double-click to reset. Width, grouping and expanded sections are saved in this browser for your account.

Administrators and managers can create sets. Set names are unique across the instance, ignoring case and surrounding spaces. Search the Lucide library or paste an emoji to choose a set icon. Under **Manage Set**, select **Add** and search for an account. Choose **Member** to allow chat or **Manager** to allow editing the set and managing access.

## ⚙️ Configuration

See [.env.example](.env.example) for the server settings. Air and Compose load `.env`. The binary reads its environment and applies migrations on startup. Use PostgreSQL 18 or later with UTF-8 encoding.

- `WOODQUILL_INSTRUCTIONS` applies to new chats across all sets. Keep it suitable for everyone. Account names and roles stay out of the prompt.
- Set `OPENAI_API_KEY` or `ANTHROPIC_API_KEY` to enable a provider. `OPENAI_MODEL` and `ANTHROPIC_MODEL` select the chat models. `OPENAI_REASONING_EFFORT` defaults to `high`. OpenAI can generate images from a chat request. Set `OPENAI_IMAGE_MODEL=off` to disable this.
- For an OpenAI-compatible Chat Completions server, set `COMPATIBLE_BASE_URL` and `COMPATIBLE_MODEL`. Enable `COMPATIBLE_VISION` only if the model supports images. Leave `COMPATIBLE_REASONING_EFFORT` empty to use the server default.
- `OPENAI_TITLE_MODEL`, `ANTHROPIC_TITLE_MODEL` and `COMPATIBLE_TITLE_MODEL` select a model on the same provider for chat titles. Set any of them to `off` to keep the opening words. Compatible servers default to the chat model.

For example, run `ollama pull gemma4:12b` and add the following to `.env` when running the server with Air. On Docker Desktop, use `host.docker.internal` in place of `127.0.0.1` to reach the host from the container.

```dotenv
COMPATIBLE_BASE_URL=http://127.0.0.1:11434/v1
COMPATIBLE_MODEL=gemma4:12b
COMPATIBLE_REASONING_EFFORT=none
COMPATIBLE_VISION=true
```

The selected provider receives the instructions, set name, selected resources, recent history and new message, including attachments. This includes previews. Drafts use the brief alone. Automatic titles use the opening message and first question. Woodquill records duration and reported token counts, including cache reads and writes, separately for replies, drafts and titles.

### Resources and attachments

Upload Markdown, plain text, text PDFs or PNG, JPEG and WebP images up to 4 MB each. Select up to 32 resources with a combined limit of 80 KB of text and 4 images. Check the extracted text in **Resources**. For scanned pages and diagrams, upload an image or write a note.

Name a link after the destination you want people to see in replies. Woodquill resolves source references and matching names against the links shared with the chat. It doesn't fetch the pages.

Paste more than 8,000 characters into a message to attach the text as an editable Markdown file. Each message accepts up to 4 files. A chat can hold 16 documents with up to 80 KB of extracted text in total.

Woodquill sends up to 24 previous exchanges, 40 KB of conversation text and 4 previous images. The transcript marks where earlier messages leave the context. Selected resources and attached documents stay available separately. Woodquill doesn't summarise older messages.

New chats use the current instructions, model and resource versions. Existing chats keep their original settings. If the configured model or its endpoint changes, start a new chat to use it. Withdrawing a source or assistant makes affected chats read-only. Managers can let members open selected sources per assistant and set. By default only managers can open them. Replies can still quote their contents.

Managers can edit assistants in their set. If several sets use the same assistant, only its author can change the shared instructions. Other managers can make a copy for their set. Authors can reuse assistants from sets they still manage.

### Message review

Assistants steer unrelated questions back to the topic. OpenAI checks new messages and generated images with its moderation API. A flagged input gets a text-only response checked before delivery. A flag leaves the chat open.

Compatible servers use their own safeguards by default. To opt into OpenAI moderation, set `COMPATIBLE_OPENAI_MODERATION_KEY` to an OpenAI API key. This sends each new message and its attachments to OpenAI, plus the reply to a flagged message. Replies may quote sources. The moderation key does not enable OpenAI chat.

Use **Report Reply** to flag an answer. Administrators can search retained messages, including previews, and filter by set and assistant in **Message Review**. **Needs Review** shows reports, moderation flags and provider refusals. Managers cannot browse other members' chats. Chat attachments stay private. Deleting a chat also removes its reports from review.

## 🧑‍💻 Development

Use the same `.env` as Compose. If the Compose app is running, stop it with `docker compose stop woodquill` first.

```bash
mise install
docker compose up -d --wait postgres
mise run dev
```

Air runs the server and [Vite](http://127.0.0.1:5173) serves the frontend. Both workflows use the same PostgreSQL volume and `./data/storage`.

For an empty database, create the first administrator from a second terminal.

```bash
docker compose run --rm woodquill user create \
  --email you@example.com \
  --name "Your Name" \
  --role admin
```

### Checks

```bash
mise run generate
mise run test
mise run lint
mise run test-all
```

PostgreSQL and end-to-end tests create and remove their own databases. Set `WOODQUILL_TEST_DATABASE_URL` to use a different test server.
