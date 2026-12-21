[![codecov](https://codecov.io/gh/rumstead/kubectl-safe/branch/main/graph/badge.svg)](https://codecov.io/gh/rumstead/kubectl-safe)
[![Go Report Card](https://goreportcard.com/badge/github.com/rumstead/kubectl-safe)](https://goreportcard.com/report/github.com/rumstead/kubectl-safe)

# kubectl-safe
A kubectl plugin to prevent shooting yourself in the foot with edit commands

## Installation
### Go 
```
go install github.com/rumstead/kubectl-safe@latest
```
### Krew
```shell
❯ kubectl krew install safe
Updated the local copy of plugin index.
Installing plugin: safe
Installed plugin: safe
\
 | Use this plugin:
 | 	kubectl safe
 | Documentation:
 | 	https://github.com/rumstead/kubectl-safe
/
WARNING: You installed plugin "safe" from the krew-index plugin repository.
   These plugins are not audited for security by the Krew maintainers.
   Run them at your own risk.
```

## Usage
After installing, make sure your `$GOBIN` is on your path. 

You can also alias `kubectl safe` as `k`, `kubectl`, or `ks`.
```shell
# You should pick one :)
alias k="kubectl safe"
alias kubectl="kubectl safe"
alias ks="kubectl safe"
```

Use `kubectl safe` just like you would `kubectl`. Read-only commands run straight through. Anything else shows what it is about to run and where, then waits for an answer.

```shell
$ kubectl safe get pod -n kube-system
NAME                                     READY   STATUS    RESTARTS         AGE
coredns-78fcd69978-xwdt4                 1/1     Running   10 (2d4h ago)    57d

$ kubectl safe delete pod -n kube-system coredns-78fcd69978-xwdt4
  context:    docker-desktop (https://kubernetes.docker.internal:6443)
  namespace:  kube-system
  command:    kubectl delete pod -n kube-system coredns-78fcd69978-xwdt4

Continue? [y/N] n
Not running command.

$ kubectl safe delete pods --all -n kube-system
  context:    docker-desktop (https://kubernetes.docker.internal:6443)
  namespace:  kube-system
  command:    kubectl delete pods --all -n kube-system
  warning:    --all
  preview:    would delete 9: pod/coredns-78fcd69978-xwdt4, pod/coredns-78fcd69978-zxj4q, pod/etcd-docker-desktop, pod/kube-apiserver-docker-desktop, pod/kube-controller-manager-docker-desktop (4 more)

Type "docker-desktop" to continue:
```

The context, server and namespace come from the kubeconfig and honor `--context`, `--kubeconfig` and `-n`.

The prompt is written to stderr and the answer is read from the terminal, so pipes work in both directions:

```shell
$ cat pod.yaml | kubectl safe apply -f -
$ kubectl safe delete pod foo -o name | tee deleted.txt
```

A declined prompt exits 1. With no terminal to ask on, the command is refused unless `--yes` is passed.

## Tiers

| Tier | Prompt |
|------|--------|
| `none` | Runs without asking |
| `confirm` | `y` to continue |
| `strict` | Type the context name to continue |

Every context is `confirm` unless the [config file](#config-file) says otherwise. A command on a `confirm` context is raised to `strict` when it reaches further than one named object:

- `--all`, `-A`/`--all-namespaces` or `-l`/`--selector`
- `--force` or `--grace-period=0`
- `-f` pointing at a directory, or `-k`
- `delete` of a namespace, node, CRD or persistent volume

A context that cannot be resolved is `strict`. A `none` context is never raised.

These never prompt: the [default safe commands](pkg/cmd/safe/commands.go), read-only subcommands (`rollout status`, `rollout history`, `auth can-i`, `auth whoami`, `apply view-last-applied`), `--help`, and `--dry-run=client` or `--dry-run=server`.

## Shell completion
Shell completion works out of the box. `kubectl-safe` proxies `__complete` and `__completeNoDesc`
requests directly to `kubectl`, so completions for resources, namespaces, and flags all work
transparently with no extra setup.

If you use an alias (e.g., `alias k="kubectl safe"`), you can wire up completions:
```shell
# bash
complete -o default -F __start_kubectl k

# zsh
compdef k=kubectl
```

## Flags

| Flag | Description |
|------|-------------|
| `--yes`, `-y` | Skip the confirmation prompt on any tier (useful for scripts/CI) |

```shell
$ kubectl safe delete pod -n kube-system coredns-78fcd69978-xwdt4 --yes
pod "coredns-78fcd69978-xwdt4" deleted
```

`--yes` and `-y` after `--` belong to the remote command and are passed through.

## Configuration
### Config file
`~/.kube/safe.yaml`, or the path in `KUBECTL_SAFE_CONFIG`. Every field is optional.

```yaml
# tier for contexts no rule matches: none, confirm or strict
defaultTier: confirm
# first match wins, globs follow https://pkg.go.dev/path#Match
contexts:
  - match: "kind-*"
    tier: none
  - match: "docker-desktop"
    tier: none
  - match: "*prod*"
    tier: strict
commands:
  # added to the default safe commands
  safe: [scale]
  # prompt even though they are safe by default
  unsafe: [port-forward]
# list what a delete would remove, from a server dry run: none, strict or always
preview: strict
```

A config file that does not parse, or has an unknown field, stops the command.

### Environment variables
`KUBECTL_SAFE_COMMANDS` and `KUBECTL_UNSAFE_COMMANDS` are each a csv of kubectl commands or a path to a file with one command per line.

- `KUBECTL_SAFE_COMMANDS` replaces the safe commands: only the listed commands run without a prompt.
- `KUBECTL_UNSAFE_COMMANDS` takes precedence over everything else: only the listed commands prompt.

```shell
$ export KUBECTL_SAFE_COMMANDS=version,config
$ kubectl safe get pod
  context:    docker-desktop (https://kubernetes.docker.internal:6443)
  namespace:  default
  command:    kubectl get pod

Continue? [y/N]
```

```shell
$ export KUBECTL_UNSAFE_COMMANDS=version,get
$ kubectl safe delete pod -n kube-system coredns-d76bd69b-4cngl
pod "coredns-d76bd69b-4cngl" deleted
```

```shell
$ cat /tmp/valid-commands.txt
# lines starting with # are skipped
get
version
$ export KUBECTL_SAFE_COMMANDS=/tmp/valid-commands.txt
```

## Check mode
`kubectl safe check -- <kubectl args>` prints the tier a command would get and exits without running it. It reads the kubeconfig and never contacts the cluster.

```shell
$ kubectl safe check -- delete pods --all -n payments
strict: delete on docker-desktop (--all)

$ kubectl safe check -o json -- --context prod delete pod api-0
{"tier":"strict","verb":"delete","context":"prod","server":"https://10.2.0.1:6443","reasons":["context matches \"*prod*\""]}
```

| Exit code | Meaning |
|-----------|---------|
| 0 | `none`, would run without asking |
| 10 | `confirm` |
| 11 | `strict` |
| 1 | Error |

`--yes` in the checked arguments does not change the result.

## Scripts and AI agents
`kubectl safe` is a speed bump for an operator at a terminal. It is not an access control: anything that can run `kubectl safe` can also run `kubectl`, or pass `--yes`. Limit what a script or an agent can change with the RBAC on its credentials.

Check mode lets an agent harness reuse the same classification to decide when to hand a command to a human. A pre-execution hook can run `kubectl safe check -- <args>` and ask for approval on any non-zero exit. Treat exit code 1 as "ask", never as "allow".


## Similar plugins
1. https://github.com/kubernetes-sigs/krew-index/blob/master/plugins/prompt.yaml
