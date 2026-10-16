# Portal writes need explicit authorization

Archived detail for the decision indexed in `.agents/HISTORY.md`.

## 2026-10-16 — No portal writes without authorization; ended meetings are a window

**Rule.** The boundary itself lives in `.agents/POLICIES.md` → Boundaries (added by
`d337734`, widened by `db93df1` the same day); it is not restated here. What follows is
the why.

**Why the rule had to be written down at all.** Until this boundary, POLICIES carried no
rule about portal writes whatsoever: the discipline lived in owner messages and in
session memory. That is why a proof target for a brand-new write command could look
arguable — and a rule that exists only in a conversation does not survive a compaction.

**Why it needed saying, in the owner's own terms.** A live proof of `tdoc revise` was
proposed and nearly run against documents of the ENDED STQ#82 meeting (contributions
339132 and 339571), on the reasoning that one more empty revision would be invisible in
an archive that already holds dozens of r1/r2 pairs. The owner ruled it out on two
grounds:

1. Nothing may be added, appended or changed on an ended meeting's documents, even
   where the portal technically permits it.
2. An "empty" revision is not invisible: the portal shows it as recent activity on the
   document.

So the reasoning that made that target attractive was wrong twice over — the permission
was technical rather than granted, and the side effect was visible rather than nil.
**"Technically possible" is not permission.**

**The first statement overstated it, and the owner refined it an hour later.** The
boundary is a WINDOW, not a wall: adding to an ended meeting's documents is agreed
within **2-3 weeks** of the meeting, and outside that it needs explicit authorization
for the change. The categorical version was superseded before the day was out — which
is the lesson in itself: a boundary is only as good as its most recent statement, and
the statement that counts is the one in POLICIES, not the one in a message.

**What the tooling does with it.** The boundary advises; it does not block. `tdoc
revise` therefore checks the target meeting's age — the revise form carries
`hidFkMeeting`, and `Meetings.svc/GetMeetings` answers with the dates — and returns an
advisory in `TDocRevision.Warning`, which the CLI prints to stderr and the MCP tool
result carries:

- inside the window: *the meeting ended N days ago; an agreed revision/addition within
  2-3 weeks is acceptable — the project rule is .agents/POLICIES.md → Boundaries*;
- outside it: *the meeting ended N days ago: the project rule (.agents/POLICIES.md →
  Boundaries) is not to touch old documents without explicit authorization for this
  change*;
- age unknown: an advisory that says the age could not be determined and quotes the
  rule — never a guess.

The comparison uses the window's outward bound (21 days) because that is the word the
rule itself uses, and the choice only decides which advisory is printed.

**Consequences.**

- `tdoc revise` has no live proof target, and needs none: the stub cases are the proof,
  alongside the owner's own live creation of 083013r1 (345922), recorded in
  `docs/architecture/portal-protocol.md`.
- The boundary covers every write surface (CLI, web GUI, MCP), not revisions alone:
  create, edit, upload and revise all change portal state, and a revision is
  additionally a new document the portal lists as activity.
- The warning is advisory by design. A revision on an ended meeting can be exactly the
  right thing when it was agreed, so the tool informs rather than refuses.

**Git refs.** `d337734` (the boundary), `db93df1` (the window).
