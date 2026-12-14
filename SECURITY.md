# Security policy

Please report vulnerabilities privately through
[GitHub security advisories](https://github.com/cashstratum/cashtop/security/advisories/new).
Do not open a public issue for a security problem.

Include the cashtop version, what you found and how to reproduce it. You will get a response as
soon as possible, and a fix is released before details are made public.

cashtop reads a pool's log files and calls a read-only allowlist of node RPC methods. Reports that
show it writing to a pool install (outside opt-in log rotation) or calling a mutating RPC method
are especially welcome.
