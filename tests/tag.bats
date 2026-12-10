#!/usr/bin/env bats

load "$BATS_PLUGIN_PATH/load.bash"

# Runs .buildkite/tag.sh against fixture READMEs. git, buildkite-agent, uname,
# curl, and the downloaded gh are stubbed, and every git call is logged so
# tests can assert whether a tag was created or pushed.

setup() {
  TAG_SH="$BATS_TEST_DIRNAME/../.buildkite/tag.sh"
  GIT_LOG="$BATS_TEST_TMPDIR/git.log"
  export GIT_LOG
  export RELEASE_TYPE=minor
  export BUILDKITE_COMMIT=abc1234

  mkdir -p "$BATS_TEST_TMPDIR/bin" "$BATS_TEST_TMPDIR/work"

  cat > "$BATS_TEST_TMPDIR/bin/buildkite-agent" <<'EOF'
#!/bin/sh
echo "$RELEASE_TYPE"
EOF

  # The latest tag is v1.13.0 and no other tag exists at origin.
  cat > "$BATS_TEST_TMPDIR/bin/git" <<'EOF'
#!/bin/sh
echo "$*" >> "$GIT_LOG"
case "$1" in
  describe) echo v1.13.0 ;;
  ls-remote) exit 2 ;;
esac
EOF

  cat > "$BATS_TEST_TMPDIR/bin/uname" <<'EOF'
#!/bin/sh
echo x86_64
EOF

  mkdir -p "$BATS_TEST_TMPDIR/gh/gh_2.57.0_linux_amd64/bin"
  printf '#!/bin/sh\nexit 0\n' > "$BATS_TEST_TMPDIR/gh/gh_2.57.0_linux_amd64/bin/gh"
  chmod +x "$BATS_TEST_TMPDIR/gh/gh_2.57.0_linux_amd64/bin/gh"
  tar czf "$BATS_TEST_TMPDIR/gh.tar.gz" -C "$BATS_TEST_TMPDIR/gh" gh_2.57.0_linux_amd64

  cat > "$BATS_TEST_TMPDIR/bin/curl" <<EOF
#!/bin/sh
cat "$BATS_TEST_TMPDIR/gh.tar.gz"
EOF

  chmod +x "$BATS_TEST_TMPDIR"/bin/*
  export PATH="$BATS_TEST_TMPDIR/bin:$PATH"
  cd "$BATS_TEST_TMPDIR/work" || return
}

readme() {
  for ref in "$@"; do
    printf 'steps:\n  - plugins:\n      - monorepo-diff#%s:\n          watch: []\n' "$ref"
  done > README.md
}

assert_not_tagged() {
  # An empty or missing log would pass the grep below without tag.sh running.
  assert_file_not_empty "$GIT_LOG"
  run grep -E '^(tag|push) ' "$GIT_LOG"
  assert_failure
}

@test "tags and pushes when every README example references the new version" {
  readme v1.14.0 v1.14.0

  run "$TAG_SH"

  assert_success
  assert_output --partial "New tag: v1.14.0"
  run cat "$GIT_LOG"
  assert_line "tag v1.14.0"
  assert_line "push origin v1.14.0"
}

@test "refuses to tag when README examples reference the previous version" {
  readme v1.13.0 v1.13.0

  run "$TAG_SH"

  assert_failure
  assert_output --partial "README.md examples must reference monorepo-diff#v1.14.0 before releasing"
  assert_line "monorepo-diff#v1.13.0"
  assert_not_tagged
}

@test "refuses to tag when one README example was missed" {
  readme v1.14.0 v1.12.1 v1.14.0

  run "$TAG_SH"

  assert_failure
  assert_line "monorepo-diff#v1.12.1"
  refute_line "monorepo-diff#v1.14.0"
  assert_not_tagged
}

@test "refuses to tag when README examples use refs the linter rejects" {
  readme v1.14.0 v1.14.0-rc1 main

  run "$TAG_SH"

  assert_failure
  assert_line "monorepo-diff#v1.14.0-rc1"
  assert_line "monorepo-diff#main"
  assert_not_tagged
}

@test "refuses to tag when README has no examples" {
  printf 'No examples, but prose mentions monorepo-diff#v1.14.0 here.\n' > README.md

  run "$TAG_SH"

  assert_failure
  assert_output --partial "README.md examples must reference monorepo-diff#v1.14.0 before releasing"
  assert_not_tagged
}

@test "ignores prose mentions of older versions without a trailing colon" {
  readme v1.14.0
  printf 'Since monorepo-diff#v1.5.0 this works.\n' >> README.md

  run "$TAG_SH"

  assert_success
  run cat "$GIT_LOG"
  assert_line "tag v1.14.0"
}
