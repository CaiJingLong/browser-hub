# Security policy

Browser Hub is intended for a trusted, single-user workstation. Run it as the desktop user. A browser with remote debugging enabled can expose everything available in that profile. Only connect clients you trust to operate that browser.

- Keep CDP and the Playwriter relay on loopback. Do not publish or tunnel them. Other local processes may reach loopback endpoints. The private Unix socket or Windows named pipe protects lifecycle commands only.
- Use fresh named profiles. Never point the data root at a synchronized directory or the browser's default user-data directory. Keep profile data, endpoints, account identifiers and logs out of source control.
- Pair the daily browser explicitly. Review extension permissions and the tabs you share. Disable the extension to revoke browser access. Changing the key alone does not terminate existing connections.
- Only enable MCP for trusted agents. The execute tool runs code in the upstream Playwriter environment. Browser Hub does not sandbox that code or protect against other software running as you.
- Stop clients before switching modes. Browser shutdown can interrupt unsaved work.
- Keep dashboard links private. Anyone with the full link and access to the local listener can control managed profiles and read their CDP endpoints. Do not put these links in logs or screenshots. Run `bh ui` again to invalidate the previous listener. Unpairing removes the saved route but does not revoke open connections.

For a private report use GitHub's **Security → Report a vulnerability** when available, or contact the maintainer privately via their GitHub profile. Avoid account data, credentials and private browsing content in reports. The main branch receives fixes.
