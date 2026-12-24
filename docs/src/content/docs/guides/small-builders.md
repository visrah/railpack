---
title: Building on a Small BuildKit Daemon
description: Settings for running builds when the BuildKit daemon is limited to about 0.5 CPU and 512MB of memory
---

When the BuildKit daemon runs in a container with a hard CPU and memory limit,
every build step shares that budget with the daemon itself. Most build tools
size their worker pools from the host core count, so by default several heavy
processes can run at once and the kernel kills one of them.

## Run the daemon with matching settings

Cap the daemon, turn swap off so failures are reproducible, and run one build
operation at a time:

```bash
docker run --rm --privileged -d --name buildkit \
  --cpus=0.5 --memory=512m --memory-swap=512m \
  -e GOMEMLIMIT=350MiB \
  -v ./buildkitd.toml:/etc/buildkit/buildkitd.toml:ro \
  moby/buildkit:latest --config /etc/buildkit/buildkitd.toml
```

```toml title="buildkitd.toml"
[worker.oci]
  max-parallelism = 1
```

`max-parallelism` limits how many RUN, file and source operations run at once
across all builds on the daemon. Railpack plans often contain independent steps
(for example `build` and `prune`, or the runtime apt install next to the
toolchain install), and without this setting they run side by side.

`GOMEMLIMIT` is a soft limit for the daemon's own Go runtime. It does not stop a
build step from exceeding the container limit.

Peak memory of the container after a build:

```bash
docker exec buildkit cat /sys/fs/cgroup/memory.peak
```

That file exists on cgroup v2. On cgroup v1 read
`/sys/fs/cgroup/memory/memory.max_usage_in_bytes`. Both include page cache.

## Shared daemons

Memory is shared by every build on the daemon. If the daemon is killed, all
running builds fail, so leave headroom above the peak of the builds that
`max-parallelism` allows at once.

BuildKit's default garbage collection removes cache mounts and source uploads
that have been idle for 48 hours once they exceed 512MB, so projects that
deploy rarely rebuild from cold. Set a policy that matches the disk:

```toml title="buildkitd.toml"
[worker.oci]
  gc = true
  reservedSpace = "20GB"
  maxUsedSpace = "60GB"
  minFreeSpace = "10GB"

  [[worker.oci.gcpolicy]]
    all = true
    keepDuration = "720h"
    maxUsedSpace = "60GB"
```

## Cap build parallelism

Set `RAILPACK_LOW_RESOURCE=1` to run build tools with one job each:

```bash
railpack build --env RAILPACK_LOW_RESOURCE=1 .
```

This sets mise `jobs = 1` in the generated `mise.toml`, and on every command
step it sets `MAKEFLAGS`, `CARGO_BUILD_JOBS`, `CMAKE_BUILD_PARALLEL_LEVEL`,
`GOFLAGS=-p=1`, `UV_CONCURRENT_BUILDS`, `UV_CONCURRENT_INSTALLS`,
`UV_CONCURRENT_DOWNLOADS`, `BUNDLE_JOBS`, `NPM_CONFIG_MAXSOCKETS`,
`IPE_PROCESSOR_COUNT` (PHP extension compiles) and `COMPOSER_MAX_PARALLEL_HTTP`. Values you set in `railpack.json`
steps are kept. Builds are slower on hosts that have spare cores.

Variables of steps that feed the final image are also present in the final image environment.

Rust release builds are the closest to the limit. Cargo starts several compilers
at once, which for a Rocket app peaked at about 800MB of process memory on a
1GB daemon, enough to get the daemon killed now and then. With
`RAILPACK_LOW_RESOURCE=1` Cargo compiles one crate at a time: the peak was about
520MB, and the build was also faster on 1 CPU.

## Limit memory of specific tools

Railpack does not set memory limits for you because the right value depends on
the app. Set them per step in `railpack.json`:

```json title="railpack.json"
{
  "steps": {
    "build": {
      "variables": {
        "NODE_OPTIONS": "--max-old-space-size=256"
      }
    }
  }
}
```

Node sizes its default heap from the memory it can see in its own cgroup. Inside
a BuildKit step that can be the host memory rather than the daemon limit, so
the process grows until the kernel kills it. If the `build` step feeds the final
image, as it does for most providers, this setting also applies when the app
starts.

## Toolchains that compile from source

Compiling a language runtime at 0.5 CPU takes a very long time, and the compile
can exceed the memory limit. Check the build log for these:

- Erlang (Elixir and Gleam) is built from source with kerl unless mise finds a
  precompiled build for the builder's operating system.
- Ruby versions without a precompiled build compile from source. Builds for 3.1
  and older were not found when checked; 3.2 and newer were.
- Native Node addons and Python source distributions compile during install.
