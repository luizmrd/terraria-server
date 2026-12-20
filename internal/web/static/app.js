(() => {
  const MAX_LOG_LINES = 250;

  const loginView = document.getElementById("login-view");
  const dashboardView = document.getElementById("dashboard-view");
  const loginForm = document.getElementById("login-form");
  const passwordInput = document.getElementById("password-input");
  const loginBtn = document.getElementById("login-btn");
  const loginError = document.getElementById("login-error");
  const logoutBtn = document.getElementById("logout-btn");

  const statusBadge = document.getElementById("status-badge");
  const lastMessageEl = document.getElementById("last-message");
  const connectionEl = document.getElementById("connection-indicator");
  const startBtn = document.getElementById("start-btn");
  const stopBtn = document.getElementById("stop-btn");

  const playerCountEl = document.getElementById("player-count");
  const playerListEl = document.getElementById("player-list");
  const idleTimerEl = document.getElementById("idle-timer");
  const idleDescEl = document.getElementById("idle-desc");
  const uptimeEl = document.getElementById("uptime");
  const memPercentEl = document.getElementById("mem-percent");
  const memBarEl = document.getElementById("mem-bar");
  const memDetailEl = document.getElementById("mem-detail");
  const cpuPercentEl = document.getElementById("cpu-percent");
  const cpuBarEl = document.getElementById("cpu-bar");
  const cpuDetailEl = document.getElementById("cpu-detail");
  const deathsDateEl = document.getElementById("deaths-date");
  const deathsTotalEl = document.getElementById("deaths-total");
  const deathsListEl = document.getElementById("deaths-list");
  const logsContainer = document.getElementById("logs-container");
  const autoScrollCheckbox = document.getElementById("autoscroll-checkbox");

  let eventSource = null;
  let authRequired = false;
  let reconnectTimer = null;

  const STATE_META = {
    stopped: { label: "Parado", className: "badge-stopped" },
    starting: { label: "Iniciando", className: "badge-starting" },
    running: { label: "Online", className: "badge-running" },
    stopping: { label: "Salvando e desligando", className: "badge-stopping" },
  };

  function formatMMSS(totalSec) {
    const sec = Math.max(0, Math.floor(totalSec));
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  }

  function formatHHMMSS(totalSec) {
    const sec = Math.max(0, Math.floor(totalSec));
    const h = Math.floor(sec / 3600);
    const m = Math.floor((sec % 3600) / 60);
    const s = sec % 60;
    return `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  }

  function formatBytes(bytes) {
    const value = Number(bytes) || 0;
    const GB = 1024 * 1024 * 1024;
    const MB = 1024 * 1024;
    if (value >= GB) {
      return `${(value / GB).toFixed(2).replace(".", ",")} GB`;
    }
    return `${Math.round(value / MB)} MB`;
  }

  function formatDateBR(isoDate) {
    if (!isoDate || typeof isoDate !== "string") return "Hoje";
    const parts = isoDate.split("-");
    if (parts.length !== 3) return isoDate;
    return `${parts[2]}/${parts[1]}/${parts[0]}`;
  }

  function applyBarLevel(el, percent) {
    const clamped = Math.max(0, Math.min(100, Number(percent) || 0));
    el.style.width = `${clamped.toFixed(1)}%`;
    el.classList.remove("fill-ok", "fill-warn", "fill-crit");
    if (clamped >= 90) {
      el.classList.add("fill-crit");
    } else if (clamped >= 70) {
      el.classList.add("fill-warn");
    } else {
      el.classList.add("fill-ok");
    }
  }

  function showLogin(message = "") {
    disconnectEvents();
    dashboardView.classList.add("hidden");
    loginView.classList.remove("hidden");
    logoutBtn.classList.add("hidden");
    if (message) {
      loginError.textContent = message;
      loginError.classList.remove("hidden");
    } else {
      loginError.classList.add("hidden");
    }
    passwordInput.focus();
  }

  function showDashboard() {
    loginView.classList.add("hidden");
    dashboardView.classList.remove("hidden");
    logoutBtn.classList.toggle("hidden", !authRequired);
    clearLogs();
    connectEvents();
  }

  function clearLogs() {
    logsContainer.innerHTML = "";
  }

  function appendLog(entry) {
    if (!entry) return;
    const row = document.createElement("div");
    row.className = "log-line";

    const timeEl = document.createElement("span");
    timeEl.className = "log-time";
    timeEl.textContent = entry.time || "";

    const textEl = document.createElement("span");
    textEl.className = "log-text";
    textEl.textContent = entry.line || "";

    row.appendChild(timeEl);
    row.appendChild(textEl);
    logsContainer.appendChild(row);

    while (logsContainer.children.length > MAX_LOG_LINES) {
      logsContainer.removeChild(logsContainer.firstChild);
    }

    if (autoScrollCheckbox.checked) {
      logsContainer.scrollTop = logsContainer.scrollHeight;
    }
  }

  function renderStatus(status) {
    if (!status) return;
    const meta = STATE_META[status.state] || STATE_META.stopped;

    statusBadge.textContent = meta.label;
    statusBadge.className = `badge ${meta.className}`;

    lastMessageEl.textContent = status.last_message || meta.label;

    startBtn.disabled = status.state !== "stopped";
    stopBtn.disabled = status.state === "stopped" || status.state === "stopping";

    const players = Array.isArray(status.players) ? status.players : [];
    const count = typeof status.player_count === "number" ? status.player_count : players.length;
    playerCountEl.textContent = String(count);

    playerListEl.innerHTML = "";
    if (players.length === 0) {
      const emptyItem = document.createElement("li");
      emptyItem.className = "muted";
      emptyItem.textContent = "Nenhum jogador online";
      playerListEl.appendChild(emptyItem);
    } else {
      for (const name of players) {
        const item = document.createElement("li");
        item.className = "player-item";
        item.textContent = name;
        playerListEl.appendChild(item);
      }
    }

    const timeoutMin = status.idle_timeout_sec
      ? Math.max(1, Math.round(status.idle_timeout_sec / 60))
      : 5;

    if (status.state === "running" && status.idle_shutdown_in_sec !== null && status.idle_shutdown_in_sec !== undefined) {
      idleTimerEl.textContent = formatMMSS(status.idle_shutdown_in_sec);
      idleDescEl.textContent = "Nenhum jogador online — desligando ao zerar.";
    } else if (status.state === "running" && count > 0) {
      idleTimerEl.textContent = "Desativado";
      idleDescEl.textContent = "Desativado — jogadores online.";
    } else if (status.state === "starting") {
      idleTimerEl.textContent = "Aguardando";
      idleDescEl.textContent = `Será ativado após ${timeoutMin} min sem jogadores.`;
    } else {
      idleTimerEl.textContent = "Inativo";
      idleDescEl.textContent = `Desliga após ${timeoutMin} min sem jogadores.`;
    }

    uptimeEl.textContent = formatHHMMSS(status.uptime_sec || 0);

    const res = status.resources;
    if (res) {
      const memPct = Number(res.mem_percent) || 0;
      const cpuPct = Number(res.cpu_percent) || 0;
      const memUsed = Number(res.mem_used_bytes) || 0;
      const memLimit = Number(res.mem_limit_bytes) || 0;
      const cpuUsed = Number(res.cpu_used_cores) || 0;
      const cpuLimit = Number(res.cpu_limit_cores) || 1;

      memPercentEl.textContent = `${memPct.toFixed(1).replace(".", ",")}%`;
      applyBarLevel(memBarEl, memPct);
      memDetailEl.textContent = memLimit > 0
        ? `${formatBytes(memUsed)} / ${formatBytes(memLimit)}`
        : `${formatBytes(memUsed)}`;

      cpuPercentEl.textContent = `${cpuPct.toFixed(1).replace(".", ",")}%`;
      applyBarLevel(cpuBarEl, cpuPct);
      cpuDetailEl.textContent = `${cpuUsed.toFixed(2)} / ${cpuLimit.toFixed(2)} vCPU`;
    }

    const deaths = status.deaths;
    if (deaths) {
      deathsDateEl.textContent = `Placar de ${formatDateBR(deaths.date)}`;
      deathsTotalEl.textContent = `Total: ${Number(deaths.total) || 0}`;

      const list = Array.isArray(deaths.players) ? deaths.players : [];
      deathsListEl.innerHTML = "";
      for (const entry of list) {
        const count = Number(entry.deaths) || 0;
        const card = document.createElement("div");
        card.className = count > 0 ? "death-item has-deaths" : "death-item";

        const nameEl = document.createElement("span");
        nameEl.className = "death-name";
        nameEl.textContent = entry.name || "";

        const countEl = document.createElement("span");
        countEl.className = "death-count";
        countEl.textContent = String(count);

        card.appendChild(nameEl);
        card.appendChild(countEl);
        deathsListEl.appendChild(card);
      }
    }
  }

  function disconnectEvents() {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
    if (eventSource) {
      eventSource.close();
      eventSource = null;
    }
  }

  async function verifySessionOrReconnect() {
    try {
      const res = await fetch("/api/status", { credentials: "same-origin" });
      if (res.status === 401) {
        showLogin("Sessão expirada. Faça login novamente.");
        return;
      }
      if (res.ok) {
        const status = await res.json();
        renderStatus(status);
      }
    } catch {
      // Ignore transient network errors; SSE reconnect handles recovery.
    }

    disconnectEvents();
    reconnectTimer = setTimeout(() => {
      if (!dashboardView.classList.contains("hidden")) {
        clearLogs();
        connectEvents();
      }
    }, 3000);
  }

  function connectEvents() {
    disconnectEvents();
    connectionEl.textContent = "Conectando ao stream de eventos...";

    eventSource = new EventSource("/api/events");

    eventSource.onopen = () => {
      connectionEl.textContent = "Atualização em tempo real ativa";
    };

    eventSource.onmessage = (event) => {
      try {
        const payload = JSON.parse(event.data);
        if (payload.type === "status") {
          renderStatus(payload.status);
        } else if (payload.type === "log") {
          appendLog(payload.log);
        }
      } catch {
        // Ignore malformed event payloads.
      }
    };

    eventSource.onerror = () => {
      connectionEl.textContent = "Conexão perdida. Reconectando...";
      verifySessionOrReconnect();
    };
  }

  async function triggerAction(url, button) {
    button.disabled = true;
    try {
      const res = await fetch(url, {
        method: "POST",
        credentials: "same-origin",
      });
      if (res.status === 401) {
        showLogin("Sessão expirada. Faça login novamente.");
        return;
      }
      const data = await res.json().catch(() => ({}));
      if (data.status) {
        renderStatus(data.status);
      }
      if (data.error) {
        lastMessageEl.textContent = `Erro: ${data.error}`;
      } else if (data.message) {
        lastMessageEl.textContent = data.message;
      }
    } catch {
      lastMessageEl.textContent = "Falha de comunicação com a API.";
    }
  }

  loginForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    loginBtn.disabled = true;
    loginError.classList.add("hidden");

    try {
      const res = await fetch("/api/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "same-origin",
        body: JSON.stringify({ password: passwordInput.value }),
      });

      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        loginError.textContent = data.error || "Não foi possível entrar.";
        loginError.classList.remove("hidden");
        passwordInput.select();
        return;
      }

      passwordInput.value = "";
      showDashboard();
    } catch {
      loginError.textContent = "Erro de rede ao tentar autenticar.";
      loginError.classList.remove("hidden");
    } finally {
      loginBtn.disabled = false;
    }
  });

  logoutBtn.addEventListener("click", async () => {
    try {
      await fetch("/api/logout", {
        method: "POST",
        credentials: "same-origin",
      });
    } finally {
      showLogin();
    }
  });

  startBtn.addEventListener("click", () => triggerAction("/api/start", startBtn));
  stopBtn.addEventListener("click", () => triggerAction("/api/stop", stopBtn));

  async function init() {
    try {
      const res = await fetch("/api/auth", { credentials: "same-origin" });
      if (!res.ok) {
        throw new Error("auth check failed");
      }
      const data = await res.json();
      authRequired = Boolean(data.auth_required);
      if (authRequired && !data.authenticated) {
        showLogin();
      } else {
        showDashboard();
      }
    } catch {
      showLogin("Não foi possível verificar autenticação.");
    }
  }

  init();
})();
