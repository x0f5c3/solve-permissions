# solve-permissions

Small CLI to add a user to the group owning a serial device (e.g. /dev/ttyACM0).

Usage:

Interactive (prompts for device):

```bash
./bin/solve-permissions
```

Non-interactive via env var:

```bash
SOLVE_DEVICE=/dev/ttyUSB0 ./bin/solve-permissions
```

Nushell callers or wrappers can set `SOLVE_FROM_NUSHELL=1` and the binary
will write a marker file into `$XDG_RUNTIME_DIR` or `/tmp` named
`solve_permissions_<user>.group` containing the group name so a wrapper can
call `newgrp` in the invoking shell.
