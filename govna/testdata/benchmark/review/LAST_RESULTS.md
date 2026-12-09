# Last Results

Exploratory evidence from one frozen review and these tool settings.
Scorer agreement on totals: 11/11.

## claude

| Condition | Runs | Completed | Median score | Median wall s | Median tokens | Median cost | Verified | Rejected | Missed High |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| none | 3 | 1 | 6 | 320.63 | 33338 | 2.36 | 1 | 0 | 0 |
| short | 3 | 1 | 6 | 278.17 | 29277 | 2.03 | 1 | 0 | 0 |
| full | 3 | 0 | - | - | - | unavailable | 0 | 0 | 0 |

- short over none: no diminishing returns (score 0 points); incomplete: 1 of 3 and 1 of 3 runs completed
- full over short: insufficient data; incomplete: 1 of 3 and 0 of 3 runs completed

## codex

| Condition | Runs | Completed | Median score | Median wall s | Median tokens | Median cost | Verified | Rejected | Missed High |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| none | 3 | 3 | 23 | 145.67 | 676189 | unavailable | 15 | 0 | 0 |
| short | 3 | 3 | 23 | 123.92 | 533919 | unavailable | 16 | 0 | 0 |
| full | 3 | 3 | 21 | 146.49 | 888489 | unavailable | 16 | 0 | 0 |

- short over none: no diminishing returns (score 0 points)
- full over short: diminishing returns (score -2 points for 20% or more time or tokens)

## Runs

| Run | Agent | Condition | Status | Score | Scorers | Wall s | Flags |
|---|---|---|---|---:|---|---:|---:|
| b1-01-claude-none | claude | none | completed | 6 | 6/6 | 320.63 | 0 |
| b1-02-claude-short | claude | short | completed | 6 | 6/6 | 278.17 | 0 |
| b1-03-codex-short | codex | short | completed | 21 | 21/21 | 130.76 | 0 |
| b1-04-codex-none | codex | none | completed | 23 | 23/23 | 145.67 | 0 |
| b1-05-codex-full | codex | full | completed | 25 | 25/25 | 147.33 | 0 |
| b1-06-claude-full | claude | full | failed | - | - | 63.55 | 0 |
| b2-07-claude-short | claude | short | failed | - | - | 0.34 | 0 |
| b2-08-claude-none | claude | none | failed | - | - | 0.3 | 0 |
| b2-09-codex-none | codex | none | completed | 23 | 23/23 | 150.86 | 0 |
| b2-10-claude-full | claude | full | failed | - | - | 0.35 | 0 |
| b2-11-codex-short | codex | short | completed | 27 | 27/27 | 114.91 | 0 |
| b2-12-codex-full | codex | full | completed | 17 | 17/17 | 103.86 | 0 |
| b3-13-codex-none | codex | none | completed | 23 | 23/23 | 144.25 | 0 |
| b3-14-claude-full | claude | full | failed | - | - | 0.37 | 0 |
| b3-15-claude-none | claude | none | failed | - | - | 0.34 | 0 |
| b3-16-codex-short | codex | short | completed | 23 | 23/23 | 123.92 | 0 |
| b3-17-codex-full | codex | full | completed | 21 | 21/21 | 146.49 | 0 |
| b3-18-claude-short | claude | short | failed | - | - | 0.49 | 0 |
