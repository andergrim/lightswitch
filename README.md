# lightswitch

`lightswitch` is a small Unix-style tool for switching desktop applications between light and dark mode by running configured shell scripts.

## Usage

```sh
lightswitch --dark
lightswitch --light
lightswitch --toggle
```

Manage active scripts:

```sh
lightswitch --activate terminal
lightswitch --activate editor --prio 10
lightswitch --deactivate terminal
lightswitch --renumber
```

Print log output to the terminal as well as the system log:

```sh
lightswitch --toggle --debug
```

## Configuration

Configuration lives in:

```sh
$XDG_CONFIG_HOME/lightswitch
```

If `XDG_CONFIG_HOME` is not set, Go's platform config directory is used.

Directory layout:

```text
lightswitch/
  scripts/
  lightswitch.d/
  state
```

`scripts/` contains executable scripts. Each script receives one argument:

```text
dark
light
```

`lightswitch.d/` contains symlinks to active scripts. Active entries may be prefixed with a priority:

```text
20-terminal
25-editor
```

Lower priorities run first. Entries with the same priority run alphabetically. Entries without a priority run last.

## Scripts

Example script:

```sh
#!/bin/sh
echo "Switching terminal to $1"
```

Install it:

```sh
mkdir -p "$XDG_CONFIG_HOME/lightswitch/scripts"
cp examples/scripts/terminal "$XDG_CONFIG_HOME/lightswitch/scripts/terminal"
lightswitch --activate terminal
```

## State

`lightswitch --toggle` stores the current mode in:

```text
$XDG_CONFIG_HOME/lightswitch/state
```

If no state file exists, toggle assumes the current mode is light and switches to dark.

## Development

Run tests:

```sh
go test ./...
```

Build:

```sh
go build .
```
