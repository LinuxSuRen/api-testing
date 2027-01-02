# Deterministic test plans

The `plan` command records the local inputs needed to replay a test run. The
first manifest version is intentionally small and uses only JSON and the Go
standard library. It does not require an AI provider or a network service.

## Create a plan

```shell
atest plan create \
  --source sample/testsuite-gitlab.yaml \
  --output .atest/gitlab.plan.json \
  --name gitlab \
  --request-timeout 30s \
  --extension store-git@1.2.3#0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
```

The plan stores a relative source path and its SHA-256 digest. The digest makes
changes to the source explicit before replay starts.

Repeat `--extension` to snapshot extension metadata. Each value uses
`name[@version][#sha256]`. The optional digest pins the extension artifact that
was present when the plan was created.

## Validate a plan

```shell
atest plan validate .atest/gitlab.plan.json
```

Validation rejects unknown JSON fields, unsupported schema versions, missing
identifiers, malformed digests, and invalid request timeout values.

## Replay a plan

```shell
atest plan replay \
  .atest/gitlab.plan.json \
  --result .atest/gitlab.result.json
```

Replay verifies the source digest, passes the recorded request timeout to the
existing `atest run` path, and writes a result manifest with the plan digest,
run identifier, timestamps, environment, status, and an error when execution
fails. The source file must be local in this first version. Loading and
verifying extension capabilities at replay time is planned for a later schema
revision.

## Compatibility

The manifest schema is identified by `atest.dev/plan/v1`. New fields may be
added in a compatible revision. A reader must reject an unknown schema version
or unknown fields instead of silently changing the meaning of a run.
