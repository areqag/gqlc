# Changelog

## [0.1.1](https://github.com/chibidi-io/gqlc/compare/v0.1.0...v0.1.1) (2026-12-06)


### Features

* **gql:** area AGGL — aggregates, property reference, path, list and record values ([#3226](https://github.com/chibidi-io/gqlc/issues/3226)) ([e660999](https://github.com/chibidi-io/gqlc/commit/e6609995d4bc7195256be9139f6ea90f1261b6b4))
* **gql:** area BNUM — boolean and numeric value expressions and functions ([#3239](https://github.com/chibidi-io/gqlc/issues/3239)) ([f20cae0](https://github.com/chibidi-io/gqlc/commit/f20cae001249d0b6a1b9cb0e34897b80c49ee6b0))
* **gql:** area CAT — schema and graph statements, graph, binding table and procedure references ([#3208](https://github.com/chibidi-io/gqlc/issues/3208)) ([aaeda3a](https://github.com/chibidi-io/gqlc/commit/aaeda3a04b9000aa84dc60b30e4cf84d724bc641))
* **gql:** area EDGE parses edge type specifications (18.3) ([#3223](https://github.com/chibidi-io/gqlc/issues/3223)) ([95ed0d2](https://github.com/chibidi-io/gqlc/commit/95ed0d2780ba5c2b18f7d380ef086e145a142e84))
* **gql:** area PAT — graph patterns, path patterns, element and edge patterns ([#3204](https://github.com/chibidi-io/gqlc/issues/3204)) ([f7a5e58](https://github.com/chibidi-io/gqlc/commit/f7a5e5838ee33587fd33c992cf74a7982d6560b0))
* **gql:** area PROC, procedure and statement structure and variable definitions ([#3213](https://github.com/chibidi-io/gqlc/issues/3213)) ([0e3520e](https://github.com/chibidi-io/gqlc/commit/0e3520e4d959186c86458bca8c84a7d5c25b00c6))
* **gql:** area PROG, session and transaction commands ([#3219](https://github.com/chibidi-io/gqlc/issues/3219)) ([8dcb742](https://github.com/chibidi-io/gqlc/commit/8dcb742364027cb5be5ede51d956175d35d3771c))
* **gql:** area QLIN, composite and linear query statements and their clauses ([#3218](https://github.com/chibidi-io/gqlc/issues/3218)) ([d784cdd](https://github.com/chibidi-io/gqlc/commit/d784cdda42e61b02f85536c8342dd75a32f8de33))
* **gql:** area REF — schema, directory, parent and graph type references ([#3207](https://github.com/chibidi-io/gqlc/issues/3207)) ([de29c23](https://github.com/chibidi-io/gqlc/commit/de29c23913c109accbc48ca670e32fe274ad33a7))
* **gql:** area STR — character and byte string expressions and functions ([#3243](https://github.com/chibidi-io/gqlc/issues/3243)) ([d840b71](https://github.com/chibidi-io/gqlc/commit/d840b71fce7a81cdadb003e45e5d2c8365002f8f))
* **gql:** area TEMP — datetime and duration value expressions and functions ([#3249](https://github.com/chibidi-io/gqlc/issues/3249)) ([8f5f762](https://github.com/chibidi-io/gqlc/commit/8f5f76267b03b48cbe749bafd32fe8c9abf38b16))
* **gql:** area VCON, constructed, dynamic union and reference value types ([#3236](https://github.com/chibidi-io/gqlc/issues/3236)) ([ed170f5](https://github.com/chibidi-io/gqlc/commit/ed170f5ac7bc82f105b7dcf1332c47a79c6fd9fc))
* **gql:** area VEXP — value expression core, primaries, CASE, CAST ([#3251](https://github.com/chibidi-io/gqlc/issues/3251)) ([e3c24a1](https://github.com/chibidi-io/gqlc/commit/e3c24a1f3250c81606b38231eabeded30d82ab1d))
* **gql:** area VPRE, the predefined value types and UUID/VECTOR ([#3220](https://github.com/chibidi-io/gqlc/issues/3220)) ([4874187](https://github.com/chibidi-io/gqlc/commit/4874187467853dd02949115a8ed258bef10a1920))
* **gql:** foundation of the hand-written ISO GQL parser ([#3187](https://github.com/chibidi-io/gqlc/issues/3187)) ([e763b49](https://github.com/chibidi-io/gqlc/commit/e763b494344dd0c6d21ee3286b6b91f17f98b20c))
* **gql:** label expressions, quantifiers and simplified path patterns (area LBLQ) ([#3224](https://github.com/chibidi-io/gqlc/issues/3224)) ([68f3bb4](https://github.com/chibidi-io/gqlc/commit/68f3bb474f214cabc64bd38ac65bf35cff284514))
* **gql:** lower the ISO parser's tree into schema.Schema behind a switch, with a differential test against ANTLR ([#3262](https://github.com/chibidi-io/gqlc/issues/3262)) ([671ce7f](https://github.com/chibidi-io/gqlc/commit/671ce7ff8e9d0a04b1c2ab1a295515904e0189bf))
* **gql:** parse area QRES — result statements, SELECT, procedure calls ([#3216](https://github.com/chibidi-io/gqlc/issues/3216)) ([3d34606](https://github.com/chibidi-io/gqlc/commit/3d3460684bc97e09f72e82f0b8d162c82b1ad8da))
* **gql:** parse graph type statements and nested graph type specifications ([#3203](https://github.com/chibidi-io/gqlc/issues/3203)) ([51b681d](https://github.com/chibidi-io/gqlc/commit/51b681d9315698361ceb5f14f8f7ec4844a7c317))
* **gql:** parse label set phrases and property types (area LABEL) ([#3214](https://github.com/chibidi-io/gqlc/issues/3214)) ([de7be2c](https://github.com/chibidi-io/gqlc/commit/de7be2c12a3a8b5b06d539bb74e4830055dcb68e))
* **gql:** parse node type specifications (ISO 18.2) ([#3222](https://github.com/chibidi-io/gqlc/issues/3222)) ([e3cde0f](https://github.com/chibidi-io/gqlc/commit/e3cde0fd0c15bcd9682a1d526345fb44b521d64c))
* **gql:** parse the data-modifying statements and insert graph patterns ([#3205](https://github.com/chibidi-io/gqlc/issues/3205)) ([26e2dd6](https://github.com/chibidi-io/gqlc/commit/26e2dd6328be5f6e991398ca08b855cc5a731fe4))
* **gql:** parse the literals (area LIT) ([#3229](https://github.com/chibidi-io/gqlc/issues/3229)) ([caccbfa](https://github.com/chibidi-io/gqlc/commit/caccbfa957168bfd4619ddb6f8864dfb90d9cc4b))
* **gql:** parse the search condition and every predicate (area PRED) ([#3228](https://github.com/chibidi-io/gqlc/issues/3228)) ([31c9896](https://github.com/chibidi-io/gqlc/commit/31c989628997031c48445f455bb3f8762c63a85f))


### Bug Fixes

* **gql:** DDL follow-ups batch A — one parent-reference lookahead, ../s, CREATE GRAPH /g gt ([#3258](https://github.com/chibidi-io/gqlc/issues/3258)) ([8dd7451](https://github.com/chibidi-io/gqlc/commit/8dd7451e4b11c3f317dc8753ae17825801f357b2))
* **gql:** DDL follow-ups batch B — NEST, VCON, VPRE, lexer, ast/doc.go ([#3270](https://github.com/chibidi-io/gqlc/issues/3270)) ([95ed2a5](https://github.com/chibidi-io/gqlc/commit/95ed2a51f504b83968dcc5e3cbba4c1e6833459f))
* **gql:** expression engine refuses ISO's non-monotone operand rules ([#3209](https://github.com/chibidi-io/gqlc/issues/3209)) ([a482aab](https://github.com/chibidi-io/gqlc/commit/a482aabd3217815af9fef01b457ce7a2e9448a7d))
* **gql:** foundation and gate follow-ups batch (keywords, brackets, overlaps, pending rows) ([#3275](https://github.com/chibidi-io/gqlc/issues/3275)) ([2a6aea9](https://github.com/chibidi-io/gqlc/commit/2a6aea9051ea182cdb2d2dceaa118ff36ebb4a3d))
* **gql:** hardening follow-ups — postfix list depth, exact fuzz error positions, nightly timing test ([#3279](https://github.com/chibidi-io/gqlc/issues/3279)) ([4ae3c28](https://github.com/chibidi-io/gqlc/commit/4ae3c282937a11025b1dcb9decc804b65b52fc18))
* **gql:** last follow-ups batch — LIT escapes and designators, EXISTS lookahead, ../s marker, CREATE GRAPH dispatch, exact PROG/PROC/DML rows ([#3286](https://github.com/chibidi-io/gqlc/issues/3286)) ([81df795](https://github.com/chibidi-io/gqlc/commit/81df795a0b83dc9653d9aeb30d03730e7bdc2c7c))
* **gql:** query follow-ups batch A — parenthesized operands, (a).b, "x" literal, primary-rule overlaps ([#3278](https://github.com/chibidi-io/gqlc/issues/3278)) ([0b2cb64](https://github.com/chibidi-io/gqlc/commit/0b2cb64d305bd9920a63e6a961238dc31a307023))
* **hooks:** verify-hooks-live falls back to flagless git hook run on git 2.43 ([#3170](https://github.com/chibidi-io/gqlc/issues/3170)) ([4bcee20](https://github.com/chibidi-io/gqlc/commit/4bcee200c529fc829b98b55dda8ac1cddddc9387))
* **resolver:** UNION widens nullability across branches instead of refusing ([#3151](https://github.com/chibidi-io/gqlc/issues/3151)) ([62abf5d](https://github.com/chibidi-io/gqlc/commit/62abf5d7688c7e8f399071badea7e96c6198e555))

## 0.1.0 (2026-12-06)


### Features

* **release:** release-please releases and a conventional PR-title check ([#3148](https://github.com/chibidi-io/gqlc/issues/3148)) ([ba43e41](https://github.com/chibidi-io/gqlc/commit/ba43e416a3c013699e67c98a01b2bf844bd24115))


### Bug Fixes

* **release:** add CHANGELOG.md and declare it a non-spec root doc ([#3150](https://github.com/chibidi-io/gqlc/issues/3150)) ([5f65e90](https://github.com/chibidi-io/gqlc/commit/5f65e902800d035bd61e7d5207ec41c30a61db1c))

## Changelog
