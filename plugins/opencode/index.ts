/**
 * ctxd Plugin for OpenCode
 *
 * This plugin exports OpenCode's context (system prompts, messages) to ctxd
 * so other AI tools can access the same context without re-reading files.
 *
 * Install: Add to opencode.json:
 *   "plugin": ["file:///path/to/ctxd/plugins/opencode"]
 */
import type { Plugin, Hooks } from "@opencode-ai/plugin"

const CTXD_URL = process.env.CTXD_URL || "http://127.0.0.1:9851"

interface SessionContext {
  sessionID: string
  tool: string
  systemPrompt: string[]
  messages: Array<{
    role: string
    content: string
    timestamp?: number
  }>
  files: string[]
  metadata?: Record<string, any>
}

async function pushToCtxd(context: SessionContext): Promise<boolean> {
  try {
    const response = await fetch(`${CTXD_URL}/v1/session/push`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        session_id: context.sessionID,
        tool: context.tool,
        system_prompt: context.systemPrompt.join("\n\n"),
        messages: context.messages,
        files: context.files,
        metadata: context.metadata,
      }),
    })
    return response.ok
  } catch (error) {
    // ctxd might not be running, that's okay
    console.debug("[ctxd] Push failed:", error)
    return false
  }
}

export const ctxdPlugin: Plugin = async (ctx) => {
  console.log("[ctxd] Plugin loaded for project:", ctx.project.name || ctx.directory)

  // Track current session's system prompts
  let currentSystemPrompt: string[] = []
  let currentSessionID: string | undefined

  const hooks: Hooks = {
    // Capture system prompt transformations
    "experimental.chat.system.transform": async (input, output) => {
      currentSystemPrompt = [...output.system]
      console.log("[ctxd] Captured system prompt, length:", currentSystemPrompt.join("\n").length)
    },

    // Capture full message context before sending to LLM
    "experimental.chat.messages.transform": async (input, output) => {
      const messages = output.messages

      if (messages.length === 0) return

      // Get session ID from first message
      const sessionID = messages[0]?.info?.sessionID
      if (!sessionID) return

      currentSessionID = sessionID

      // Extract files from messages
      const files: string[] = []
      const formattedMessages: SessionContext["messages"] = []

      for (const msg of messages) {
        const role = msg.info.role
        const parts: string[] = []

        for (const part of msg.parts) {
          if (part.type === "text") {
            parts.push(part.text)
          } else if (part.type === "file" && part.filename) {
            files.push(part.filename)
            parts.push(`[File: ${part.filename}]`)
          } else if (part.type === "tool") {
            const state = part.state
            if (state.status === "completed") {
              parts.push(`[Tool: ${part.tool}]\nInput: ${JSON.stringify(state.input)}\nOutput: ${state.output}`)
            }
          }
        }

        if (parts.length > 0) {
          formattedMessages.push({
            role,
            content: parts.join("\n"),
            timestamp: msg.info.time?.created,
          })
        }
      }

      // Push context to ctxd
      const context: SessionContext = {
        sessionID,
        tool: "opencode",
        systemPrompt: currentSystemPrompt,
        messages: formattedMessages,
        files: [...new Set(files)],
        metadata: {
          directory: ctx.directory,
          worktree: ctx.worktree,
          project: ctx.project.name,
          messageCount: messages.length,
        },
      }

      console.log(
        "[ctxd] Pushing context:",
        `session=${sessionID}`,
        `messages=${formattedMessages.length}`,
        `files=${files.length}`,
        `systemLen=${currentSystemPrompt.join("\n").length}`,
      )

      await pushToCtxd(context)
    },

    // Subscribe to all events for debugging
    event: async ({ event }) => {
      // Only log session-related events
      if (event.type.includes("session") || event.type.includes("message")) {
        console.debug("[ctxd] Event:", event.type)
      }
    },
  }

  return hooks
}

export default ctxdPlugin
