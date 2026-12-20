# Measurements

## Pass/fail table (written Day 1, 2026-12-21, before any trace was analysed; FROZEN)

Copied from HANDOFF.md section 8. Do not edit thresholds after seeing results.

| Criterion | Definition | Pass | Fail and stop | Result |
| --- | --- | --- | --- | --- |
| Noise | 5 benign projects, same lockfile rerun 5 times; run 1 vs runs 2 to 5 = 20 pairs; pair is clean if the delta is empty after normalization | >= 19 of 20 pairs empty | < 18 of 20 pairs empty | not measured |
| Detection | 5 malicious fixtures; each must surface exactly the injected fact | >= 4 of 5 | < 3 of 5 | not measured |
| False flags | 20 benign bumps flagged after the noise floor | <= 2 of 20 | > 5 of 20 | not measured |
| Coverage | sampled projects whose tests run fully offline | >= 50% | < 50% | not measured |

Spike passes only if all four pass.

Iteration rule: with 3 to 5 false flags, or 18 of 20 clean noise pairs, one 2-day normalizer iteration is allowed, then the table is re-run once. After a fail, build nothing further and write down what was learned.

Flag rule: a fact is reported only if it is absent from every old-lockfile run and present in every new-lockfile run.

## Benign bump list

(filled in below on Day 1)
