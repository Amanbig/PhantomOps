# PhantomOps v0.6.0 👻

PhantomOps **v0.6.0** adds an **Alertmanager connection**, **flags incidents that keep coming back**, and fixes **unrelated error logs being pinned on another service's incident**. PhantomOps is now also available from the **Snap Store**.

---

### ✨ New

#### Alertmanager connection
- New connection type: **Alertmanager**. Add it under **Connections → Add connection** with its URL (for example `http://localhost:9093`).
- Every alert firing right now becomes an event on the incident timeline, so it is correlated with what Docker, Kubernetes, Nomad, Loki and SSH saw at the same time.
- **Silenced and inhibited alerts are skipped.** A silence means your team already knows.
- The alert's `severity` label sets the event severity (`critical` or `page` is critical, `info` or `none` is info, anything else is a warning). The `summary` annotation (or `description`) is the detail, with the time the alert started firing.
- Read-only: PhantomOps only calls `GET /api/v2/alerts`. It never creates silences or changes anything in Alertmanager.
- Works through a saved SSH connection like Prometheus and Loki, is found by **Detect local services** on `localhost:9093`, and can be tried with `phantom-collect -source alertmanager`.
- Not supported yet: an Alertmanager that needs a login (basic auth or a token).

#### Incidents that keep coming back
- An incident that was seen before now shows **🔁 N× in 30 days** on the Incidents page and in History.
- The count covers the kept history (30 days): every earlier time the same incident (same environment and title) appeared, including comebacks days later, not only within the 30-minute "back again" window.
- Desktop and webhook notifications for a new or returning incident add **(seen N× in 30 days)** to the title.
- Nothing new is stored: the number is worked out from the history you already have, so it shows up for past incidents straight after the update.

#### Snap Store
- On Linux: `sudo snap install phantomops`. A Snap install is updated by Snap (`sudo snap refresh phantomops`); the in-app updater says so instead of offering a download.

---

### 🔧 Fixes

#### Unrelated error logs no longer join another service's incident
- When one service failed (for example a crash or an OOM kill) and a different service happened to log errors around the same time, those error logs were attached to the failing service's incident. The root cause then cited evidence that had nothing to do with it.
- A service that only shows error log lines now joins another service's incident only when its logs name that service (for example `connect to api:8080 refused`). Otherwise it gets an incident of its own.
- Real chains are kept together as before, such as "api runs out of memory → proxy returns 502".

---

### 🧪 Internal
- New tests for the "resolved" notification: a scan where a source failed never resolves an incident, a cleared incident resolves exactly once, and Slack, Discord and generic webhook messages render it as "✅ Resolved".
- New tests for the Alertmanager collector (real `/api/v2/alerts` payload, skipping suppressed alerts, severity mapping, failure when unreachable, SSH tunnel) and for recurrence counting (comeback within the window, comeback days later, unrelated incidents, the 30-day limit).
- New engine tests and scenarios for error-log-only services next to an unrelated failure.
- Checked against a real Alertmanager container: a firing alert came through and a silenced one was skipped.
- Checked in a headless browser with stand-in data: the Alertmanager card in Add connection and the recurrence tag on Incidents and History.
- **Not tested:** an Alertmanager behind a login, recurrence counting over real days in the installed app, delivery to a real Slack or Discord channel, and the installed app on Windows and macOS.

---

### 📦 Downloads
- **Linux**: `phantomops-linux-amd64.deb`, `phantomops-linux-amd64.rpm`, `phantomops-linux-amd64.tar.gz`, or `sudo snap install phantomops`
- **Windows**: `phantomops-windows-amd64-installer.exe`, `phantomops-windows-amd64.zip`
- **macOS**: `phantomops-darwin-universal.dmg`, `phantomops-darwin-universal.zip`
- `SHA256SUMS`: checksums for every file above

### 📄 License
PhantomOps is open source under the **Apache License 2.0**.
