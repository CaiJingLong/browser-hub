# Security policy

Browser Hub is intended for a trusted, single-user workstation. Run it as the desktop user. A browser with remote debugging enabled can expose everything available in that profile. Only connect clients you trust to operate that browser.

- Keep CDP and the Playwriter relay on loopback. Do not publish or tunnel them. Other local processes may reach loopback endpoints. The private Unix socket or Windows named pipe protects lifecycle commands only.
- Use fresh named profiles. Never point the data root at a synchronized directory or the browser's default user-data directory. Keep profile data, endpoints, account identifiers and logs out of source control.
- Pair the daily browser explicitly. Review extension permissions and the tabs you share. An online, paired Playwriter extension can open a new controlled tab in that profile even when zero existing tabs are shared, so disable or disconnect the extension whenever you want to block all daily-browser access. Changing the key alone does not terminate existing connections.
- Install the Skill only for the chosen agent and scope. Its optional helper can change settings or labels by requesting a fresh dashboard link locally. This rotates dashboard authorization. The read-only doctor and managed CDP verification do not rotate links.
- Use trusted absolute executable paths for the separately installed adapter and Playwriter. The core never downloads them. Only enable MCP for trusted agents. The execute tool runs code in the upstream Playwriter environment. Browser Hub does not sandbox that code or protect against other software running as you.
- Stop clients before switching modes. Browser shutdown can interrupt unsaved work.
- Keep full dashboard links private. Anyone with a valid link and local listener access can control managed profiles and read their CDP endpoints. Only open the dashboard in a trusted profile. Authorization is stored in browser local storage for that origin and expires on the server after eight hours, on restart or when a fresh link is requested. Never share the dashboard tab or grant an agent access to its storage. Unpairing removes the saved route but does not revoke open connections.

For a private report use GitHub's **Security → Report a vulnerability** when available, or contact the maintainer privately via their GitHub profile. Avoid account data, credentials and private browsing content in reports. The main branch receives fixes.
