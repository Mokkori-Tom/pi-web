// pi-web's own /commands: pi's TUI built-ins have no RPC equivalent of
// typing them, so these map the useful ones onto pi's RPC commands. They take
// precedence over extension/prompt/skill commands of the same name, as in the
// TUI. Pure parsing lives here; execution is in builtins.ts.

export interface BuiltinCommand {
  name: string;
  description: string;
}

export const BUILTIN_COMMANDS: BuiltinCommand[] = [
  { name: "clone", description: "Duplicate this session; the copy reloads AGENTS.md, skills, and extensions" },
  { name: "name", description: "Rename this session: /name <name>" },
  { name: "compact", description: "Compact the context, optionally steered: /compact [instructions]" },
  { name: "export", description: "Download this session as HTML" },
];

const NAMES = new Set(BUILTIN_COMMANDS.map((c) => c.name));

// parseBuiltin splits "/name args" when name is a built-in, else null.
export function parseBuiltin(text: string): { name: string; arg: string } | null {
  const m = /^\/(\S+)(?:\s+([\s\S]*))?$/.exec(text.trim());
  if (!m || !NAMES.has(m[1])) return null;
  return { name: m[1], arg: (m[2] ?? "").trim() };
}
