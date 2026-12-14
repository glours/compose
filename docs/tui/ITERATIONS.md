# Phase 4 iterations

Each iteration picks the single highest-value UX gap, is written here **before** the
change, ships as one small commit, is verified (unit tests, teatest goldens at 80×24
and 200×50 plus resize, lint, VHS tape on a real stack) and scored on the 8-criterion
grid ([UX_PROPOSALS.md §1.7](UX_PROPOSALS.md)). The change is kept only when the
score improves; otherwise it is reverted and the reason is noted.

## Template

* **Gap**:
* **Hypothesis**:
* **Change**:
* **Verification**:
* **Grid before → after** (criterion: score):
* **Decision**: keep / revert (why)

## Baseline (design-time estimate, UX_PROPOSALS §5)

| 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | Σ |
|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| 5 | 3 | 1 | 4 | 4 | 5 | 5 | 4 | 31 |

Criterion 3 was 1 because J3 cost 7; with the marking fix (ARCHITECTURE.md) it is
Σ 14, worst journey 6 → 4.

## Iterations
