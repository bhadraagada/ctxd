# ctxd - Universal Memory for AI CLI Tools

A local-first "universal context layer" that gives persistent, shareable memory across AI coding CLI tools (OpenCode, Claude Code, Codex, etc.) via a standard store + adapters.

## Quick Start

```bash
# Build
go build -o bin/ctxd ./cmd/ctxd
go build -o bin/ctx ./cmd/ctx

# Or install globally
go install ./cmd/ctxd ./cmd/ctx

# Start the daemon
ctx start

# Check status
ctx doctor

# Add some memories
ctx set --scope user --type preference "Always use TypeScript for new projects"
ctx set --scope user --type preference "Prefer functional programming patterns"
ctx set --scope user --type rule "Never commit .env files"

# Initialize a project
cd /path/to/your/project
ctx init

# List memories
ctx ls

# Get context for a tool
ctx context --tool opencode
```

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                         AI CLI Tools                            │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐         │
│  │ OpenCode │  │  Claude  │  │  Codex   │  │  Other   │         │
│  └────┬─────┘  └────┬─────┘  └────┬─────┘  └────┬─────┘         │
│       │             │             │             │               │
│       └─────────────┴──────┬──────┴─────────────┘               │
│                            │                                    │
│                    ┌───────▼───────┐                            │
│                    │   Adapters    │                            │
│                    │  (MCP/Wrap)   │                            │
│                    └───────┬───────┘                            │
└────────────────────────────┼────────────────────────────────────┘
                             │
                    ┌────────▼────────┐
                    │      ctxd       │
                    │  (HTTP Daemon)  │
                    │  localhost:9851 │
                    └────────┬────────┘
                             │
              ┌──────────────┼──────────────┐
              │              │              │
      ┌───────▼───────┐ ┌────▼────┐ ┌──────▼──────┐
      │    SQLite     │ │  .ctxd/ │ │   Config    │
      │   Database    │ │  Files  │ │    TOML     │
      └───────────────┘ └─────────┘ └─────────────┘
```

## Memory Types

| Type | Description | Example |
|------|-------------|---------|
| `preference` | User preferences and style | "Always use TypeScript" |
| `project` | Project-specific context | "This is a monorepo using Turborepo" |
| `rule` | Explicit rules/constraints | "All API responses must include a timestamp" |
| `fact` | Known facts about the codebase | "The auth module uses JWT tokens" |
| `trap` | Known pitfalls/issues | "The database connection pool maxes at 10" |
| `snippet` | Reusable code/commands | "Run `npm run dev` to start" |
| `session` | Short-lived session context | "Currently working on auth refactor" |

## Scoping

Memories are scoped to different levels, merged in priority order:

1. `user:*` - User-wide preferences (lowest priority)
2. `org:<name>` - Organization-level settings
3. `repo:<hash>` - Repository-specific context
4. `tool:<name>` - Tool-specific overrides
5. `task:<id>` - Task-specific context (highest priority)

## CLI Commands

### Daemon Management

```bash
ctx start          # Start the daemon
ctx stop           # Stop the daemon
ctx status         # Check daemon status
ctx logs           # View daemon logs
```

### Memory Operations

```bash
ctx set --scope <scope> --type <type> "content"  # Create memory
ctx get <id>                                      # Get memory by ID
ctx ls [--scope <scope>] [--type <type>]         # List memories
ctx rm <id>                                       # Delete memory
ctx search <query>                                # Search memories (keyword)
ctx semantic <query>                              # Search memories (AI similarity)
ctx edit                                          # Edit in $EDITOR
```

### Import/Export

```bash
ctx export -o backup.json                         # Export all memories to JSON
ctx export --scope user -o prefs.json            # Export user memories only
ctx export --format md -o context.md             # Export as Markdown
ctx import backup.json                            # Import from backup
ctx import backup.json --dry-run                 # Preview import without changes
ctx import backup.json --scope user              # Override scope during import
```

### Context

```bash
ctx context [--tool <tool>]  # Get merged context
```

### Suggestions

```bash
ctx pending         # List pending suggestions
ctx approve <id>    # Approve a suggestion
ctx reject <id>     # Reject a suggestion
```

### Project Setup

```bash
ctx init    # Initialize .ctxd/ in current repo
ctx doctor  # Diagnose setup
```

### Tool Wrapper

```bash
ctx wrap opencode "your prompt"  # Run with context injection
```

## Hybrid Storage

ctxd supports both database storage and git-tracked markdown files:

```
your-project/
└── .ctxd/
    ├── project.md      # Project context (git-tracked)
    ├── conventions.md  # Coding conventions
    └── .gitignore      # Ignores private/
```

Example `.ctxd/project.md`:

```markdown
---
type: project
tags: [architecture, stack]
---

# Project Context

## Stack
- Go 1.21+
- SQLite for storage
- React frontend

## Conventions
- Use camelCase for variables
- All functions must have doc comments
```

## OpenCode Integration

### Via MCP (Model Context Protocol)

Add to your OpenCode config:

```json
{
  "mcp_servers": {
    "ctxd": {
      "command": "ctxd",
      "args": ["mcp"]
    }
  }
}
```

### Via Wrapper

```bash
ctx wrap opencode "fix the authentication bug"
```

## Claude Code Integration

### Via MCP

Add to `~/.claude/claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "ctxd": {
      "command": "ctxd",
      "args": ["mcp"]
    }
  }
}
```

### Via CLAUDE.md Injection

```bash
ctx claude inject   # Injects context into CLAUDE.md
```

## Cursor IDE Integration

```bash
ctx cursor inject   # Injects context into .cursorrules
ctx cursor rules    # Creates .cursor/rules/ directory
ctx cursor import   # Imports .cursorrules to ctxd
```

## Aider Integration

```bash
ctx aider inject    # Injects context into .aider.model.md
ctx aider context   # Creates .aider.context.md
ctx aider setup     # Creates .aider.conf.yml
ctx wrap aider      # Run with context injection
```

## Cline Integration

### Via MCP

Add to VSCode settings.json:

```json
{
  "cline.mcpServers": {
    "ctxd": {
      "command": "ctxd",
      "args": ["mcp"]
    }
  }
}
```

### Via .clinerules

```bash
ctx cline inject    # Injects context into .clinerules
ctx cline import    # Imports .clinerules to ctxd
```

## Supported Adapters

| Tool | MCP | Wrapper | Config Files |
|------|-----|---------|--------------|
| OpenCode | Yes | Yes | - |
| Claude Code | Yes | Yes | CLAUDE.md |
| Codex CLI | No | Yes | - |
| Cursor IDE | No | No | .cursorrules |
| Aider | No | Yes | .aider.conf.yml |
| Cline | Yes | No | .clinerules |

## API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/health` | GET | Health check |
| `/v1/context` | GET | Get merged context |
| `/v1/memory` | GET | List memories |
| `/v1/memory` | POST | Create memory |
| `/v1/memory/{id}` | GET | Get memory |
| `/v1/memory/{id}` | PUT | Update memory |
| `/v1/memory/{id}` | DELETE | Delete memory |
| `/v1/memory/search` | GET | Search memories (keyword) |
| `/v1/memory/semantic` | GET | Search memories (AI similarity) |
| `/v1/memory/suggest` | POST | Create suggestion |
| `/v1/suggestions` | GET | List suggestions |
| `/v1/suggestions/{id}/approve` | POST | Approve suggestion |
| `/v1/suggestions/{id}/reject` | POST | Reject suggestion |
| `/v1/events` | POST | Log tool event |

## Configuration

Config file: `~/.config/ctxd/config.toml` (Linux/macOS) or `%APPDATA%\ctxd\config.toml` (Windows)

```toml
[server]
port = 9851
host = "127.0.0.1"

[storage]
database_path = ""  # Default: ~/.local/share/ctxd/ctxd.db
hybrid_mode = true

[security]
encryption_enabled = false
deny_patterns = [".env", "*.key", "*.pem", "credentials.*"]
auto_approve_types = []
```

## Data Locations

| Platform | Config | Data |
|----------|--------|------|
| Linux | `~/.config/ctxd/` | `~/.local/share/ctxd/` |
| macOS | `~/.config/ctxd/` | `~/.local/share/ctxd/` |
| Windows | `%APPDATA%\ctxd\` | `%LOCALAPPDATA%\ctxd\` |

## Development

```bash
# Build
make build

# Run tests
make test

# Run daemon in foreground
make run

# Cross-compile for all platforms
make release
```

## License

MIT
