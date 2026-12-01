// Advisory LSP nudge. Run: node <this> go
//
// SessionStart: reminds once to prefer the LSP tool (gopls) for Go symbol navigation and renames.
// PostToolUse (matcher "Edit|Write|MultiEdit"): after an edit to a .go file, repeats the reminder until the
// session has made a real LSP call. The start-of-session line alone gets buried: the first edit can come many
// turns later, inside another task, where it reads as too small for the setup step.
// SubagentStart: gives each subagent the same reminder; a subagent's edits count only its own LSP calls.
//
// Prints hookSpecificOutput.additionalContext and always exits 0.

import { readFileSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';

const LANGS = {
  go: {
    label: 'Go',
    lsp: 'the deferred LSP tool (gopls; load via ToolSearch select:LSP)',
    files: /\.go$/,
  },
};

// Only a tool_use entry counts; the deferred-tools listing and quoted text also contain "LSP".
const LSP_CALL = /"type":"tool_use","id":"[^"]+","name":"LSP"/;

const cfg = LANGS[process.argv[2]];
if (!cfg) process.exit(0);

const emit = (hookEventName, additionalContext) => {
  process.stdout.write(JSON.stringify({ hookSpecificOutput: { hookEventName, additionalContext } }));
  process.exit(0);
};

// A subagent's hook payload carries the main session's transcript_path; its own sits beside it.
const transcriptOf = ({ transcript_path: main = '', agent_id: agent }) =>
  agent ? join(dirname(main), basename(main, '.jsonl'), 'subagents', `agent-${agent}.jsonl`) : main;

const usedLsp = (transcriptPath) => {
  try {
    return LSP_CALL.test(readFileSync(transcriptPath, 'utf8'));
  } catch {
    // Unreadable transcript: stay quiet rather than nag on every edit.
    return true;
  }
};

let raw = '';
process.stdin.setEncoding('utf8');
process.stdin.on('data', (chunk) => {
  raw += chunk;
});
process.stdin.on('error', () => process.exit(0));
process.stdin.on('end', () => {
  let payload = {};
  try {
    payload = JSON.parse(raw);
  } catch {
    // Unparseable: stay quiet below.
  }

  if (payload.hook_event_name === 'PostToolUse') {
    const file = payload.tool_input?.file_path ?? '';
    if (!cfg.files.test(file) || usedLsp(transcriptOf(payload))) process.exit(0);

    emit(
      'PostToolUse',
      `You just edited ${file}, and this session has not called the LSP tool yet. Load ${cfg.lsp} and check ` +
        `the symbols you touched (findReferences on a changed exported identifier, hover after the edit) before ` +
        `moving on. This repeats on every ${cfg.label} edit until LSP is used.`,
    );
  }
  const reminder =
    `This is a ${cfg.label} repo. For a symbol's definition/references or a rename, prefer ` +
    `${cfg.lsp} over grepping or reading around. Plain text search (comments/strings/config) is fine with Grep.`;
  if (payload.hook_event_name === 'SessionStart') emit('SessionStart', reminder);
  if (payload.hook_event_name !== 'SubagentStart') process.exit(0);

  // Subagents get no SessionStart, and a brief rarely repeats the project's LSP rules.
  emit(
    'SubagentStart',
    `${reminder} The language server is shared with the parent session and rooted where its first call ran: in ` +
      `another worktree, its results point into that checkout, so map paths before editing. A first call can time out ` +
      `while gopls loads the module; retry. findReferences can miss usages: confirm with Grep before deleting.`,
  );
});
