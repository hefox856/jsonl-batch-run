# jsonl-batch-run

`batchrun` executes a command over a JSONL job file with a bounded worker pool. Each non-empty line is a JSON object with `id`, optional `args`, `env`, and `stdin`; results are emitted as JSONL in input order.

```sh
batchrun jobs.jsonl --concurrency 4 -- sh profile.sh
```

Jobs run with the process environment overlaid by the job's `env` map. A nonzero job exit is reported in `exit_code` and makes the CLI exit nonzero after all results are written.
`--timeout` accepts a Go duration such as `30s`.
