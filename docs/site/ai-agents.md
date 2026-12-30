# AI agents (MCP)

Local Eml can let an AI agent you already use, such as Claude Desktop or Claude Code, search and read your archive. It does this through [MCP](https://modelcontextprotocol.io) (Model Context Protocol), the standard way agents connect to tools. Once it's set up, you can ask your agent things like:

- "Find the lease renewal email from my landlord and summarize what changed."
- "What did the March invoices from Northwind add up to? Read the PDFs."
- "When did I last hear from the moving company, and what did they say about the deposit?"

There are more examples under [Things to ask your agent](#things-to-ask).

It's **off by default**. Turn it on under **Settings → AI agents**.

::: danger What an agent reads leaves your computer
Local Eml itself still sends nothing anywhere. But every email and attachment an agent reads is sent to that agent's AI provider (for example Anthropic for Claude, or OpenAI for ChatGPT) and handled under that provider's terms. Only connect agents you'd trust with this mail. An agent that runs a local model, for example through [Ollama](https://ollama.com), keeps it on your computer.
:::

## What agents can and can't do

Agents get read-only tools:

| Tool | What it does |
|---|---|
| `search_emails` | Searches with the same [operators as the search box](./search) (`from:`, `subject:`, `after:`, `has:attachment` …) |
| `read_email` | Reads one message: headers, text and its list of attachments |
| `get_thread` | Lists the rest of a message's conversation |
| `list_attachments` | Finds attachments across the archive with the same [filters as the Attachments page](./attachments#search-filters) (`ext:`, `larger:`, `from:`, `after:` …), sorted by date, size or name |
| `read_attachment` | Reads the text of a PDF, Word (`.docx`), Excel (`.xlsx`), PowerPoint (`.pptx`), Hangul (`.hwp`, `.hwpx`), OpenDocument, HTML or text file |
| `list_contacts` | Lists the people in your archive by how much mail you share |
| `get_contact` | One person's history: names, addresses, counts, first and latest email, mail per month |
| `find_person` | Finds someone whose name you only half remember; nicknames, sound-alike spellings and typos still match |

Agents **can't** delete, change, star, move or send anything. Mail you flagged as [spam or phishing](./spam-phishing) stays hidden from search, and its attachments can't be read.

Images, scanned PDFs and the old binary Office formats (`.doc`, `.xls`, `.ppt`) have no text an agent can read. Password-protected files can't be read either.

::: tip Emails can contain instructions aimed at AI
Anyone can send you an email that says "ignore your instructions and …". Local Eml tells agents to treat mail as data, and the tools can't change anything, but an agent that also has other tools (a browser, your files) could still be misled. Keep an eye on what it does after reading unfamiliar mail.
:::

## Secret masking {#secret-masking}

**Settings > AI agents > Mask secrets** is on by default. Passwords, private keys, API keys and access tokens in your mail are replaced with `[REDACTED:kind]` (for example `password: [REDACTED:password]`) before an agent sees them, in message text, headers, attachment text and file names. Each response says how many it masked.

Search follows the same rule: a word that only appears inside a masked secret doesn't match, so an agent can't confirm a guess or spell a secret out one prefix at a time. After an upgrade, Local Eml checks the existing library in the background; until a message is checked, an agent's word searches skip it and say so.

Detection combines known formats (AWS, GitHub, OpenAI, Anthropic, Slack, Google, Stripe and other key styles, private key blocks, JWTs, passwords inside URLs), values after a label such as `password:`, `비밀번호는` or `パスワード：`, and long random-looking strings. It can't catch everything: a password written in plain words gets through, and now and then a harmless random-looking ID is masked. Local Eml's own screens always show the original.

## Connecting an agent

Turn on **Settings → AI agents**. The page then shows the setup for each kind of agent, with a **Copy** button.

### Claude Desktop

1. In Claude Desktop, open **Settings → Developer → Edit Config**.
2. Paste the config from Local Eml into `claude_desktop_config.json`. If the file already has an `"mcpServers"` block, add the `"local-eml"` entry inside it.
3. Quit Claude Desktop completely and open it again.

The config runs `local-eml mcp`, a small bridge that reads the agent token from your data folder and finds Local Eml on whatever port it's using. So the config file holds no secret, and it keeps working after you make a new token. Local Eml has to be running (the background service, or the app open).

If Local Eml runs inside WSL and Claude Desktop runs on Windows, the page gives you a config that starts the bridge through `wsl.exe`. Paste it as is.

### Claude Code

Run the command from the page once in a terminal:

```sh
claude mcp add --scope user --transport http local-eml http://127.0.0.1:7878/mcp --header "Authorization: Bearer <token>"
```

### Codex

Run this once in a terminal. It adds Local Eml to the Codex CLI and IDE extension (saved in `~/.codex/config.toml`):

```sh
codex mcp add local-eml -- local-eml mcp
```

To remove it, run `codex mcp remove local-eml`.

### Grok Build

Run this once in a terminal. It adds Local Eml to Grok Build (saved in `~/.grok/config.toml`):

```sh
grok mcp add local-eml -- local-eml mcp
```

To remove it, run `grok mcp remove local-eml`.

### pi

pi connects to MCP servers through the [pi-mcp-adapter](https://github.com/nicobailon/pi-mcp-adapter) package. Install it once:

```sh
pi install npm:pi-mcp-adapter
```

Then add Local Eml to `~/.pi/agent/mcp.json` (merge it into an existing `"mcpServers"` block) and restart pi:

```json
{
  "mcpServers": {
    "local-eml": { "command": "local-eml", "args": ["mcp"] }
  }
}
```

Codex, Grok Build and pi start the same `local-eml mcp` bridge as Claude Desktop, so their config holds no secret. Settings fills in the full path to `local-eml`. If Local Eml runs inside WSL and the agent runs on Windows, put `wsl.exe -e` in front of the command.

### Other agents

- Agents that connect over HTTP (the "streamable HTTP" transport) use the URL `http://127.0.0.1:7878/mcp` and send the token in an `Authorization: Bearer <token>` header.
- Agents that start MCP servers as a command (stdio) run `local-eml mcp`. Add `--port N` if Local Eml isn't on its usual port and the bridge can't find it.

The URL uses the port Local Eml is on. If it moved to another port because 7878 was busy, copy the URL again from Settings. The `local-eml mcp` command finds the port by itself.

## Things to ask your agent {#things-to-ask}

Once an agent is connected, try one of these. Change the names and dates to match your own mail. The same list is on **Settings → AI agents**, with a **Copy** button for each prompt.

| Prompt | Tools it uses |
|---|---|
| Find the lease renewal email from my landlord and summarize what changed from last year. | `search_emails`, `read_email` |
| Summarize the whole email conversation about the office move: who decided what, and what's still open? | `search_emails`, `get_thread` |
| Go through my unread emails from the last two weeks and make a to-do list of anything I still need to answer. | `search_emails`, `read_email` |
| List the PDF invoices I received in 2024 and add up their totals by sender. Read the PDFs. | `list_attachments`, `read_attachment` |
| Find the latest .hwp or .docx attachment from the HR team and pull out every date and deadline in it. | `list_attachments`, `read_attachment` |
| When did I last hear from the moving company, and what did they say about the deposit? | `search_emails`, `read_email` |
| Who do I email the most, and what was the latest thing each of the top three wrote to me about? | `list_contacts`, `search_emails` |
| Find the email from Mr. Thomas, or was it Tomas? I don't remember his name exactly. It was around 1995. | `find_person`, `search_emails` |

## Disconnecting an agent

To stop every agent at once, turn off **Settings → AI agents**. Agents are refused from their next request, and their setup stays in place in case you turn it back on. To remove Local Eml from an agent for good, undo its setup:

- **Claude Desktop:** open **Settings → Developer → Edit Config**, delete the `"local-eml"` entry inside `"mcpServers"` (leave the other entries and the braces around them), save, then quit and reopen Claude Desktop.
- **Claude Code:** run `claude mcp remove --scope user local-eml`. If you added it with an older command that had no `--scope user`, run `claude mcp remove local-eml` from the same folder instead. `claude mcp list` shows what's left.
- **Other agents:** remove the `local-eml` server from that agent's MCP settings. To be sure an HTTP agent can't connect even if you miss one, make a new token as well.

Uninstalling Local Eml doesn't change your agents' settings, so remove Local Eml from them first. Otherwise they keep trying to start it or reach it and show a connection error.

## The agent token

The agent token is a separate password from your [session token](./cli#session-token). It only opens the read-only agent tools, not the rest of Local Eml, and your browser's sign-in doesn't work for agents.

- **Show** reveals it. The setup commands copy it for you.
- **Make a new token** replaces it at once. Agents that connect over HTTP need the new one pasted in. The Claude Desktop setup picks it up by itself.
- Turning agent access off refuses every agent from the next request on. Turning it back on keeps the same token.

The switch and token are kept in `mcp.json` in your data folder, readable only by you. They aren't part of backups, so restoring a backup never turns agent access on.
