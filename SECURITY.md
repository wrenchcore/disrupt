# Security

Report a vulnerability privately through [GitHub Security Advisories](https://github.com/wrenchcore/disrupt/security/advisories/new). Do not open a public issue for it.

Say which commit you use, what an attacker can do, and the file or steps that show it.

## What counts

- A `.fat`, `.dat`, `.rml` or `.xbg` file that makes the library crash, hang, read or write out of bounds, or allocate memory out of proportion to its size.
- `native/fat.c` reading or writing out of bounds on any input.
