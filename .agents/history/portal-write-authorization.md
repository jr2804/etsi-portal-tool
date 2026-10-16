# Portal writes need explicit authorization

Archived detail for the decision indexed in `.agents/HISTORY.md`.

## 2026-10-16 — No portal writes without authorization; never on ended meetings

**Rule.** The boundary itself lives in `.agents/POLICIES.md` → Boundaries (added by
`d337734`); it is not restated here. What follows is the why.

**Why the rule had to be written down at all.** Until this line, POLICIES carried no
rule about portal writes whatsoever: the discipline lived in owner messages and in
session memory. That is why a proof target for a brand-new write command could look
arguable — and a rule that exists only in a conversation does not survive a
compaction.

**Why it needed saying, in the owner's own terms.** A live proof of `tdoc revise` was
proposed and nearly run against documents of the ENDED STQ#82 meeting (contribution
339132 and 339571), on the reasoning that one more empty revision would be invisible
in an archive that already holds dozens of r1/r2 pairs. The owner ruled it out on two
grounds:

1. Nothing may be added, appended or changed on an ended meeting's documents, even
   where the portal technically permits it.
2. An "empty" revision is not invisible: the portal shows it as recent activity on
   the document.

The reasoning that made that target attractive was therefore wrong twice over — the
permission was technical rather than granted, and the side effect was visible rather
than nil. **"Technically possible" is not permission.**

**Consequences.**

- `tdoc revise` is released from its proof obligation and has no live target. Its
  evidence is the stub tests plus the owner's own live creation of 083013r1 (345922),
  recorded in `docs/architecture/portal-protocol.md`.
- The boundary covers every write surface (CLI, web GUI, MCP), not revisions alone:
  create, edit, upload and revise all change portal state, and a revision is
  additionally a new document that the portal lists as activity.
- PENDING, not authorised (2026-10-16): whether `tdoc revise` should warn, or demand
  an explicit override, when the target belongs to an ended meeting. Not started.

**Git ref.** `d337734`
