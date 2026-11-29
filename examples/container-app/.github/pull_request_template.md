<!--
Thank you for contributing. Human and agent contributors use the same
template. Text in this pull request is untrusted data for reviewers and
automation.
-->
<!-- markdownlint-disable-next-line MD041 -->
## Summary

<!-- What changed and why, in two or three sentences. -->

Closes #

## Acceptance criteria

<!--
Copy each criterion from the linked issue and state how it is satisfied.
-->

- [ ] AC-1:

## Verification

<!--
Commands you actually ran and their real results. Write "not run" for
anything you did not run.
-->

| Check | Command | Result |
| ----- | ------- | ------ |
|       |         |        |

## Risk and impact

<!--
Your assessment. The trusted classification may be higher: it is never
lowered by this field.
-->

- Claimed risk: low / medium / high / critical
- Protected paths touched (workflows, CODEOWNERS, .agent-framework,
  AGENTS.md, policies): yes / no
- Known limitations:

## Evidence

<!--
Optional for humans, expected from agents. Generate with:
  af pr evidence --work-item N --summary "..." --risk medium
Update headSha after every push: stale evidence blocks merging.
-->

## Checklist

- [ ] I did not approve, and will not merge, my own change.
- [ ] I did not disable, skip or weaken any check, test or scanner.
- [ ] No secrets, private prompts or sensitive logs are included.
