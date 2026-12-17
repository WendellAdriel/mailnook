# Performance

- [Results](#results)
- [What the benchmark measures](#what-the-benchmark-measures)
- [Where Mailpit does better](#where-mailpit-does-better)
- [Running the benchmarks](#running-the-benchmarks)

## Results

Mailnook shows a new message in about half the time Mailpit takes, and it starts a little faster. With mail in memory, its default, it takes more messages per second than Mailpit from 1 and 10 senders. Mailpit takes more from 50 senders, and it uses less memory and a smaller binary.

![Messages per second](/benchmarks/throughput.svg)

![Delay before a message shows up](/benchmarks/delay.svg)

![Memory, start time and binary size](/benchmarks/footprint.svg)

These results come from a Linux machine with 2 CPUs, Mailnook v0.1.0 built with Go 1.27.5, and Mailpit v1.35.1. Mailpit stores mail on disk, so Mailnook runs twice: with mail in memory, as it starts by default, and with a storage folder, which is the even comparison.

| Measure | Mailnook in memory | Mailnook on disk | Mailpit |
| --- | ---: | ---: | ---: |
| Messages per second, 1 sender | 1,408 | 1,242 | 1,126 |
| Messages per second, 10 senders | 2,617 | 1,230 | 2,219 |
| Messages per second, 50 senders | 2,066 | 1,372 | 2,459 |
| Delay before a message shows up | 0.4 ms | 0.5 ms | 1.1 ms |
| Memory with 10,000 messages | 117 MB | 47 MB | 32 MB |
| Start time | 16 ms | 19 ms | 22 ms |
| Binary size | 40 MB | 40 MB | 28 MB |

## What the benchmark measures

Each tool starts fresh in an empty folder. Every message is the same multipart order email of about 1.5 KB, with a text and an HTML part.

- **Messages per second** sends 2,000 messages over SMTP from 1, 10 and 50 senders at once, each sender on its own connection, and divides by the time until the last one is accepted.
- **Delay** sends 50 messages one at a time and measures from the SMTP server accepting each one until the tool's API lists it as the newest message. Both tools get the same call: a list of one message.
- **Memory** reads the process's resident memory from Linux after 10,000 messages arrive, with each tool set to keep them all.
- **Start time** runs from launching the binary until both its SMTP and web ports answer.
- **Binary size** is the release build for Linux on amd64.

The benchmark runs three times. The table and charts show the median of the three runs, so one noisy run doesn't skew them.

## Where Mailpit does better

With 50 senders, Mailpit takes about 20% more messages per second than Mailnook in memory. On disk, Mailnook trails at 10 and 50 senders too, since every message waits for its turn to write to SQLite.

Mailnook in memory holds every message in an in-memory SQLite database, so 10,000 messages take 117 MB. On disk, it takes 47 MB, against Mailpit's 32 MB. Set a [storage folder](/guide/inboxes#keeping-mail) when you keep many messages around.

The binary is 40 MB, against Mailpit's 28 MB, because it carries the terminal UI and the Laravel Go web stack.

## Running the benchmarks

The benchmarks live in the repository's `benchmarks` directory. `run.sh` downloads Mailpit, builds Mailnook, runs three rounds, and redraws the cards in `art/` and `docs/public/benchmarks/`. It needs Go and Linux, which reports each process's memory:

```shell
./benchmarks/run.sh
```
