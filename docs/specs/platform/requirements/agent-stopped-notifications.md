---
status: draft
system: platform
---

# Agent stopped notifications

## Requirements

### REQ-PLATFORM-AGENT-STOPPED-NOTIFICATIONS-001: Report that an agent stopped working

**Intent:** An agent that works with background jobs ends many turns while its work continues. A user needs one notification when the work really stops, without one for each turn.

#### Acceptance criteria

- **AC-PLATFORM-AGENT-STOPPED-NOTIFICATIONS-001.1:** **Agent stopped working** (`session.agent_stopped`) shall be an independently selectable, opt-in session event for each provider. The behavior of **Agent turn finished** shall not change.
- **AC-PLATFORM-AGENT-STOPPED-NOTIFICATIONS-001.2:** When a turn ended, no later turn started, the session waits for input, and no background job of the session is open, Kandev shall send the event once. A delay of 30 seconds shall cover the automatic start of a following turn.
- **AC-PLATFORM-AGENT-STOPPED-NOTIFICATIONS-001.3:** When a background job is still open, Kandev shall wait until it ends, but no longer than `notifications.agentStoppedMaxWait` after the end of the turn. When that limit ends the wait, the notification shall state that a background job is still running.
- **AC-PLATFORM-AGENT-STOPPED-NOTIFICATIONS-001.4:** A later turn shall cancel a pending notification. Failed and abandoned turns shall not send the event.
- **AC-PLATFORM-AGENT-STOPPED-NOTIFICATIONS-001.5:** The occurrence ID shall be the ID of the ended turn. Pending notifications are kept in memory; a backend restart discards them.
