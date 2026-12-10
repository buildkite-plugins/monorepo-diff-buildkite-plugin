# Contributing

Thank you for your interest in contributing to this project!

Before opening a pull request, please review and follow the guidelines outlined in this document. Additionally, be sure to read our [Code of Conduct](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/blob/main/CODE_OF_CONDUCT.md) to understand expected behavior within the project.

If you plan to submit a pull request, we ask that you first create an [issue](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/issues). For new features or modifications to existing functionality, please start a discussion with the maintainers. For straightforward bug fixes, an issue is enough without a preliminary discussion.

## Developing

To get started with development:

- [Install Go](https://golang.org/doc/install).
- Ensure you have `make` installed, as this project uses a Makefile.
- Fork this repository and clone your fork locally.
- Make your changes (see [Formatting](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/blob/main/CONTRIBUTING.md#formatting)) and commit to your fork. Use [Conventional Commits](https://www.conventionalcommits.org/) style for commit messages.
- Add relevant unit tests (see [Testing](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/blob/main/CONTRIBUTING.md#testing)) for your changes.
- Update documentation if necessary.
- Open a pull request, a maintainer will assist in reviewing the pull request
- After review and approval, a maintainer will merge your pull request and create a release (see [Releasing](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/blob/main/CONTRIBUTING.md#releasing)).

## Testing

All changes must be unit tested, and test coverage should meet the project's minimum threshold of 73%. Run `make test` to execute all tests and generate coverage reports before submitting a pull request.

Changes to `hooks/` or `.buildkite/tag.sh` also need [bats](https://github.com/bats-core/bats-core) tests in `tests/`. Run them with `docker compose run --rm tests`. CI runs them in the **Plugin tests** step, and a failure there blocks releases.

## Formatting

Please format all code with `gofmt` using the latest version of Go and ensure it passes `go vet`. Additionally, the plugin must be linted with the [buildkite-plugin-linter](https://github.com/buildkite-plugins/buildkite-plugin-linter).

## Releasing

Releases are cut from `main` by CI. `.buildkite/tag.sh` computes the new version from the latest tag. A patch release bumps the last number, for example v1.12.1 to v1.12.2. A minor release bumps the middle number and resets the last, for example v1.12.1 to v1.13.0. Work out the new version before you start, because the release prep PR must use it.

1. Open a release prep PR. In [README.md](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/blob/main/README.md), update every `monorepo-diff#vX.Y.Z` reference to the new version. In [CHANGELOG.md](https://github.com/buildkite-plugins/monorepo-diff-buildkite-plugin/blob/main/CHANGELOG.md), move the `[Unreleased]` entries into a new version section with a compare link from the previous tag and the release date.
2. Merge the PR and wait for its `main` build to pass.
3. On that `main` build, unblock **Create a release?** and select Patch or Minor. Only the `support` and `deploy` teams can unblock it. The **Pushing a tag to release** step then pushes the tag. It refuses to tag if any README example still references another version.
4. If **Pushing a tag to release** fails, fix the cause in a new PR and unblock the release on that PR's `main` build.
5. The tag triggers the release pipeline, which lints, tests, builds, and publishes the GitHub release with binaries.
6. The GitHub release notes are generated from PR titles. Edit the release to call out any behavior change.

Major releases are not automated. Follow steps 1 and 2, then tag the merge commit and push the tag yourself.
