# sbx-go-sdk

[![Go 1.25](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go)](https://go.dev/)
[![sbx v0.56.0](https://img.shields.io/badge/sbx-v0.56.0-2496ED?logo=docker)](https://docs.docker.com/)
[![Go Reference](https://pkg.go.dev/badge/github.com/squall-chua/sbx-go-sdk.svg)](https://pkg.go.dev/github.com/squall-chua/sbx-go-sdk)

A Go SDK for automating **Docker Sandboxes** (`sbx`) — isolated micro-VM environments
provisioned for AI coding agents. Drive sandbox creation, command execution, interactive
agent sessions, file transfer, ports, templates, network policy, and the daemon itself,
all from Go.

```go
ctx := context.Background()

c, _ := client.New(ctx, client.WithAutoStart())                 // talk to (or start) sandboxd
sb, _ := sandbox.Create(ctx, c,                                 // provision a sandbox
    sandbox.WithAgent("claude"),
    sandbox.WithWorkspace("."),
)
defer sb.Remove(ctx, sandbox.WithForce())

code, out, _ := exec.Exec(ctx, sb,                              // run a command inside it
    []string{"claude", "-p", "summarise the repo"},
    exec.WithAutoStart(),
)
body, _ := io.ReadAll(out)
fmt.Printf("exit %d:\n%s", code, body)
```

---

## Contents

- [What is `sbx`?](#what-is-sbx)
- [Domain model](#domain-model) — the words this SDK uses, and why
- [How it works](#how-it-works) — hybrid REST + CLI transport
- [Set up `sbx`](#set-up-sbx-prerequisite) — install the CLI & daemon first
- [Install the SDK](#install-the-sdk)
- [Quick start](#quick-start)
- [Package map](#package-map)
- [Feature matrix](#feature-matrix) — what the SDK covers, and what it doesn't
- [Usage guide](#usage-guide)
  - [1. Connect to the daemon](#1-connect-to-the-daemon)
  - [2. Create a sandbox](#2-create-a-sandbox)
  - [3. List & inspect](#3-list--inspect)
  - [4. Lifecycle: start / stop / remove](#4-lifecycle-start--stop--remove)
  - [5. Exec commands](#5-exec-commands)
  - [6. Run an agent interactively](#6-run-an-agent-interactively)
  - [7. Copy files](#7-copy-files)
  - [8. Publish ports](#8-publish-ports)
  - [9. Templates](#9-templates)
  - [10. Network policy](#10-network-policy)
  - [11. Secrets](#11-secrets)
  - [12. Settings & SSH](#12-settings--ssh)
  - [13. Skills](#13-skills)
  - [14. Kits](#14-kits)
  - [15. MCP servers](#15-mcp-servers)
- [Error handling](#error-handling)
- [Runnable examples](#runnable-examples)
- [Agent skill](#agent-skill)
- [Version alignment](#version-alignment) — how the SDK tracks `sbx` releases
- [Known deviations & limitations](#known-deviations--limitations)

---

## What is `sbx`?

`sbx` (Docker Sandboxes) provisions disposable, isolated micro-VMs for AI coding agents
(`claude`, `codex`, `copilot`, `cursor`, `gemini`, `opencode`, `shell`, …). Each sandbox
mounts one or more host directories as workspaces, runs behind a network-egress proxy, and
is managed by a local background daemon, `sandboxd`.

`sbx` ships as a single binary that is **both the CLI and the daemon** (the dockerd model).
This SDK talks to that daemon over its local unix socket and shells out to the binary where
the daemon has no REST path — giving you the full `sbx` surface from Go without parsing CLI
output.

## Domain model

The SDK deliberately mirrors `sbx`'s own vocabulary. Getting these distinctions right is the
key to using the API correctly (full glossary in [CONTEXT.md](CONTEXT.md)):

| Term | Meaning | Don't confuse with |
| --- | --- | --- |
| **Sandbox** | The isolated micro-VM. The central resource. | container, VM, box |
| **Agent** | The AI tool running *inside* a sandbox. A sandbox is created *for* an agent. | assistant, bot |
| **Workspace** | A host directory mounted into the sandbox (append `:ro` for read-only). | mount, volume |
| **Create** | Provision a sandbox **without** attaching. (`sbx create`) | run, new |
| **Run** | Launch and **interactively attach** to the agent (creating the sandbox if needed). (`sbx run`) | start, exec |
| **Exec** | Run an **arbitrary command** inside the sandbox — *not* the agent. (`sbx exec`) | run, shell |
| **Start / Stop** | Bring the micro-VM up/down without removing it. | pause, resume |
| **Template** | A saved sandbox image new sandboxes can be created from. | image, snapshot |
| **Daemon** (`sandboxd`) | The local process the SDK talks to over a unix socket. | server, engine |

> ⚠️ **Run ≠ "create + start".** In this SDK, `Run` means *the interactive agent session*.
> To bring a stopped VM up, use `Start`. To run a one-off command, use `exec.Exec`.

## How it works

The transport is **hybrid** (see [docs/adr/0001](docs/adr/0001-hybrid-cli-shellout-plus-rest.md)):

- **REST over a unix socket** for everything the daemon exposes — list, inspect, start, stop,
  remove, exec/attach (via a hijacked Docker stdcopy stream), ports (publish/unpublish), copying a
  file *from* a sandbox, policy list/check, templates, network log.
- **Shell-out to the `sbx` binary** for orchestration-heavy operations with no REST client
  path — `Create`, agent `Run`, `template save`, copying a file *to* a sandbox, skills import, every
  `kit` operation, and `policy`/`secret` mutations.

The socket path is resolved with this precedence: `client.WithSocketPath(...)` >
`$DOCKER_SANDBOXES_API` > the XDG default
(`~/.local/state/sandboxes/sandboxes/sandboxd/sandboxd.sock`). You normally don't set it.

## Set up `sbx` (prerequisite)

This SDK *automates an existing Docker Sandboxes install* — it does **not** bundle `sbx`. Install
the CLI, sign in, and bring the daemon up **before** running any SDK code.

> 📚 Official docs:
> [Get started with Docker Sandboxes](https://docs.docker.com/ai/sandboxes/get-started/) ·
> [`sbx` CLI reference](https://docs.docker.com/reference/cli/sbx/) ·
> [Architecture](https://docs.docker.com/ai/sandboxes/architecture/) ·
> [Releases](https://github.com/docker/sbx-releases)

**1. Install the CLI**

| Platform | Command(s) |
| --- | --- |
| macOS (Apple silicon, macOS 14+) | `brew install docker/tap/sbx` |
| Windows 11 (x86_64) | `winget install -h Docker.sbx` |
| Linux (Ubuntu 24.04+, x86_64) | `curl -fsSL https://get.docker.com \| sudo REPO_ONLY=1 sh` then `sudo apt-get install docker-sbx` |

**2. Enable hardware virtualization** (sandboxes are micro-VMs)

```bash
# Linux: verify KVM, then add yourself to the kvm group (log out/in afterwards)
lsmod | grep kvm
sudo usermod -aG kvm "$USER"
```

```powershell
# Windows: enable the Hypervisor Platform once, from an elevated PowerShell
Enable-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -All
```

**3. Sign in** — opens a browser for Docker OAuth and prompts for a default network policy
(Balanced is recommended). You also need an **API key for your agent's model provider** (e.g.
Anthropic for `claude`) to actually run an agent.

```bash
sbx login
```

**4. Verify** the CLI and daemon are healthy:

```bash
sbx version    # CLI + daemon version (target this SDK against v0.56.0)
sbx diagnose   # diagnose install / daemon issues
sbx ls         # list sandboxes (an empty list means the daemon is reachable)
```

The **`sandboxd` daemon starts automatically** once you're authenticated. The SDK's
`client.WithAutoStart()` also brings it up if it's down (it shells out to `sbx daemon start
--detach`).

## Install the SDK

```bash
go get github.com/squall-chua/sbx-go-sdk
```

Requires:

- **Go 1.25+**.
- The **`sbx` binary** on `PATH` (or set `client.WithBinaryPath`) — see
  [Set up `sbx`](#set-up-sbx-prerequisite) above. The SDK shells out to it for create/run/cp/etc.
- A reachable **`sandboxd`** — pass `client.WithAutoStart()` and the SDK will start it for you.

This SDK is built and live-verified against **`sbx` / `sandboxd` v0.56.0** (daemon API `0.61.0`);
see [Version alignment](#version-alignment) for how it tracks newer `sbx` releases.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"io"
	"log"

	"github.com/squall-chua/sbx-go-sdk/client"
	"github.com/squall-chua/sbx-go-sdk/exec"
	"github.com/squall-chua/sbx-go-sdk/sandbox"
)

func main() {
	ctx := context.Background()

	// 1. Connect; start the daemon if it isn't already running.
	c, err := client.New(ctx, client.WithAutoStart())
	if err != nil {
		log.Fatal(err)
	}

	// 2. Provision a sandbox for the "shell" agent over the current directory.
	sb, err := sandbox.Create(ctx, c,
		sandbox.WithAgent("shell"),
		sandbox.WithWorkspace("."),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer sb.Remove(ctx, sandbox.WithForce()) // disposable: clean it up when done

	// 3. Run a command. WithAutoStart brings the VM up if Create left it stopped.
	code, out, err := exec.Exec(ctx, sb,
		[]string{"sh", "-c", "echo hello from $(hostname)"},
		exec.WithAutoStart(),
	)
	if err != nil {
		log.Fatal(err)
	}
	body, _ := io.ReadAll(out)
	fmt.Printf("[exit %d] %s", code, body)
}
```

## Package map

| Package | Import | What it covers |
| --- | --- | --- |
| `client` | `…/client` | Daemon connection, lifecycle (start/stop/status/health/version), options. |
| `sandbox` | `…/sandbox` | Create, list, inspect, start/stop/remove, interactive `Run`, cp, ports, save-template. |
| `exec` | `…/exec` | Run commands: capture, streaming, interactive attach (TTY + resize), detached, resource stats. |
| `template` | `…/template` | List / inspect / remove / load template images. |
| `policy` | `…/policy` | Network egress policy: defaults, allow/deny rules, profiles, proxy log. |
| `secret` | `…/secret` | Stored proxy-injected secrets and credential import (experimental upstream). |
| `settings` | `…/settings` | Read/write persistent sandboxd settings via `sbx settings … --json`. |
| `ssh` | `…/ssh` | Experimental SSH endpoint: enable/disable, `setup`, connection targets — composed over `settings`. |
| `skillstore` | `…/skillstore` | Import host agent-skill folders into sandboxd's shared skills store (experimental upstream). |
| `kit` | `…/kit` | Read and package kit artifacts: inspect, validate, pack, push, pull (experimental upstream). |
| `mcp` | `…/mcp` | Register MCP servers once and reuse them across sandboxes: add, list, inspect, remove, load. |

Two return types are re-exported aliases so external callers never need `internal/*`:
`sandbox.Info` (daemon sandbox description) and `client.Runner` (the `sbx`-binary runner).

## Feature matrix

Every `sbx` feature, and whether this SDK exposes it. **Since** is the `sbx` release the feature
shipped in; `v0.32.0` is the SDK's baseline, the release it debuted against.

| | Meaning |
| --- | --- |
| ✅ | Supported — the SDK wraps it. |
| ⚠️ | Partly supported — works, with a caveat named in the row. |
| ❌ | Not supported — no SDK surface. |

> Maintainers: [`docs/sbx-version-coverage.md`](docs/sbx-version-coverage.md) is the authority on
> which release a feature shipped in — it is reconciled against upstream release notes and wired
> into the drift gate. If a **Since** value here ever disagrees with that table, the table wins.

**Sandboxes**

| Feature | `sbx` | Since | SDK | |
| --- | --- | --- | --- | --- |
| Create a sandbox | `create` | v0.32.0 | `sandbox.Create` | ✅ |
| Interactive agent session | `run` | v0.32.0 | `sandbox.Run`, `sb.Run` | ✅ |
| List | `ls` | v0.32.0 | `sandbox.List`, `sandbox.Get` | ✅ |
| Inspect (REST) | `ls --json` | v0.32.0 | `sb.Inspect` | ✅ the daemon's own `SandboxInfo` |
| Inspect (full summary) | `inspect --json` | v0.35.0 | `sb.Summary` | ✅ adds auth mode, injected secrets, session count, MCP-gateway state |
| Start / stop / remove | `stop`, `rm` | v0.32.0 | `sb.Start`, `sb.Stop`, `sb.Remove` | ✅ |
| Stable per-sandbox ID | — | v0.33.0 | `sb.ID()` | ✅ |
| Mount-policy-denied flag | — | v0.33.0 | `sb.MountPolicyDenied()` | ✅ |
| Working dirs, host mounts, last use | — | v0.43.0 / v0.51.0 | `sb.Inspect` → `WorkingDir`, `EffectiveWorkingDir`, `HostMounts`, `RuntimeMounts`, `LastUsedAt`; `sb.Summary` also has `CreatedVersion`, `MCPMode`, `MCPServers` (v0.54.0); `Info.Backend` (v0.56.0) | ⚠️ `RuntimeMounts` stays raw JSON: only `[]` was ever seen |
| Force-remove an active session | `rm -f` | v0.35.0 | `sandbox.WithForce()` | ✅ |
| Remove every sandbox at once | `rm --all` | v0.37.0 | — | ❌ loop over `sandbox.List` |
| Publish ports at create time | `-p/--publish` | v0.37.0 | `sandbox.WithPublish` | ✅ |
| Set env vars at create time | `-e/--env`, `--env-file` | v0.39.0 | `sandbox.WithEnv`, `WithEnvFile` | ✅ the only route to the daemon's `Environment` field; a bare `KEY` inherits from your process |
| Remove all stopped sandboxes | `prune` | v0.39.0 | `sandbox.Prune` | ✅ `WithDryRun`, `WithStoppedLongerThan`; always passes `--force`, which also removes an in-use sandbox |
| Clone, CPUs, memory, template, profile, name | flags | v0.32.0 | `sandbox.With*` | ✅ |
| Shared skills mode | `--skills off\|readonly\|readwrite` | v0.43.0 | `sandbox.WithSkills`, `WithoutSharedSkills` | ✅ `WithoutSharedSkills` is `--skills off` (the old `--no-share-skills` is deprecated). Creation only: a `Run` re-attach fails with it set |
| Bind host dirs to kit mount paths | `--mount HOST:SANDBOX_PATH` | v0.50.0 | `sandbox.WithMount` | ⚠️ HOST is made absolute; needs a kit declaring `host-mount@1` at the path, and that success path is untested. Creation only: a `Run` re-attach fails with it set |
| Image pull policy | `--pull always\|missing\|never` | by v0.51.0 | `sandbox.WithPull` | ✅ |
| Remove after the session | `run --rm` | v0.47.0 | `sandbox.WithRemoveOnExit` | ✅ package-level `Run` only; it also removes a sandbox `Run` re-attached to |
| Session working directory | `run -w/--workdir` | v0.51.0 | `sandbox.WithWorkdir` | ✅ `Run` and `sb.Run`, on a re-attach too |
| Per-sandbox deny rules at create time | `--deny-network` | v0.38.0 | `sandbox.WithDenyNetwork` | ✅ |
| Fix the sandbox's MCP server set | `--static-mcp` | v0.38.0 | `sandbox.WithStaticMCP` | ✅ chosen once at create; `run` ignores it when re-attaching |

**Exec**

| Feature | `sbx` | Since | SDK | |
| --- | --- | --- | --- | --- |
| Run a command, capture output | `exec` | v0.32.0 | `exec.Exec` | ✅ |
| Stream stdout/stderr live | `exec` | v0.32.0 | `exec.WithMultiplexed` | ✅ |
| Interactive attach, TTY + resize | `exec` | v0.32.0 | `exec.ExecInteractive` | ✅ |
| Detached exec + poll | — | v0.32.0 | `exec.ExecDetached`, `exec.InspectExec` | ✅ |
| Workdir, env, user, privileged | flags | v0.32.0 | `exec.With*` | ✅ |
| CPU / memory / disk snapshot | TUI only | v0.32.0 | `exec.Stats` | ⚠️ no daemon endpoint; execs a probe inside the sandbox |
| Follow a log file | — | — | `exec.Logs` | ✅ SDK convenience over `ExecInteractive` |

**Files & ports**

| Feature | `sbx` | Since | SDK | |
| --- | --- | --- | --- | --- |
| Copy host → sandbox | `cp` | v0.32.0 | `sb.CopyTo` | ✅ shell-out; no REST upload path |
| Copy sandbox → host | `cp` | v0.32.0 | `sb.CopyFrom` | ✅ REST as of v0.37.0; auto-starts the sandbox |
| Follow source symlinks | `cp -L` | v0.33.0 | `sandbox.WithFollowSymlinks` | ✅ |
| Publish / list ports | `ports` | v0.32.0 | `sb.PublishPort`, `sb.Ports` | ✅ |
| Unpublish a port | `ports` | v0.32.0 | `sb.UnpublishPort` | ✅ REST as of v0.37.0 |

**Templates**

| Feature | `sbx` | Since | SDK | |
| --- | --- | --- | --- | --- |
| Snapshot a sandbox | `template save` | v0.32.0 | `sb.SaveTemplate` | ⚠️ the daemon refuses a running sandbox — stop it first |
| List / inspect / remove / load | `template` | v0.32.0 | `template.List`, `Inspect`, `Remove`, `Load` | ✅ |

**Network policy**

| Feature | `sbx` | Since | SDK | |
| --- | --- | --- | --- | --- |
| Allow / deny / remove a rule | `policy` | v0.32.0 | `policy.Allow`, `Deny`, `RemoveRule` | ✅ |
| UDP and HTTP rules | `--protocol`, `--method`, `--path`, `--query` | v0.45.0–v0.50.0 | `policy.AllowRule`, `DenyRule`, `RemoveRuleWith` | ✅ removing an HTTP rule needs its exact method, path and query (see `PolicyRule.HTTPTargets`); a UDP rule is inert unless `feature.udp-egress` is on |
| Reset rules, read the proxy log | `policy reset`, `policy log` | v0.32.0 | `policy.Reset`, `policy.Log` | ✅ |
| Set the default profile | `policy init` | v0.34.0 | `policy.SetDefault` | ✅ renamed from `set-default` in v0.34.0 |
| List rules | `policy ls` | v0.32.0 | `policy.List`, `policy.ListRaw` | ✅ REST as of v0.37.0, always `type=all` |
| `ls` filters: `--wide`, `--source`, `--decision`, `--include-inactive` | `policy ls` | v0.35.0 | — | ❌ the fields are on `PolicyRule`; filter client-side |
| Check whether an access is allowed | `policy check network` | v0.35.0 | `policy.Check` | ✅ |
| Re-fetch governance policy now | `policy refresh` | v0.49.1 | `policy.Refresh` | ⚠️ argv-tested only; never run live, as it invalidates the cached registry credential |
| Pending approvals | `policy approval ls\|inspect\|respond` | by v0.51.0 | `policy.ListApprovals`, `InspectApprovalRaw`, `RespondApproval` | ⚠️ entries are raw JSON: none has been seen, as approvals need org governance |
| Check an HTTP request | `policy check http` | v0.51.0 | `policy.CheckHTTP` | ✅ REST; `WithCheckMethod` (default GET), `WithCheckSandbox` |
| Governance / org status on a check | — | v0.37.0 | `Authorization.Governance` | ⚠️ fields decoded; live behaviour unverified, no governed org to test against |
| Inspect a policy or rule | `policy inspect` | v0.35.0 | `policy.InspectRaw` | ⚠️ raw text — no `--json` upstream |
| List profiles | `policy profile ls` | v0.32.0 | `policy.ProfileNames`, `policy.Profiles` | ✅ `ProfileNames` is REST and typed — names are the daemon's own shape. Empty without a governed org |

**Secrets** (experimental upstream)

| Feature | `sbx` | Since | SDK | |
| --- | --- | --- | --- | --- |
| Store a service token | `secret set` | v0.32.0 | `secret.SetToken` | ✅ written to stdin, never the argument vector |
| Store registry credentials | `secret set --registry` | v0.32.0 | `secret.SetRegistry` | ✅ written to stdin; `AuthEndpoint` sets `--registry-auth-endpoint` for a cross-host auth realm (v0.51.0) |
| Remove registry credentials | `secret rm --registry` | by v0.42.1 | — | ❌ `secret.Remove` on a registry host exits 0 and removes nothing |
| Store a custom host secret | `secret set-custom` | v0.32.0 | `secret.SetCustom` | ✅ the value goes on stdin (`--value-stdin`, v0.51.0), never in argv; `Headers` binds `--header` (v0.55.0). Values under 8 characters are refused since v0.55.0 |
| Host wildcards on a custom secret | `--host` | v0.33.0 | `secret.SetCustom` | ✅ the pattern passes straight through |
| Import credentials from host env | `secret import` | v0.35.0 | `secret.Import`, `secret.ImportAll` | ✅ |
| List / remove | `secret ls`, `secret rm` | v0.32.0 | `secret.List`, `ListRaw`, `Remove`, `RemoveCustom` | ✅ `List` reads `secret ls --json` (v0.42.0); `ListRaw` returns the text |
| Store an OAuth token | `secret set --oauth` | v0.37.0 | `secret.SetOAuth` | ⚠️ hands you the consent URL and blocks; `openai`/global only |
| Resolve a secret on demand | `set --ref/--command` | v0.39.0 | `secret.FromRef`, `FromCommand`, `WithRefresh`, `WithoutVerify` | ✅ `--ref` is shape-only here (no `op` binary, no AWS creds); `--command` is verified live |
| Global-by-default scope; `--sandbox` to narrow | `secret set/rm/ls` | v0.38.0 | whole `secret` package | ✅ the SDK emits the new spelling; `-g` and a positional sandbox name still work but print a deprecation warning into the parsed output |
| Host-only registry credentials | `secret set --registry` (bare) | v0.38.0 | `secret.WithHostOnly`, `secret.HostOnlyScope` | ✅ global scope now emits `--all-sandboxes`, preserving the old meaning |

**Kits** (experimental upstream)

| Feature | `sbx` | Since | SDK | |
| --- | --- | --- | --- | --- |
| Inspect a kit | `kit inspect` | v0.34.0 | `kit.Inspect` | ⚠️ upstream omits the `files/` payload from `--json` |
| Validate a kit | `kit validate` | v0.34.0 | `kit.Validate` | ✅ OCI references are refused by the CLI |
| Kit builder sandbox | `kit builder status` / `history` / `rm` | by v0.51.0 | `kit.BuilderStatusRaw`, `kit.BuilderHistoryRaw`, `kit.RemoveBuilder` | ⚠️ text only; any `history` call creates the builder |
| Inspect/validate offline, inspect resolved | `kit inspect --offline/--resolved`, `kit validate --offline` | v0.49.1 / v0.51.0 | `kit.InspectWith`, `kit.ValidateWith` + `kit.WithOffline`, `kit.WithResolved` | ⚠️ `--resolved` parents must be agents still embedded in the CLI (`claude-bedrock`, `claude-vertex` at v0.56.0; `gemini` was retired in v0.53.0) |
| Pack a kit into a ZIP | `kit pack` | v0.34.0 | `kit.Pack` | ✅ |
| Push / pull an OCI v2 artifact | `kit push`, `kit pull` | v0.34.0 | `kit.Push`, `kit.Pull` | ⚠️ never completed against a live registry |
| Attach kits at create time | `create --kit` | v0.34.0 | `sandbox.WithKit` | ✅ |
| Add a kit to an existing sandbox | `kit add` | v0.35.0 | `sb.AddKit` | ⚠️ the CLI refuses kits declaring credentials, ports, volumes or startup commands |
| Sign / verify a kit | `kit sign`, `verify`, `provenance` | v0.39.0 | `kit.Sign`, `Verify`, `Provenance`, `kit.WithSign` | ⚠️ key-based local signing verified live; keyless and every OCI path are shape-only |
| Read a sandbox's kit list | `inspect` | v0.35.0 | `sb.Kits` | ⚠️ read from the `com.docker.sandbox.kits` label; empty if upstream renames it |
| Restrict kit sources | `kit.allowedSources` | v0.34.0 | `settings.Set` | ✅ via the generic settings API |

**Settings, SSH & skills**

| Feature | `sbx` | Since | SDK | |
| --- | --- | --- | --- | --- |
| Get / list / set / unset a setting | `settings` (hidden) | v0.32.0 | `settings.Get`, `List`, `Set`, `Unset` | ✅ writes are fire-and-forget; the daemon reloads within ~5s |
| Enable / disable the SSH endpoint | `feature.ssh` | v0.34.0 | `ssh.Enable`, `Disable`, `Enabled` | ✅ enabled by default as of v0.37.0 |
| Write the SSH host config | `setup ssh` | v0.37.0 | `ssh.Setup`, `ssh.TargetFor` | ✅ path renamed from `ssh setup` in v0.37.0; both still work |
| Import host skills into the shared store | `skills import` | v0.37.0 | `skillstore.Import` | ✅ |
| List feature flags | `settings list --all` | v0.38.0 | `settings.ListAll` | ✅ before v0.38.0 flags were readable only one at a time via `Get` |
| Know a setting needs a daemon restart | `RESTART` column | v0.38.0 | `settings.Setting.RequiresRestart` | ✅ apply it with `c.RestartDaemon` |

**Daemon**

| Feature | `sbx` | Since | SDK | |
| --- | --- | --- | --- | --- |
| Start / stop / status | `daemon` (hidden) | v0.32.0 | `client.WithAutoStart`, `c.StartDaemon`, `c.StopDaemon`, `c.DaemonStatus` | ✅ |
| Liveness and version | — | v0.32.0 | `c.Health`, `c.DaemonHealth`, `c.Info` | ✅ `/daemon/health`; the standalone `GET /health` was removed in v0.35.0 |
| Read / set log levels | `daemon log-level` | v0.32.0 | `c.LogLevels`, `c.SetLogLevel` | ✅ |
| Daemon self-check report | — | v0.32.0 | `c.Diagnostics` | ⚠️ raw JSON; not the same as the `sbx diagnose` install checker |
| Restart the daemon | `daemon restart` | v0.38.0 | `c.RestartDaemon` | ✅ waits for the socket to come back healthy |
| Find the daemon log file | `daemon status --json` | v0.39.0 | `c.DaemonLogPath` | ✅ separate from `DaemonStatus`, which stays pure REST |
| List the shared skills store | `skills ls` | v0.39.0 | `skillstore.List` | ✅ reports the store path and its folder names |
| Undo the SSH client config | `setup ssh remove` | v0.39.0 | `ssh.RemoveSetup` | ✅ not the same as `ssh.Disable`, which turns off `feature.ssh` |
| Export a template to a tar | `template save -o` | v0.39.0 | `sandbox.WithExport` | ✅ |
| Keep secrets across a reset | `reset --preserve-secrets` | v0.39.0 | — | ❌ `POST /daemon/reset` takes no body, so this is CLI-only while `c.Reset` is REST; settling which spelling preserves what needs a destructive run |
| Reset all state | `reset` | v0.32.0 | `c.Reset` | ✅ wipes **every** sandbox and all daemon state |
| Client/daemon version negotiation | `POST /version` | removed v0.37.0 | `c.CheckVersion` | ❌ deprecated — upstream removed the route, so this always errors |
| Diagnose an install | `diagnose -o json` | v0.32.0 | `c.Diagnose` | ⚠️ `--upload` is deliberately not wrapped |
| Sign in / sign out | `login`, `logout` | v0.32.0 | `c.Login`, `c.Logout` | ⚠️ only the scriptable paths: token via stdin, and `logout --yes`. Bare `sbx login` is browser OAuth |
| Detect host configuration | `setup` | v0.34.0 | `c.DetectSetup` | ⚠️ read-only detection only — the wizard half stays interactive |
| Terminal dashboard | `tui` | v0.32.0 | — | ❌ out of scope for a library |

Create-request fields the daemon accepts but `sbx create` cannot pass — `Environment`,
`SecretsScope`, `PullPolicy`, `RootFilesystemSize`, `DindVolumeSize`, `EnableVirtiofsCache`,
`Display`, `AgentOptions`, `BindingsPath`, `CredentialValues`, and `ClonedWorkspaceSize` / `Gpu`
(both new in v0.38.0) — are unreachable from the SDK too, because creation shells out. Use
`exec.WithEnv` for environment variables.

---

## Usage guide

### 1. Connect to the daemon

```go
// Default: resolve the socket, don't start anything.
c, err := client.New(ctx)

// Common production setup: ensure the daemon is up.
c, err := client.New(ctx,
	client.WithAutoStart(),                 // start sandboxd if down, wait up to ~30s
	client.WithHTTPTimeout(30*time.Second), // per-request REST timeout
)

// Overrides (rarely needed):
client.WithSocketPath("/custom/sandboxd.sock")
client.WithBinaryPath("/opt/sbx/bin/sbx")

// Deprecated — see "Version alignment" / ADR 0004:
client.WithStrictVersion() // hard-fails on any api_version difference, which fires on every sbx release
```

Daemon introspection and control:

```go
h, _ := c.Health(ctx)                  // liveness: status, version
st, _ := c.DaemonStatus(ctx)           // Running bool + Socket (down daemon => Running:false, nil err)
res, _ := c.CheckVersion(ctx)          // deprecated: POST /version was removed in sbx v0.37.0, always errors now
info, _ := c.Info(ctx)                 // socket paths
_ = c.EnsureRunning(ctx)               // start + wait-for-healthy if needed
_ = c.SetLogLevel(ctx, "proxy", "debug")
_ = c.RestartDaemon(ctx)               // apply a Setting whose RequiresRestart is true
_ = c.StopDaemon(ctx)                  // shut sandboxd down
```

Checking the install, and signing in from a script:

```go
d, _ := c.Diagnose(ctx)                // the CLI-side install checker
if !d.OK() {
	for _, ch := range d.Checks {
		if ch.Status == "fail" {
			fmt.Println(ch.Name, ch.Message, ch.Hint)
		}
	}
}

// The only non-interactive way in. The token goes to stdin, never the argv.
_ = c.Login(ctx, "me", os.Getenv("DOCKER_PAT"))

// What `sbx setup` detects on this host, without running its wizard:
rep, _ := c.DetectSetup(ctx)
for _, it := range rep.Section("SKILLS") {
	fmt.Println(it.Name, it.Detail, it.Status)   // "skills  54 skill(s), 2 folders  11 conflict(s)"
}
```

`Diagnose` is the `sbx diagnose` install checker; `c.Diagnostics(ctx)` is the daemon's own, much
larger `/daemon/diagnostics` report. A warning does not make `d.OK()` false — a host with no
internet to check for CLI updates warns and still works. `diagnose --upload` is deliberately not
wrapped: shipping host diagnostics to Docker support should be an explicit act.

A failing check is a result, not an error. The CLI exits non-zero whenever any check fails and
still prints the whole report, so `Diagnose` returns the report with a nil error however the CLI
exited — read `d.OK()` or `d.Summary.Fail`. The exit code only surfaces when there is no report
to return, such as a missing binary. Before v0.39.0 the SDK returned the exit error and dropped
the report, which lost exactly the diagnosis a broken host needed.

> ⚠️ Avoid `c.Reset(ctx)` unless you mean it: it wipes **all** sandboxes and daemon state.
> `c.Logout(ctx)` is milder but still stops **every running sandbox** before signing out —
> that is upstream's behaviour, not this SDK's addition.

### 2. Create a sandbox

`Create` provisions a sandbox and returns a hydrated handle. It does **not** attach an agent
and may leave the VM stopped — pair it with `exec.WithAutoStart()` or `sb.Start(ctx)` before
running commands.

```go
sb, err := sandbox.Create(ctx, c,
	sandbox.WithAgent("claude"),            // required: the agent this sandbox is for
	sandbox.WithWorkspace("."),             // required: at least one; repeatable
	sandbox.WithWorkspace("../shared:ro"),  // ":ro" => read-only mount
	sandbox.WithName("review-bot"),         // optional; otherwise auto-named "<agent>-<dir>"
	sandbox.WithCPUs(4),
	sandbox.WithMemory("8g"),
	sandbox.WithTemplate("myimg:v1"),       // base on a saved template
	sandbox.WithProfile("balanced"),        // governance profile
	sandbox.WithClone(),                    // run on an in-container git clone, not a bind mount
	sandbox.WithPublish("8080"),            // publish ports atomically with create ("-p", sbx v0.37.0+)
	sandbox.WithKit("./my-kit"),            // attach kit artifacts at creation ("--kit", sbx v0.34.0+)
)
```

The SDK owns the sandbox's identity: when `WithName` is omitted it derives a sanitized,
collision-free `<agent>-<workspace-basename>` name, so it never has to parse `create` output.
Re-using an existing name returns `client.ErrSandboxExists`.

### 3. List & inspect

```go
all, _ := sandbox.List(ctx, c)            // []*sandbox.Sandbox
sb, _ := sandbox.Get(ctx, c, "review-bot")

// Cheap accessors off the last-known state:
sb.Name()        // string
sb.Agent()       // "" if unset
sb.State()       // status string
sb.IsRunning()   // bool

// Inspect refreshes from the daemon and returns the full record (sandbox.Info):
info, _ := sb.Inspect(ctx)
fmt.Println(info.Status, info.Workspace, info.Ports)
```

`Inspect` is REST and cheap. When you need what the daemon's own record does *not* carry — the
auth mode, the injected secrets, the count of active sessions, whether an MCP gateway is
configured, or the sbx release that created the sandbox — use `Summary`, which shells out to `sbx inspect --json`:

```go
s, _ := sb.Summary(ctx)
fmt.Println(s.AuthMode, s.Sessions, s.MCPGateway)
for _, sec := range s.Secrets {
	fmt.Println(sec.Name, sec.Source)   // e.g. "PROBE_KEY custom"
}
```

`s.Sessions` is the count that makes a plain `Remove` fail — check it before reaching for
`WithForce()`. Fields the CLI omits (`auth_mode` when unset, `ports`/`kits`/`secrets` when empty)
decode as zero values.

### 4. Lifecycle: start / stop / remove

```go
_ = sb.Start(ctx)   // bring the micro-VM up
_ = sb.Stop(ctx)    // bring it down, keep the sandbox
_ = sb.Remove(ctx)  // delete a stopped one (no confirmation prompt)

// A running one, or one with an active session (e.g. an open SSH connection),
// is refused with client.ErrSandboxInUse since sbx v0.55.0; force it:
_ = sb.Remove(ctx, sandbox.WithForce())
```

### 5. Exec commands

`exec.Exec` runs a command to completion. The sandbox must be running — pass
`exec.WithAutoStart()` to transparently start a stopped one (otherwise you get
`client.ErrSandboxNotRunning`).

**Capture output:**

```go
code, out, err := exec.Exec(ctx, sb, []string{"go", "test", "./..."},
	exec.WithWorkdir("/workspace"),
	exec.WithEnv(map[string]string{"CGO_ENABLED": "0"}),
	exec.WithAutoStart(),
)
body, _ := io.ReadAll(out) // demuxed stdout; stderr is discarded in capture mode
```

**Stream stdout and stderr live** to your own writers (the returned reader is then empty):

```go
code, _, err := exec.Exec(ctx, sb, []string{"npm", "run", "build"},
	exec.WithMultiplexed(os.Stdout, os.Stderr),
)
```

**Other exec options:** `WithUser("root")`, `WithPrivileged()`, `WithTTY()`.

**Interactive attach** — a live bidirectional session (stdin/stdout + TTY resize):

```go
sess, _ := exec.ExecInteractive(ctx, sb, []string{"bash"}, exec.WithTTY())
defer sess.Close()

io.WriteString(sess.Stdin(), "ls -la\n")
_ = sess.Resize(ctx, 120, 40)
go io.Copy(os.Stdout, sess.Stdout())
code, _ := sess.Wait(ctx)
```

**Follow a log file** — `exec.Logs` is a convenience wrapper that runs `tail -F
<path>` under an interactive attach and hands back the live session. Read
`Stdout()` to stream new lines until you `Close()`; `-F` keeps following across log
rotation and waits for a not-yet-created file. For a full replay or different
flags, call `ExecInteractive` with your own command.

```go
sess, _ := exec.Logs(ctx, sb, "/var/log/app.log")
defer sess.Close()
io.Copy(os.Stdout, sess.Stdout()) // streams continuously
```

**Detached** — fire-and-forget; poll for completion:

```go
id, _ := exec.ExecDetached(ctx, sb, []string{"sh", "-c", "long-job"})
state, _ := exec.InspectExec(ctx, sb, id) // State{ Running, ExitCode }
```

**Resource stats** — a point-in-time CPU/memory/disk/uptime snapshot, read from
`/proc` and `df` inside the sandbox (the same metrics the `sbx` TUI shows). There
is no daemon stats endpoint; `Stats` simply execs a tiny probe, so the sandbox
must be running (or pass `exec.WithAutoStart()`). It samples CPU over a ~200ms
window, so the call blocks briefly.

```go
u, err := exec.Stats(ctx, sb)
// exec.Usage{ Cores, MemTotalKB, MemAvailableKB, MemUsedKB, CPUPercent, UptimeSeconds, DiskTotalGB, DiskUsedGB }
fmt.Printf("cpu %.1f%% / %d cores, mem %d/%d MiB, disk %.0f/%.0f GiB\n",
	u.CPUPercent, u.Cores, u.MemUsedKB/1024, u.MemTotalKB/1024, u.DiskUsedGB, u.DiskTotalGB)
```

`CPUPercent` is the mean utilization across all cores, clamped to 0–100; memory
is in KiB, disk (root filesystem) in GB. `UptimeSeconds` and the `Disk*` fields
are best-effort — they read 0 if the sandbox can't supply them (e.g. a busybox
`df` without `-BG`), without failing the CPU/memory snapshot.

### 6. Run an agent interactively

`sandbox.Run` is the **agent session**: it creates the sandbox if missing, then attaches your
terminal to the agent and blocks until it exits. A non-zero agent exit is `(code, nil)` — only
spawn/wait failures return a non-nil error. It returns no handle (use `Create`/`Get` for that).

```go
// Provision-if-missing + attach the agent to your terminal:
code, _ := sandbox.Run(ctx, c,
	sandbox.WithAgent("claude"),
	sandbox.WithWorkspace("."),
	sandbox.WithAgentArgs("-p", "fix the failing test"), // args after "--"
)

// Re-attach to an existing sandbox's agent:
code, _ = sb.Run(ctx, sandbox.WithAgentArgs("--continue"))

// Redirect stdio (default is os.Stdin/out/err):
sandbox.Run(ctx, c, sandbox.WithAgent("shell"), sandbox.WithWorkspace("."),
	sandbox.WithStdio(myIn, myOut, myErr))
```

### 7. Copy files

`CopyTo` (host → sandbox) shells out to the `sbx` binary. `CopyFrom` (sandbox → host) reads
`GET /sandbox/{name}/files` over REST (this endpoint answered `404` through v0.35.0; it works as
of v0.37.0) and extracts the tar stream itself. `CopyFrom` auto-starts a stopped sandbox to match
`sbx cp`'s own behaviour — unlike `exec`, which requires an explicit `WithAutoStart()`.

```go
_ = sb.CopyTo(ctx, "./config.json", "/home/user/config.json")
_ = sb.CopyTo(ctx, "./link", "/home/user/target", sandbox.WithFollowSymlinks())
_ = sb.CopyFrom(ctx, "/home/user/out.log", "./out.log")
```

### 8. Publish ports

```go
// Publish one mapping (additive); returns the full published set.
ports, _ := sb.PublishPort(ctx, sandbox.Port{
	SandboxPort: 8080,
	HostIP:      "127.0.0.1",
	Protocol:    "tcp",
	// HostPort: 0 => the daemon assigns an ephemeral host port
})

ports, _ = sb.Ports(ctx)                          // list published ports
_ = sb.UnpublishPort(ctx, "127.0.0.1:18080:8080/tcp") // remove by CLI spec
```

### 9. Templates

Templates are images. Snapshot a sandbox, then create new sandboxes from it.

```go
// The daemon refuses to snapshot a running sandbox — stop it first.
_ = sb.Stop(ctx)
_ = sb.SaveTemplate(ctx, "myimg:v1")

imgs, _ := template.List(ctx, c)                  // []template.Image
img, _ := template.Inspect(ctx, c, "myimg:v1")
_ = template.Remove(ctx, c, "myimg:v1")

f, _ := os.Open("image.tar")
_ = template.Load(ctx, c, f)                      // import a tar into the image store
```

### 10. Network policy

Governs which hosts a sandbox may reach. Scope `""` is global; a sandbox name scopes a rule.

```go
_ = policy.SetDefault(ctx, c, "balanced")            // "allow-all" | "balanced" | "deny-all"
_ = policy.Allow(ctx, c, "", "api.github.com")       // global allow
_ = policy.Deny(ctx, c, "review-bot", "evil.test")   // per-sandbox deny
_ = policy.RemoveRule(ctx, c, "review-bot", "evil.test")  // resource selector required
get := []policy.RuleOption{policy.WithMethods("GET"), policy.WithPath("/v1/**")}
_ = policy.AllowRule(ctx, c, "review-bot", []string{"api.example.com"}, get...) // HTTP rule
_ = policy.RemoveRuleWith(ctx, c, "review-bot", "api.example.com", get...)      // same options to remove
_ = policy.Reset(ctx, c)

rules, _ := policy.List(ctx, c, "")                  // []policy.PolicyRule (REST, always type=all)
raw, _ := policy.ListRaw(ctx, c, "")                 // unparsed text escape hatch
prof, _ := policy.ProfileNames(ctx, c)               // []string of governance profile names
rawProf, _ := policy.Profiles(ctx, c)                // deprecated: the CLI's own rendering
log, _ := policy.Log(ctx, c)                         // structured: allowed/blocked hosts
for _, e := range log.BlockedHosts {
	fmt.Println("blocked:", e.Host, e.VMName)
}

// Ask whether the current policy would authorize an access, without connecting:
auth, _ := policy.Check(ctx, c, "evil.test")                          // *policy.Authorization
fmt.Println(auth.Allowed, auth.Rule, auth.Reason)
auth, _ = policy.CheckHTTP(ctx, c, "https://api.example.com/v1/items", policy.WithCheckMethod("POST"))
_, _ = policy.Check(ctx, c, "api.github.com", policy.WithCheckSandbox("review-bot"))

detail, _ := policy.InspectRaw(ctx, c, "review-bot-net-allow") // human-rendered detail; selector from List
```

### 11. Secrets

Stored, proxy-injected credentials. **Experimental upstream** — for headless agent
credentials, prefer `exec.WithEnv` instead.

```go
_ = secret.SetCustom(ctx, c, "", secret.CustomSecret{
	Host:  "api.example.com", // requests to this host get the real value
	Env:   "API_KEY",         // env var (set to a placeholder) inside the sandbox
	Value: "sk-...",          // the real secret
})

// SetCustom, SetToken and SetRegistry all write the secret to the child
// process's stdin; it never appears in the argument vector.
_ = secret.SetToken(ctx, c, "", "anthropic", os.Getenv("ANTHROPIC_API_KEY"))
_ = secret.SetRegistry(ctx, c, "", secret.RegistryCredential{
	Host:     "ghcr.io",
	Username: "me",
	Password: os.Getenv("GHCR_TOKEN"),
})

// Detect and store credentials already present in the host environment:
_ = secret.Import(ctx, c, "openai")                    // one named service (OPENAI_API_KEY)
_ = secret.ImportAll(ctx, c, secret.WithDryRun())      // preview everything detected; drop WithDryRun to write

secrets, _ := secret.List(ctx, c, "")      // *secret.Secrets{Stored, Custom}
raw, _ := secret.ListRaw(ctx, c, "")       // unparsed text escape hatch
_ = secret.Remove(ctx, c, "", "openai")              // a service secret (not a registry: see below)
_ = secret.RemoveCustom(ctx, c, "", "api.example.com") // a custom secret (keyed by host)
```

**Resolve secrets on demand instead of storing them** (sbx v0.39.0). The store then holds only a
reference, and the daemon fetches the value when a sandbox needs it:

```go
// A 1Password reference, or an AWS Secrets Manager ARN.
_ = secret.SetToken(ctx, c, "", "anthropic", "",
	secret.FromRef("op://vault/item/field"),
	secret.WithRefresh("30m"),
)

// Or a command's standard output.
_ = secret.SetCustom(ctx, c, "",
	secret.CustomSecret{Host: "api.example.com", Env: "API_KEY"},
	secret.FromCommand("vault read -field=key secret/ai"),
)
```

Pass the value **or** a resolver, never both and never neither — the SDK refuses every other
combination before the CLI is invoked, which is why the literal above is `""`. The resolver is
checked once when the secret is stored, so a broken one fails immediately and stores nothing;
`WithoutVerify` skips that check for a vault that is not unlocked yet.

> ⚠️ `FromCommand`'s command text is stored and shown in full by `secret ls`, so a secret embedded
> in the command leaks. `FromRef` is the safer choice where it fits. `WithResolverErrors` is off by
> default for the same reason: upstream warns that a resolver's standard error may contain secrets.

The scope argument is unchanged — `""` still means global, a sandbox name still means that
sandbox — but sbx v0.38.0 reshaped how the CLI spells it, so the SDK now emits `--sandbox NAME`
(or nothing at all) instead of the deprecated `-g` and bare positional forms.

One behaviour to know about registry credentials: v0.38.0 made a bare `secret set --registry`
mean a **third** scope, `(host only)` — used for host-side template and kit pulls, injected into
no sandbox. `SetRegistry(ctx, c, "", …)` keeps its original meaning (injected into every sandbox)
by emitting `--all-sandboxes`. Ask for the new scope explicitly:

```go
_ = secret.SetRegistry(ctx, c, "", cred, secret.WithHostOnly()) // lists as secret.HostOnlyScope
```

Some services are OAuth-backed rather than token-backed. `SetOAuth` runs that handshake without
needing a browser on the machine: it hands you the consent URL and blocks until someone approves.

```go
ctx, cancel := context.WithTimeout(ctx, 5*time.Minute) // nobody may ever consent
defer cancel()

err := secret.SetOAuth(ctx, c, "openai", func(url string) {
	fmt.Println("Approve here:", url)   // print it, open it, post it to Slack — your call
})
```

---

### 12. Settings & SSH

`settings` wraps `sbx settings … --json`; `ssh` manages the experimental SSH endpoint
(composed over `settings`). Both shell out to the `sbx` binary.

```go
// Read a setting (typed JSON value).
s, _ := settings.Get(ctx, c, "ssh.autoCreate")
auto, _ := s.Bool()                          // or s.Text() for string settings

// Write / clear an override (fire-and-forget; daemon hot-reloads within ~5s).
_ = settings.Set(ctx, c, "kit.allowedSources", `["docker.io/","ghcr.io/"]`)
_ = settings.Unset(ctx, c, "kit.allowedSources")

// Enable and connect to the SSH endpoint.
_ = ssh.Enable(ctx, c)             // settings set feature.ssh true
_ = ssh.Setup(ctx, c)              // writes ~/.ssh/config "Host *.sbx" + known_hosts (no key)
tgt := ssh.TargetFor("mybox")      // {Host:"mybox.sbx"}
fmt.Println(tgt.Command())         // ssh mybox.sbx
```

> `Set`/`Enable`/etc. are fire-and-forget — they write `settings.json` and return; the
> daemon reloads within ~5s. `ssh.Enable` toggles only `feature.ssh`; SSH also requires
> `platform.allowExperimentalFeatures` (default `true`).

### 13. Skills

`skillstore` imports the host's agent skill folders into sandboxd's shared skills store
(`sbx skills import`, **experimental upstream**, added in v0.37.0). Imported skills survive
sandbox deletion; `sbx reset` clears the store. Shells out to the `sbx` binary.

```go
_ = skillstore.Import(ctx, c)                          // --force: replaces existing skills (CLI backs them up first)
_ = skillstore.Import(ctx, c, skillstore.WithDryRun()) // preview only, writes nothing
```

### 14. Kits

A kit is a declarative artifact — a `spec.yaml` plus an optional `files/` directory — that
contributes configuration to a sandbox. A kit of kind `"mixin"` extends an existing sandbox; one
of kind `"sandbox"` supplies the base image instead. **Experimental upstream.** Every call shells
out to the `sbx` binary; the daemon has no kit REST path.

**Attach a kit to a sandbox:**

```go
// At creation — the only way to apply a kit in full.
sb, _ := sandbox.Create(ctx, c,
	sandbox.WithAgent("claude"),
	sandbox.WithWorkspace("."),
	sandbox.WithKit("./my-kit", "ghcr.io/me/kit:v1"), // repeatable
)

// Afterwards — recreates the container with the kit appended.
_ = sb.AddKit(ctx, "./my-kit")

refs, _ := sb.Kits(ctx) // []string, in the order they were added
```

> ⚠️ `AddKit` applies only part of a kit. The CLI refuses, before touching anything, any kit
> declaring `credentials`, `publishedPorts`, `volumes`, `commands.startup` or
> `commands.initFiles` — recreate the sandbox with `WithKit` for those. `AddKit` also **starts a
> stopped sandbox** and leaves it running. Local paths are made absolute first, because the daemon
> records the reference verbatim.

**Read and package kits:**

```go
info, _ := kit.Inspect(ctx, c, "./my-kit")   // dir, ZIP, git repo, or OCI reference
fmt.Println(info.Name, info.Kind, info.Warnings)

err := kit.Validate(ctx, c, "./my-kit")      // dir, ZIP or git repo — NOT an OCI reference
if errors.Is(err, client.ErrKitRejected) {
	// the CLI rejected the artifact ("valid": false)
}
_ = kit.ValidateWith(ctx, c, "./my-kit", kit.WithOffline()) // no daemon policy; local dir/ZIP only, no v3 source kits

_ = kit.Pack(ctx, c, "./my-kit", "./my-kit.zip") // out is required, never derived
_ = kit.Pull(ctx, c, "ghcr.io/me/kit:v1", "./my-kit.zip")

pushCtx, cancel := context.WithTimeout(ctx, 2*time.Minute) // Push retries indefinitely
defer cancel()
_ = kit.Push(pushCtx, c, "./my-kit", "ghcr.io/me/kit:v1")
```

**Sign and verify kits** (sbx v0.39.0). Signing is cosign-compatible Sigstore, keyless by default
or key-based with `WithKey`:

```go
_ = kit.Sign(ctx, c, "./my-kit", kit.WithKey("cosign.key"))     // writes kit.sig.bundle

err := kit.Verify(ctx, c, "./my-kit", kit.WithPublicKey("cosign.pub"))
if errors.Is(err, client.ErrSignatureInvalid) {
	// absent, wrong signer, or the kit changed after signing — do not install it
}

// Keyless: name the identity you accept, and the issuer that vouches for it.
_ = kit.Verify(ctx, c, "ghcr.io/me/kit:v1",
	kit.WithCertificateIdentity("me@example.com"),
	kit.WithCertificateOIDCIssuer("https://accounts.google.com"),
)

_ = kit.Push(ctx, c, "./my-kit", "ghcr.io/me/kit:v1", kit.WithSign(kit.WithKey("cosign.key")))
att, _ := kit.Provenance(ctx, c, "ghcr.io/me/kit:v1")           // SLSA attestation, as printed
```

Branch on `client.ErrSignatureInvalid`, not on any error: being asked to verify wrongly — keyless
with no accepted identity, a missing file — stays a plain `*client.CLIError`, so "I asked wrongly"
can never be read as "this kit is untrustworthy". Whether a sandbox *requires* a valid signature is
a daemon setting, not a decision these calls make: see `kit.requireSignature`, `kit.trustedSigners`
and `kit.ignoreTransparencyLog` via the `settings` package.

Only the key-based local-directory path is verified live. Keyless needs an OIDC provider and every
OCI path needs a registry, so those — and `Provenance`, which only exists on a pushed kit — are
shape-only. See [Known deviations](#known-deviations--limitations).

`Inspect` returns a report, not the kit — it omits the `files/` payload that `Pack` writes.
Struct-valued fields on `kit.Info` stay as `json.RawMessage`
([ADR 0005](docs/adr/0005-type-kit-strings-pass-structs-through.md)); unmarshal one into a shape of
your own when you need it.

> **Changed in v0.39.0.** `kit inspect --json` dropped the `manifest` wrapper and now reports the
> kit spec v2 shape, flat, for v1 and v2 kits alike. `kit.Manifest` is gone and `info.Manifest.Name`
> is now `info.Name`. Nothing was lost, but several fields moved — the full map is in `kit.Info`'s
> doc comment. The ones that are not a straight rename:
>
> | was | is now |
> |---|---|
> | `Manifest.Template` | `Sandbox`, as `image` |
> | `Manifest.Binary` | `Sandbox`, as `entrypoint` |
> | `Manifest.RunOptions` | `Sandbox`, as `command.default` |
> | `Manifest.InteractiveOptions` | `Sandbox`, as `command.interactive` |
> | `Manifest.Resources` | `Sandbox`, as `resources` — and `memoryMB` is now a unit string like `"2048m"` |
> | `Manifest.AIFilename` | `AgentInstructions`, as `filename` |
> | `AgentContext` | `AgentInstructions`, as `content` |
> | `Caps` | `Permissions` |
> | `Commands` | `Setup` |
> | `PublishedPorts` | `Ports` — a v2 spec cannot declare ports at all, but a v1 kit still reports them |
>
> A v1 kit otherwise reads the same, apart from `SchemaVersion` and a deprecation entry in
> `Warnings` naming each legacy key. `Push` and `Pull` have never completed against a real registry — see
[Known deviations](#known-deviations--limitations).

### 15. MCP servers

`mcp` wraps `sbx mcp` (added in sbx v0.38.0). Register a server **once** on the host, then reuse
it: name it at creation, or attach it to a sandbox that is already running.

```go
// A remote endpoint. This contacts the URL, so it is a network call.
_ = mcp.AddRemote(ctx, c, "deepwiki", "https://mcp.deepwiki.com/mcp")

// A local stdio server. It runs on the HOST with your full permissions —
// upstream documents this as ad-hoc development only.
_ = mcp.AddLocal(ctx, c, "github", "npx", []string{"@modelcontextprotocol/server-github"})
// Remote only. A static API key: ${api-key} is filled from the secret mcp:acme:api-key.
_ = secret.SetToken(ctx, c, "", "mcp:acme:api-key", apiKey)
_ = mcp.AddRemote(ctx, c, "acme", "https://mcp.acme.com/mcp",
	mcp.WithHeaders("Authorization: Bearer ${api-key}"), mcp.WithDisableHTTP2())
// An OAuth server: WithResource and WithCallbackPort only apply when it needs OAuth.
_ = mcp.AddRemote(ctx, c, "oauthy", "https://mcp.oauthy.com/mcp",
	mcp.WithResource("https://api.oauthy.com/mcp"), mcp.WithCallbackPort(8765))

servers, _ := mcp.List(ctx, c)              // [{Name, Type: local|remote, Transport, Status}]
d, _ := mcp.Inspect(ctx, c, "deepwiki")     // d.URL, d.Transport, d.RequiresOAuth, d.Issuer

// Fix the set at creation…
sb, _ := sandbox.Create(ctx, c,
    sandbox.WithAgent("claude"),
    sandbox.WithWorkspace("."),
    sandbox.WithStaticMCP("deepwiki", "github"),
)

// …or attach to a running sandbox. Connected agents see the new tools at once.
_ = mcp.Load(ctx, c, "deepwiki", sb.Name())
_ = mcp.Unload(ctx, c, "deepwiki", sb.Name())  // detach; the registration stays

_ = mcp.Remove(ctx, c, "deepwiki")          // also clears the local OAuth token (v0.51.0)
_ = mcp.RemoveRegistration(ctx, c, "github") // registration only; credentials are kept
```

OAuth credentials stay on the host and never enter a sandbox. Registering an OAuth server would
otherwise block on consent, so pass `mcp.WithSkipAuth()` and authorize when you are ready:

```go
_ = mcp.AddRemote(ctx, c, "notion", "https://mcp.notion.com/mcp", mcp.WithSkipAuth())

ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
defer cancel()
err := mcp.Authorize(ctx, c, "notion", func(url string) {
	fmt.Println("Approve here:", url)
})

st, _ := mcp.AuthStatus(ctx, c)   // []mcp.AuthResult; .Authorized() per server
```

`Authorize` refreshes a merely-expired credential without consent, so `onURL` may never fire on a
successful call. A confidential client's secret has no flag — store it first as the global secret
`mcp:<name>:client_secret` (`secret.SetToken`; before v0.51.0 the help said `mcp:<name>.client_secret`), then pass `mcp.WithClientID`.

```go
mode, _ := c.MCPGatewayMode(ctx)  // {Decision: "local"|"saas", GatewayURL, Reason}
```

`List` and `Inspect` read the CLI's `--json` (since v0.42.0). `mcp.Remove` on a name that was never
registered is an error since v0.45.0 (`MCP server "NAME" not found`). `mcp.AuthStatus` reports whether each OAuth server
has a usable credential.

---

## Error handling

Branch on sentinels with `errors.Is`; pull detail out of `*client.APIError` (REST) or
`client.CLIError` (shell-out) with `errors.As`.

```go
sb, err := sandbox.Get(ctx, c, "nope")
if errors.Is(err, client.ErrSandboxNotFound) {
	// handle missing sandbox
}

var apiErr *client.APIError
if errors.As(err, &apiErr) {
	fmt.Println(apiErr.Op, apiErr.Status, apiErr.Message)
}
```

| Sentinel | Raised when |
| --- | --- |
| `client.ErrSandboxNotFound` | REST `404` (get/inspect/lifecycle on a missing sandbox). |
| `client.ErrSandboxExists` | REST `409`, or `Create` with a name that's already taken. |
| `client.ErrSandboxNotRunning` | `exec.*` on a stopped sandbox without `WithAutoStart`. |
| `client.ErrExecNotFound` | `InspectExec` for an unknown exec id. |
| `client.ErrIncompatibleVersion` | `WithStrictVersion` and the daemon is incompatible. |
| `client.ErrDaemonNotRunning` | `EnsureRunning` couldn't make the socket healthy in time. |
| `client.ErrBinaryNotFound` | the `sbx` binary isn't on `PATH` (any shell-out op). |
| `client.ErrKitRejected` | `kit.Validate` — the CLI rejected a kit artifact (a `"valid": false` report). |

## Runnable examples

Self-contained programs live in [`examples/`](examples/) — each is `go run`-able against a
live daemon:

| Example | Shows |
| --- | --- |
| [`examples/quickstart`](examples/quickstart) | Connect → create → exec → remove. |
| [`examples/exec`](examples/exec) | Capture, env/workdir, streaming, detached + poll, resource stats. |
| [`examples/run-agent`](examples/run-agent) | Interactive agent session over your terminal. |
| [`examples/resources`](examples/resources) | Ports, file copy, templates, policy, secrets. |

```bash
go run ./examples/quickstart
```

## Agent skill

A Claude Code skill ships with this repo at
[`skills/sbx-go-sdk/SKILL.md`](skills/sbx-go-sdk/SKILL.md). When an agent
works in (or imports) this SDK, the skill teaches it the API surface, the Create-vs-Run-vs-Exec
distinction, and the gotchas below — so it reaches for the right call without re-reading the
source. Invoke it with `/sbx-go-sdk`.

## Version alignment

This SDK is **pinned to a tested `sbx` / `sandboxd` range**. It is currently built and
live-verified against **`sbx` v0.56.0** with daemon REST **`api_version 0.61.0`**. Both values
are exported constants you can read at runtime:

```go
client.ClientVersion    // "v0.56.0" — the sbx/daemon version the SDK was built against
client.TestedAPIVersion // "0.61.0"  — the daemon REST api_version its wire types were validated against
```

**Why a pin exists.** The [transport is hybrid](#how-it-works): REST wire structs are generated
from the `sbx` binary's DWARF, and orchestration ops shell out to versioned CLI flags. A daemon
that changes either surface can drift from what the SDK expects, so the SDK targets a known-good
range rather than promising forward-compatibility with every release.

**Version checking is a development-time gate, not a runtime one** — see
[ADR 0004](docs/adr/0004-version-alignment-is-a-development-time-gate.md). `client.WithStrictVersion()`
and `Client.CheckVersion` are **deprecated**: `api_version` bumps on every `sbx` release with no
documented compatibility contract, so a strict compare fires on every upgrade — including ones
where nothing the SDK uses changed — and upstream removed `POST /version` entirely in v0.37.0, so
`CheckVersion` can no longer succeed against a current daemon. Drift detection instead lives in
`TestContract_VersionAlignment`, an integration test a maintainer runs deliberately, not something
`client.New` enforces. For a runtime check, compare `DaemonHealth().Version` / `.APIVersion`
against the constants yourself:

```go
h, _ := c.DaemonHealth(ctx)
if h.Version != client.ClientVersion || h.APIVersion != client.TestedAPIVersion {
    log.Printf("daemon %s/api %s differs from SDK-tested %s/api %s — behaviour may have drifted",
        h.Version, h.APIVersion, client.ClientVersion, client.TestedAPIVersion)
}
```

**How the SDK re-aligns when a newer `sbx` ships.** Maintainers run a re-sync loop, guarded by a
contract test:

1. Install the new `sbx`, then run the drift gate:
   `go test -tags integration -run TestContract_VersionAlignment ./internal/integration`.
   It compares the live daemon's `version` / `api_version` to the pinned constants and **fails on
   drift** with a remediation hint (set `SBX_ALLOW_VERSION_DRIFT=1` to downgrade to a warning
   while upgrading).
2. Regenerate the wire types: `go run ./internal/tools/dwarfgen -bin $(which sbx)`, then review
   the [`internal/api/types_gen.go`](internal/api/types_gen.go) diff. **Re-apply the manual
   reconciliation listed in that file's header** — generation reverts it, and the build then fails,
   because `Sandbox.Kits` depends on `SandboxInfo.Labels` being `*map[string]string`.
   **From v0.51.0 the release binary is stripped** — no symbol table, no DWARF — so dwarfgen
   cannot run. Compare a live `GET /sandbox/{name}` against `SandboxInfo` key by key instead, and
   diff the REST op set with `strings` (see REVERSE_ENGINEERING.md §4).
3. Reconcile [`docs/sbx-version-coverage.md`](docs/sbx-version-coverage.md) against the upstream
   release notes for the new version — the drift gate's failure message points here, so a sync
   that quietly misses features (as v0.35.0's did) gets caught.
4. Run the full `integration` suite against the new daemon, migrate any
   [stubbed endpoints](#known-deviations--limitations) that are now implemented, and bump
   `client.ClientVersion` / `client.TestedAPIVersion`.

So: **pin to a tested range, negotiate leniently at runtime, and re-sync deliberately** — the
contract test is what tells maintainers a re-sync is due.

## Known deviations & limitations

Verified live against `sandboxd` v0.42.1:

- **`CopyFrom` is REST and auto-starts the sandbox** — `GET /sandbox/{name}/files?path=…` works as
  of v0.37.0 (it was `404` through v0.35.0). `CopyFrom` starts a stopped sandbox first, matching
  `sbx cp`'s own behaviour; this differs from `exec`, which requires an explicit `WithAutoStart()`.
  `CopyTo` still shells out — there is no REST upload path. `CopyFrom` places no cap on extracted
  size.
- **`policy.List` and `policy.ProfileNames` are REST** — `GET /policy/network/rules` works as of
  v0.37.0 and always sends `type=all` (omitting it silently drops filesystem rules with no error).
  A shape change yields `client.ErrUnexpectedFormat`; use `policy.ListRaw` / `policy.Profiles` for
  the human text. `secret.List` reads `secret ls --json` since v0.42.0.
- **Profiles are empty without remote governance.** `policy.ProfileNames` returns names only —
  that is the daemon's own response shape, not a simplification here — and an ungoverned host has
  none. Toggling the local `feature.profiles` setting does not change that. `policy.Profiles` is
  the older text-returning call, kept (deprecated) so downstream callers still compile.
- **The two OAuth flows block on a human.** `secret.SetOAuth` and `mcp.Authorize` hand you the
  consent URL through an `onURL` callback and then wait on a loopback callback until someone
  approves. Give them a cancellable context. Their success path is the one thing in this SDK that
  could not be verified end to end — it needs a real browser and real credentials.
- **`DetectSetup` is read-only.** `sbx setup` is a wizard on a terminal and a detection report
  without one; the SDK forces the latter by handing the child an empty stdin. It never writes.
- **`SaveTemplate` requires a stopped sandbox** — the daemon refuses to snapshot a running one,
  and the CLI would otherwise block on an interactive stop prompt.
- **`UnpublishPort` is REST** — it first sends `GET /sandbox/{name}/ports` to resolve which keys
  match the spec, then `POST /sandbox/{name}/ports/unpublish` (body: a bare `[]PortKey` array);
  works as of v0.37.0. Since v0.42.0 a publish that names no protocol is `tcp4`, one IPv4 key, so
  a spec ending in `/tcp` does not match it — leave the protocol off.
- **`secret.SetCustom` is experimental.** Since v0.51.0 its value goes on stdin, not argv. A
  resolver (`FromRef` / `FromCommand`) keeps the secret out of the store too, but
  `FromCommand`'s command text is itself stored and displayed.
- **Kit signing is only half-verified.** Key-based signing of a local directory round-trips live,
  tampering included. Keyless signing needs an OIDC identity provider, and `kit sign`/`verify` on
  an OCI reference — plus `kit.Provenance` entirely — need a registry, which this SDK has never
  had reachable. A verification failure on the OCI path may therefore surface as a plain
  `*client.CLIError` rather than `client.ErrSignatureInvalid`: an error either way, never a false
  pass.
- **`mcp.List` and `mcp.Inspect` read `--json`**, which upstream added in v0.42.0;
  `mcp.AuthStatus` and `mcp.AuthRemove` use `--format json`. `mcp.Details.Fields` is deprecated —
  every field is now named. Register an OAuth server from code with `mcp.WithSkipAuth()`: it
  lists as `needs-auth` until `mcp.Authorize` runs, and `mcp.AuthStatus` confirms it.
- **`mcp.List` does not report a server's URL or command** — v0.39.0 dropped the endpoint from
  the listing, and the v0.42.0 JSON does not carry it either. `mcp.Server` has `Transport` and
  `Status` instead. Read the endpoint from `mcp.Inspect`.
- **`sbx mcp rm` on an unregistered name is an error** since v0.45.0 (it exited 0 before), for
  `mcp.Remove` and `mcp.RemoveRegistration` alike.
- **`secret.SetToken`/`SetRegistry` keep the secret off the argument vector** — both write the
  value to the child process's stdin rather than passing it as a CLI argument, so it does not
  appear in the host process list. `SetCustom` does the same since v0.51.0. Confirmed by a live run: `--force`
  **does** work on this stdin path, despite upstream's `--help` claiming it applies only "when
  `--token` is used".
- **`secret.SetToken`, `SetRegistry` and `Import` reject an existing entry** rather than
  overwriting it. Without `--force`, `sbx secret set`/`secret import` on an entry that already
  exists in the target scope prompts for confirmation; on non-interactive stdin that prompt reads
  EOF, cancels, and **exits 0 having stored nothing**. All three now check for an existing entry
  before invoking the CLI and return an error in that case instead. Pass `WithOverwrite()`
  (`SetToken`/`SetRegistry`) or `WithOverwriteExisting()` (`Import`) to opt into replacing it.
- **Two related paths may have the same silent-success shape, unverified.** `sbx` has a second
  overwrite prompt — `"%s OAuth token already exists. Overwrite? (y/N): "` — for OAuth-configured
  services; if `secret ls` doesn't surface those as rows, `SetToken` against such a service could
  still reach that prompt and exit 0 silently. That cannot be confirmed without running `sbx
  secret` against real credentials, so it is recorded as a known limitation rather than fixed
  here. (`set-custom` was probed at v0.51.0 and has no overwrite prompt: an existing env is an
  error unless its placeholder is repeated, which updates it.)
- **`settings`/`ssh` mutations are fire-and-forget** — `settings.Set/Unset` and
  `ssh.Enable/Disable/Setup` write host state (`settings.json`, `~/.ssh/config`) and return before
  the daemon's ~5s hot-reload; reads (`settings.Get/List`, `ssh.Enabled`) use `--json`.
  `ssh.Enable` sets only `feature.ssh` (SSH also needs `platform.allowExperimentalFeatures`, default true).
- **SSH connects by hostname** — v0.35.0 dropped the `ssh.port` loopback model; `ssh.Setup` writes a
  wildcard `Host *.sbx` block and you connect with `ssh <name>.sbx` (no port, no key). `ssh.TargetFor`
  builds that hostname.
- **`kit.Inspect` does not report a kit's files.** `sbx kit inspect --json` omits the `files/`
  payload, although `kit.Pack` writes it into the artifact. `Info` is a report, not the kit.
- **`kit.Push` and `kit.Pull` are unverified.** Neither has completed against a real OCI registry;
  both ship with argument-vector unit tests only. `Pull` does enforce `kit.allowedSources` (a
  forbidden reference is refused instantly, like `Inspect`); `Push` does not — it opens real
  network connections regardless of the reference's source and retries indefinitely against an
  unreachable target, with no output even under `--debug`. Callers of `Push` should pass a `ctx`
  with a deadline.
- **Cancelling a shell-out always returns, but not always cleanly.** On cancellation the SDK sends
  the child an interrupt and, if it has not exited within a 10s grace period, kills it and closes
  its pipes. So a `ctx` deadline does return control — a child that ignores the interrupt, or a
  grandchild holding the output pipe, no longer blocks the call forever. The trade-off: if the
  command itself succeeds but leaves a grandchild on the pipe past that grace period, the call
  reports a `client.CLIError` with `ExitCode -1` rather than success.
- **Local kit paths are made absolute.** `AddKit` and `WithKit` rewrite a reference that exists on
  disk. The daemon records the kit list verbatim and resolves a relative path against its own
  working directory, which would record a path that does not exist and break every later add.
- **`Sandbox.AddKit` cannot apply every kit.** The CLI refuses, pre-flight, any kit declaring
  `credentials`, `publishedPorts`, `volumes`, `commands.startup` or `commands.initFiles`; the
  CLI's own remedy is to recreate the sandbox from scratch via `sbx rm` + `sbx create --kit` to
  use this kit.
- **`Sandbox.Kits` reads a label.** If upstream renames `com.docker.sandbox.kits`, it returns empty
  rather than an error.

See the design spec and Plan 2 doc under [`docs/`](docs/) for the full rationale.
