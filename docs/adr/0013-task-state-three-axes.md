# Task state on three typed axes instead of triage tags

The board must absorb the triage vocabulary this repo's markdown workflow already uses (needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix) while staying machine-filterable for agents. The deciding rule: values that are mutually exclusive with progress become one Status enum — `BACKLOG`, `TODO`, `IN_PROGRESS`, `NEEDS_REVIEW`, `DONE`, `NEEDS_INFO`, `WONTFIX`; values that coexist with progress stay typed fields — `execution_target` (HUMAN/AGENT) and `ready_for_agent` (bool). Free-form tags were rejected because agent-facing filters drift (ready-for-agent / agent-ready / …) and because the two human-only rules ("an agent cannot approve itself", "only the user closes work") can only be enforced on a field the MCP schema does not contain at all, not on a string. Those rules are structural: `ready_for_agent`, `DONE`, and `WONTFIX` simply do not exist in MCP tool schemas.

## Consequences

- Triage vocabulary maps onto the axes rather than disappearing: needs-triage → default BACKLOG, needs-info → NEEDS_INFO, ready-for-agent → Ready for Agent, ready-for-human → Execution Target HUMAN, human-review → NEEDS_REVIEW, wontfix → WONTFIX.
- Blocked By (task→task) is deliberately separate from NEEDS_INFO (waiting on the human), even though the original spec cut task dependencies; the markdown workflow being replaced needs them.
