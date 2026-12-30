import type {
  ApiResponse,
} from "@asaidimu/network-client"
import { SystemError, Errors, type Issue } from "@asaidimu/utils-error"

interface ServerErrorBody {
  code?: string
  message?: string
  details?: { issues?: Issue[] }
}

export async function parseErrorBody(raw: Response): Promise<ServerErrorBody | null> {
  try {
    const body = await raw.clone().json() as { error?: ServerErrorBody }
    return body?.error ?? null
  } catch {
    return null
  }
}

// @note #err-20261103-4 issue : SDK drops server-sent error details
// @status resolved
// @priority medium
// @tags #sdk #errors
// @created 2026-11-03
// @author ai-code-reviewer
// @see #err-20261103-7
// Resolved: SDK toSystemError now preserves server-sent details (issues or string/object details mapped to an issue) instead of dropping non-issues details. Verified core TS typecheck passes.
// Resolved (recorded): SDK toSystemError preserves server-sent details (issues or string/object details mapped to an issue). Core TS typecheck passes.
//
// Resolved: the parser now preserves server-sent 4xx details. If the server
// returns details.issues, they are passed through; otherwise a plain details
// payload (e.g. cause string) is surfaced as a synthetic issue so SDK callers
// can inspect it.
export function toSystemError(response: ApiResponse<unknown>, body: ServerErrorBody | null): SystemError {
  if (body) {
    const details = body.details as unknown
    let issues = body.details?.issues
    if ((!issues || issues.length === 0) && details !== undefined && details !== null) {
      if (typeof details === "string") {
        issues = [{ code: body.code ?? "UNKNOWN", message: details, path: "details", severity: "error" }]
      } else if (typeof details === "object" && !Array.isArray(details) && !("issues" in (details as Record<string, unknown>))) {
        issues = [{ code: body.code ?? "UNKNOWN", message: JSON.stringify(details), path: "details", severity: "error" }]
      }
    }
    return new SystemError({
      code: body.code ?? "UNKNOWN",
      message: body.message ?? "Unknown error",
      issues,
    })
  }

  const rawMsg = response.error?.message
  if (rawMsg !== null && rawMsg !== undefined && typeof rawMsg === "object") {
    const obj = rawMsg as Record<string, unknown>
    return new SystemError({
      code: (obj.code as string) ?? "UNKNOWN",
      message: (obj.message as string) ?? "Unknown error",
    })
  }

  return new SystemError({
    code: "UNKNOWN",
    message: (rawMsg as string) ?? "Unknown error",
  })
}

export function notFound(path?: string): SystemError {
  return Errors.notFound(path)
}

export function permissionDenied(operation?: string): SystemError {
  return Errors.permissionDenied(operation)
}

export function internalError(cause?: unknown): SystemError {
  return Errors.internalError(cause)
}
