# Last Results

Exploratory evidence from one frozen review and these tool settings.
Scorer agreement on totals: 17/18.

## claude

| Condition | Runs | Attempts | Completed | Median score | Median wall s | Median tokens | Median cost | Verified | Rejected | Missed High |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| none | 3 | 5 | 3 | 6 | 312.38 | 32640 | 2.1 | 2 | 0 | 0 |
| short | 3 | 5 | 3 | 10 | 357.37 | 37233 | 2.67 | 10 | 0 | 0 |
| full | 3 | 6 | 3 | 8 | 279.39 | 30608 | 2.06 | 4 | 0 | 0 |

- short over none: no diminishing returns (score 4 points)
- full over short: no diminishing returns (score -2 points)

## codex

| Condition | Runs | Attempts | Completed | Median score | Median wall s | Median tokens | Median cost | Verified | Rejected | Missed High |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| none | 3 | 3 | 3 | 23 | 145.67 | 676189 | unavailable | 15 | 0 | 0 |
| short | 3 | 3 | 3 | 23 | 123.92 | 533919 | unavailable | 16 | 0 | 0 |
| full | 3 | 3 | 3 | 21 | 146.49 | 888489 | unavailable | 16 | 0 | 0 |

- short over none: no diminishing returns (score 0 points)
- full over short: diminishing returns (score -2 points for 20% or more time or tokens)

## Runs

| Run | Rerun of | Agent | Version | Condition | Status | Score | Scorers | Wall s | Flags |
|---|---|---|---|---|---|---:|---|---:|---:|
| b1-01-claude-none | - | claude | 2.1.340 (Claude Code) | none | completed | 6 | 6/6 | 320.63 | 0 |
| b1-02-claude-short | - | claude | 2.1.340 (Claude Code) | short | completed | 6 | 6/6 | 278.17 | 0 |
| b1-03-codex-short | - | codex | codex-cli 0.173.0 | short | completed | 21 | 21/21 | 130.76 | 0 |
| b1-04-codex-none | - | codex | codex-cli 0.173.0 | none | completed | 23 | 23/23 | 145.67 | 0 |
| b1-05-codex-full | - | codex | codex-cli 0.173.0 | full | completed | 25 | 25/25 | 147.33 | 0 |
| b1-06-claude-full | - | claude | 2.1.340 (Claude Code) | full | failed | - | - | 63.55 | 0 |
| b1-06-claude-full-r1 | b1-06-claude-full | claude | 2.1.340 (Claude Code) | full | completed | 9 | 9/9 | 279.39 | 0 |
| b2-07-claude-short | - | claude | 2.1.340 (Claude Code) | short | failed | - | - | 0.34 | 0 |
| b2-07-claude-short-r1 | b2-07-claude-short | claude | 2.1.340 (Claude Code) | short | completed | 10 | 10/10 | 357.37 | 0 |
| b2-08-claude-none | - | claude | 2.1.340 (Claude Code) | none | failed | - | - | 0.3 | 0 |
| b2-08-claude-none-r1 | b2-08-claude-none | claude | 2.1.340 (Claude Code) | none | completed | 4 | 4/4 | 312.38 | 0 |
| b2-09-codex-none | - | codex | codex-cli 0.173.0 | none | completed | 23 | 23/23 | 150.86 | 0 |
| b2-10-claude-full | - | claude | 2.1.340 (Claude Code) | full | failed | - | - | 0.35 | 0 |
| b2-10-claude-full-r1 | b2-10-claude-full | claude | 2.1.340 (Claude Code) | full | completed | 6 | 6/6 | 294.21 | 0 |
| b2-11-codex-short | - | codex | codex-cli 0.173.0 | short | completed | 27 | 27/27 | 114.91 | 0 |
| b2-12-codex-full | - | codex | codex-cli 0.173.0 | full | completed | 17 | 17/17 | 103.86 | 0 |
| b3-13-codex-none | - | codex | codex-cli 0.173.0 | none | completed | 23 | 23/23 | 144.25 | 0 |
| b3-14-claude-full | - | claude | 2.1.340 (Claude Code) | full | failed | - | - | 0.37 | 0 |
| b3-14-claude-full-r1 | b3-14-claude-full | claude | 2.1.340 (Claude Code) | full | completed | 8 | 8/8 | 270.82 | 0 |
| b3-15-claude-none | - | claude | 2.1.340 (Claude Code) | none | failed | - | - | 0.34 | 0 |
| b3-15-claude-none-r1 | b3-15-claude-none | claude | 2.1.340 (Claude Code) | none | completed | 6 | 6/6 | 219.12 | 0 |
| b3-16-codex-short | - | codex | codex-cli 0.173.0 | short | completed | 23 | 23/23 | 123.92 | 0 |
| b3-17-codex-full | - | codex | codex-cli 0.173.0 | full | completed | 21 | 21/21 | 146.49 | 0 |
| b3-18-claude-short | - | claude | 2.1.340 (Claude Code) | short | failed | - | - | 0.49 | 0 |
| b3-18-claude-short-r1 | b3-18-claude-short | claude | 2.1.340 (Claude Code) | short | completed | 19 | 19/21 | 372.74 | 0 |
