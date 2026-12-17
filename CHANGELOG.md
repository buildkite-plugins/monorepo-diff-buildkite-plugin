# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed
* Forward previously ignored command and trigger step attributes to Buildkite.
* Normalize `id` and `identifier` to `key` for step matching. Specifying multiple key aliases on a step now returns an error.
* Preserve additional group attributes when generating groups with an explicit `steps` list.

## [v1.13.0](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/compare/v1.12.1...v1.13.0) (2026-12-10)

### Changed
* Migrate `regex_paths` matching to github.com/dlclark/regexp2 v2 and include the pattern and file in regex match errors [#240](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/240) ([petetomasik](https://github.com/petetomasik))
  * regexp2 v2 limits each match's backtracking stack to 100,000 slots. A `regex_paths` pattern that exceeds it now fails the pipeline upload with `regexp2: maximum backtracking stack size exceeded`. Only patterns that check many lookarounds at every character of a very long path can reach this limit. Common patterns such as `.*`, character classes, and anchored lookaheads are unaffected.
  * regexp2 v2 also accepts syntax that v1 rejected, such as `\Q...\E` literal quoting and possessive quantifiers.
* Update module github.com/bmatcuk/doublestar/v4 to v4.10.7 [#223](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/223) [#230](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/230) [#236](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/236) ([renovate[bot]](https://github.com/apps/renovate))
* Update go toolchain directive to v1.27.4 [#232](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/232) ([renovate[bot]](https://github.com/apps/renovate))
* Update goreleaser/goreleaser Docker tag to v2.20.5 [#229](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/229) [#233](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/233) [#234](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/234) [#238](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/238) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin aws-assume-role-with-web-identity to v1.8.2 [#228](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/228) [#231](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/231) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin plugin-linter to v4.1.0 [#227](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/227) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin ossf-scorecard to v1.2.0 [#235](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/235) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin docker to v5.15.0 [#237](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/237) ([renovate[bot]](https://github.com/apps/renovate))

## [v1.12.1](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/compare/v1.12.0...v1.12.1) (2026-10-21)

### Changed
* Remove unconditional allow_build block from CI [#222](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/222) ([scadu](https://github.com/scadu))
* Update buildkite plugin plugin-linter to v4 [#224](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/224) ([renovate[bot]](https://github.com/apps/renovate))
* Update go toolchain directive to v1.27.3 [#225](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/225) ([renovate[bot]](https://github.com/apps/renovate))

## [v1.12.0](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/compare/v1.11.2...v1.12.0) (2026-10-09)

### Added
* Add `skip_on_no_changes` to emit unmatched steps with a `skip` reason instead of omitting them, so `depends_on` references to them still resolve [#192](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/192) ([Megh03](https://github.com/Megh03))

### Fixed
* Accept the array form and non-string values for step `agents` [#214](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/214) ([petetomasik](https://github.com/petetomasik))
* Lowercase `uname -s` output before building the checksum lookup key [#198](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/198) ([nickv2002](https://github.com/nickv2002))

### Changed
* Restrict the release unblock step to allowed teams [#208](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/208) ([stephanieatte](https://github.com/stephanieatte))
* Group Go updates across go.mod and tests/Dockerfile [#217](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/217) ([scadu](https://github.com/scadu))
* Update module github.com/sirupsen/logrus to v1.10.2 [#205](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/205) ([renovate[bot]](https://github.com/apps/renovate))
* Update module github.com/bmatcuk/doublestar/v4 to v4.10.2 [#211](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/211) ([renovate[bot]](https://github.com/apps/renovate))
* Update go-toolchain [#218](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/218) ([renovate[bot]](https://github.com/apps/renovate))
* Update goreleaser/goreleaser Docker tag to v2.18.3 [#219](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/219) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin artifacts to v1.11.0 [#212](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/212) [#216](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/216) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin aws-assume-role-with-web-identity to v1.8.0 [#215](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/215) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin secrets to v2.6.0 [#210](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/210) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin ossf-scorecard to v1.1.0 [#209](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/209) ([renovate[bot]](https://github.com/apps/renovate))

## [v1.11.2](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/compare/v1.11.1...v1.11.2) (2026-08-24)

### Fixed
* Include plugins in `hasAction()` so plugin-only steps are not skipped [#173](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/173) ([Tolsee](https://github.com/Tolsee))

## [v1.11.1](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/compare/v1.11.0...v1.11.1) (2026-08-10)

### Added
* Support `matrix` step attribute as a pass-through to the generated pipeline YAML [#195](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/195) ([Damilola-obasa](https://github.com/Damilola-obasa))
* Allow `config` to be a list of step configs, each becoming an independent generated step [#195](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/195) ([Damilola-obasa](https://github.com/Damilola-obasa))

### Changed
* Update actions/setup-go action to v7 [#193](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/193) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin docker to v5.14.0 [#191](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/191) ([renovate[bot]](https://github.com/apps/renovate))
* Update actions/checkout action to v7 [#183](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/183) ([renovate[bot]](https://github.com/apps/renovate))
* Update go toolchain directive to v1.26.5 [#190](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/190) ([renovate[bot]](https://github.com/apps/renovate))

## [v1.11.0](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/compare/v1.10.0...v1.11.0) (2026-07-03)

### Added
* Add regex support to path matching via `regex_paths` flag [#177](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/177) ([Megh03](https://github.com/Megh03))
* Propagate group step attributes to generated pipeline YAML [#180](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/180) ([Megh03](https://github.com/Megh03))

### Changed
* Update go toolchain directive to v1.26.4 [#178](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/178) ([renovate[bot]](https://github.com/apps/renovate))
* Update module github.com/dlclark/regexp2 to v2 [#179](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/179) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin secrets to v2.3.0 [#184](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/184) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin secrets to v2.4.0 [#185](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/185) ([renovate[bot]](https://github.com/apps/renovate))

## [v1.10.0](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/compare/v1.9.1...v1.10.0) (2026-05-22)

### Added
* Add `retry` field support to step configuration [#167](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/167) ([ValentinLevitov](https://github.com/ValentinLevitov))
* Support `key` attribute on group steps [#169](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/169) ([JonCubed](https://github.com/JonCubed))

### Changed
* Update tests to validate generated pipeline using pipeline upload dry run command [#134](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/134) ([nsuma8989](https://github.com/nsuma8989))
* Update buildkite plugin secrets to v2.1.0 [#165](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/165) ([renovate[bot]](https://github.com/apps/renovate))
* Update buildkite plugin secrets to v2.2.0 [#175](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/175) ([renovate[bot]](https://github.com/apps/renovate))
* Update dependency go to v1.26.1 [#166](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/166) ([renovate[bot]](https://github.com/apps/renovate))
* Update dependency go to v1.26.2 [#168](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/168) ([renovate[bot]](https://github.com/apps/renovate))
* Update go toolchain directive to v1.26.3 [#174](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/174) ([renovate[bot]](https://github.com/apps/renovate))

## [v1.9.1](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/compare/v1.9.0...v1.9.1) (2026-03-02)

### Fixed
* Support whitespaces in filenames [#162](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/162) ([siredmar](https://github.com/siredmar))

### Added
* Improve diff() logic, extend tests [#163](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/163) ([petetomasik](https://github.com/petetomasik))

### Changed
* Update goreleaser/goreleaser-action action to v7 [#161](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/161) ([renovate[bot]](https://github.com/apps/renovate))
* Update dependency go to v1.26.0 [#160](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/160) ([renovate[bot]](https://github.com/apps/renovate))

## [v1.9.0]

### Added
* Add step validation to skip invalid configurations with helpful warnings (#158)
* Add SHA256 checksum verification for downloaded binaries (#155)
* Add map format support for env configuration with null literal support for reading from OS environment (#154)
* Preserve and display plugins defined within command steps in README documentation (#157)

### Fixed
* Fix notify processing in group steps (#156)

## [v1.8.0]

### Added
* Accept both `artifact_paths` (preferred) and `artifacts` (alternative) field names in plugin configuration for backward compatibility (#151)
* Keep the binary in the plugin directory instead of build directory (#135)

### Changed
* Update module github.com/bmatcuk/doublestar/v4 to v4.10.0 (#150)
* Update dependency go to v1.25.7 (#152)
* Update module github.com/sirupsen/logrus to v1.9.4 (#146)
* Update dependency go to v1.25.6 (#147)
* Update buildkite plugin secrets to v2 (#149)

### Fixed
* Fix `artifact_paths` field being ignored when specified in plugin configuration (#151)
* Have `download: false` respect `binary_folder` configuration (#148)

## [v1.7.0]

### Added
* Add support for `secrets` field in step configuration (#137)

## [v1.6.2]

### Fixed
* Fix env parsing of complex values with equals signs (#141)

### Changed
* Update versions in README (#142)

## [v1.6.1]

### Added
* Add `download` configuration option to support pre-installed binaries (#130)
* Add retry logic for binary download to handle transient network issues (#138)

## [v1.6.0]

### Added
* Add support for `key` in watch config steps by @toadzky in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/133

### Changed
* Perform an update check instead of downloading the binary every run by @JanSF in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/127

## [v1.5.2]

### Added
* Add support for `depends_on` in step definitions by @jasonwbarnett in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/123

### Changed
* Perform an update check instead of downloading the binary every run by @JanSF in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/122
* Revert the update check change by @pzeballos in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/126
* Maintenance updates to Go/tooling dependencies by @renovate[bot]

### Fixed
* Fix unicode handling in git diff output by @scadu in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/131

## [v1.5.1]

### Fixed
* Fix nested envs parsing as rawenv by @mcncl in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/108

## [v1.5.0]

### Added
* Add env and metadata attributes to steps by @jykingston in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/74
* Add compatibility table by @mcncl in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/81
* Add OSSF scanning by @mcncl in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/90
* Add support for conditionals (`if`) in steps by @jasonwbarnett in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/92

## [v1.4.0]

### Added
* Preserve `plugins:` blocks in watched steps by @dstrates in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/50
* Support `branches` in steps by @toote in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/52
* Support multiple steps by @toote in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/53
* Add `except_path` functionality by @lswith in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/72

### Changed
* Reconfigure tests and remove BATS by @petetomasik in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/48
* Update dependencies by @toote in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/73
* Remove pull request action by @pzeballos in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/70
* Update broken link to original author by @adikari in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/49

## [v1.3.0]

### Fixed
* Use regex for version matching by @petetomasik in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/45

### Changed
* Update release version by @pzeballos in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/39
* Contribution docs by @stephanieatte in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/36
* Update README for v1.3.0 by @petetomasik in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/46

## [v1.2.0]

### Fixed
* Fix typo in README.md by @greenled in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/37

### Changed
* External contributions by @toote in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/35
* feat: add `skip_path` option in `watch` by @jamietanna in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/27
* Default config structure by @toote in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/38

## [v1.1.0]

### Fixed
* Updates to CI, testing and bug fixes by @pzeballos in #7
* Fix default env test by @sj26 in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/33

### Changed
* Skip pipeline upload when no steps by @stephanieatte in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/16
* Use a more portable shebang by @mcncl in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/25
* Support using default config on no path match by @mcncl in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/29
* Escape pipeline interpolation by @sj26 in https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/26

## [v1.0.1]

### Changed
* e6c92d3 Update command

## [v1.0.0]

### Changed
* Update to README.md  ([#1](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/pull/1)) @stephanieatte
