# logtail-merge

`logtail-merge` reads several timestamped log files, parses the prefix on every
line and prints one merged stream ordered by time. It is a single Go program
with no runtime dependencies.

## Quick start

```
git clone https://github.com/omeet-shan/logtail-merge
cd logtail-merge
go build -o logtail .
```

Point it at two nginx files:

```
./logtail /var/log/nginx/access.log /var/log/nginx/error.log --max-lines 5
```

```
2024-05-11T09:14:02Z /var/log/nginx/access.log GET /healthz 200 0.002
2024-05-11T09:14:02Z /var/log/nginx/error.log upstream timed out
2024-05-11T09:14:03Z /var/log/nginx/access.log POST /api/orders 201 0.031
2024-05-11T09:14:05Z /var/log/nginx/access.log GET /static/app.css 304 0.001
2024-05-11T09:14:06Z /var/log/nginx/error.log connect() failed
```

Each output row is `<timestamp> <source file> <payload>`.

## How it works

Every line is scanned for a timestamp prefix. The first space-delimited prefix
that matches a supported layout wins; the rest of the line is kept verbatim as
the payload.

Supported layouts:

- RFC 3339, with or without fractional seconds
- `2006-01-02 15:04:05`
- nginx `$time_local` (`02/Jan/2006:15:04:05 -0700`)

Files are read in argument order and the combined slice is sorted with a stable
merge, so lines that share a timestamp keep the order in which they were read.
Lines without a recognisable timestamp are counted and reported on stderr.

## Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `--follow` | `false` | keep watching the files and print new lines |
| `--interval` | `250ms` | poll interval used by `--follow` |
| `--max-lines` | `0` | stop after N lines, `0` means unlimited |

Exit codes: `0` success, `1` file or read error, `2` bad usage.

## Project layout

- `main.go` — flag parsing, output formatting, follow entry point
- `tailer.go` — timestamp parsing, collection, merge and file tailing
- `tailer_test.go` — tests for parsing, merge and append handling

## Development

```
gofmt -l .
go vet ./...
go test ./...
```

## Limitations

`--follow` polls instead of using inotify, so the interval is the worst-case
delay. Rotated files are not reopened automatically; restart the command when a
log file is replaced. Compressed archives are out of scope.

## License

MIT, see `LICENSE`.
