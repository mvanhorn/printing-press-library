# Phase 4.8 / 4.9 SKILL, README, AGENTS audit

Reviewer: general-purpose subagent, combined 4.8 semantic + 4.9 correctness contract. 10 findings (2 error, 8 warning); all fixed.

- error: SKILL.md/README.md runnable examples used `area get mock-value`. Fixed: real London area MBID.
- warning: "Album discography" recipe promised studio albums without `--secondary none`. Fixed in research.json recipes and both docs.
- warning: value_prop overclaimed ("every endpoint", "never get IP-blocked"). Fixed in research.json narrative.value_prop and both docs.
- warning: `cover` undocumented. Added to SKILL and README command references.
- warning: Output Delivery listed 3 sinks, binary supports spacefast too. Added row.
- warning: README "Run the `list` command" boilerplate. Replaced with `<entity> search`.
- warning: README credential wording in a no-auth CLI. Removed.
- warning: AGENTS.md "Platform Credential References" boilerplate. Removed.
- warning: `genre` Short read "Manage genre command groups". Changed to "MusicBrainz genre vocabulary".
