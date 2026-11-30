# Phase 5 matching design

Use a selected local resume version and its latest immutable profile revision. Candidate settings are explicit and versioned. They never default from profile content. PostgreSQL stores content-addressed job listing revisions, extracted requirements, versioned score settings, durable runs and immutable results. The same-origin dashboard exposes a preferences form, recommendations, evidence, comparisons and run status.

Initial component weights are 35 mandatory skills, 15 preferred skills, 20 experience, 15 role/projects, 5 education, and 10 location/preferences. Each component records applicability, coverage, raw and effective weight. Genuinely inapplicable components are removed from the denominator. Unknown applicable inputs contribute zero and remain in the denominator. Unidentified requirements in incomplete or ambiguous descriptions remain unknown. The eligibility decision is independent. Confirmed mismatch requires a direct known strict preference conflict or explicit attested candidate fact and unambiguous requirement. Heuristic extraction cannot reject a candidate.

Reuse the existing Go API and PostgreSQL worker patterns. Avoid a cloud dependency. Evaluate the Phase 3 lexical skill vector against exact skill overlap before considering its use in ranking. Release gates include versioned evidence, deterministic rules, labeled ranking metrics, stale-read and restart checks, privacy tests, and live Compose API and UI verification.

## Scoring and eligibility

Each component averages its applicable observations on a 0–100 scale. Required and preferred skill groups use 100 for direct evidence, 35 for a conservative transferable relationship, and 0 for an inferred-only, ambiguous or unevidenced group. An observed exact skill in an OR group can satisfy that group once. The same group is counted once when repeated. Job text can list unfamiliar alternatives, so a recognized option can be matched without assuming the remaining options are absent.

The total is the weighted mean of applicable components, rounded to an integer. Effective weight is configured weight divided by the sum of applicable weights. Applicable unknowns keep their weight and reduce coverage. Coverage is the weighted fraction of resolved scoring observations. Confidence is coverage reduced for unreviewed profiles and capped when mandatory evidence is unresolved. Neither is a calibrated statistical estimate.

Resume experience uses the existing union of month intervals. It is a broad compatibility signal. For multiple mandatory duration clauses, the lowest alignment is used once. A documented duration alone cannot determine domain-specific eligibility. A known mismatch requires an explicit strict preference conflict grounded in reliable listing metadata or a direct user-confirmed fact such as a sponsorship need conflicting with an explicit denial. Certifications and qualifications can be supported by positive evidence, while unspecified or vague evidence remains unknown. Priority is a separate decision rule, and the default rank order is priority, compatibility, confidence, and canonical job UUID.

For local vector evaluation, the 128-slot skill-hash representation maps SQL and Redis to the same bucket. Their one-skill vectors have cosine similarity 1 while exact overlap is zero. The deterministic matcher therefore uses direct lexical evidence and does not add the hashed vector as another correlated score. The benchmark compares the weighted engine against scalar overlap on the same fixture.

The parser uses local rules and a small vocabulary. It retains job wording and uncertainty for review. English headings, simple numeric range units, common qualifications, and explicit location conditions are better supported than complex conditionals, irregular layouts or unfamiliar technologies. Compensation is compared only when the listing supplies a recognizable range and unambiguous currency. Job facts absent from the selected canonical listing stay unknown. Publication timestamps and status cannot create candidate qualifications.

## Synthetic evaluation

Three candidate queries each have five graded listings. Two jobs per query are labeled relevant at grade 2 or 3 and the top two expected IDs are declared in the fixture before scoring. The baseline counts distinct evidenced skill overlaps and breaks ties deterministically by fixture ID. The weighted rank uses the operational priority ordering. The evaluation tests alternate mandatory skills, missing requirements, stricter preferences, cross-domain titles, sponsorship and ambiguity. Revision and overlap-duration cases are exercised in database and prior resume regression tests.

| Model | Macro precision@3 | Macro recall@3 | Macro NDCG@3 |
|---|---:|---:|---:|
| Weighted plus separate priority | 0.667 | 1.000 | 1.000 |
| Skill overlap | 0.556 | 0.833 | 0.763 |

This is a small, hand-authored behavior dataset used to refine rules. It cannot establish production ranking quality, fairness or statistically significant lift. A future larger evaluation would need a new labeled held-out set.

## Performance

On the local Intel Core i3-1115G4, the final Go microbenchmark measured 166.3 µs per weighted score (6,752 B and 83 allocations), 97.5 µs for local extraction (2,951 B and 58 allocations), and 126.5 ns per cached-profile skill-overlap baseline (zero allocations). The benchmark excludes PostgreSQL, worker polling, and rendering. The worker reuses requirement extraction by job revision.
