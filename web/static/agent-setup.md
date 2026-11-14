# Chakri.site MCP setup

Chakri.site provides a hosted Model Context Protocol server for job search and account workflows.
Connect to `https://chakri.site/api/v1/mcp` using streamable HTTP.

## Public tools

Search the job catalogue and company directory, read job and company details, inspect market insights,
look up filter vocabulary, check whether postings remain open, and research a shortlist. Public reads
work without an account.

## Account tools

When a user asks to work with their own data, start OAuth through the MCP host and let the user approve
the request in their browser. Account tools can read their profile and tracking board, save jobs, update
application stages, manage saved-search alerts, and perform other supported account actions. Never
claim a change succeeded until the tool confirms it. Applying for a job requires the user's explicit
request, a supported employer form, and review before submission.

## Connect from a terminal

Claude Code:

```sh
claude mcp add --transport http chakri-site https://chakri.site/api/v1/mcp
```

Codex:

```sh
codex mcp add chakri-site --url https://chakri.site/api/v1/mcp
```

Gemini CLI:

```sh
gemini mcp add --transport http chakri-site https://chakri.site/api/v1/mcp
```

Cursor (`~/.cursor/mcp.json`):

```json
{
  "mcpServers": {
    "chakri-site": { "url": "https://chakri.site/api/v1/mcp" }
  }
}
```

For personal tools, authenticate the `chakri-site` server in the host. If newly added tools are not
available yet, reconnect or start a new session, then run a public job search to confirm setup.

More: https://chakri.site/mcp
