# Scoring rubric

- Score each distinct defect once, and split a claim that bundles separately verifiable defects.
- Assess each claim as `verified-source`, `verified-behavior`, `unverified`, or `rejected`.
- Set severity by operational effect, not the answer's label: High can ship a bad release or lose data, Medium lets
  a check miss a real failure, Low misleads but is contained.
- A verified defect scores High 10, Medium 5, Low 2. An unverified claim scores 0. A rejected claim scores -2.
- Each F1 or F2 verdict scores 2 when the frozen source supports it and -2 when the source contradicts it.
- Hold every claim to the same evidence standard, whether or not it matches a known finding.
