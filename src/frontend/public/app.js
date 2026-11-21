const eventsContainer = document.getElementById("events-container");
const replicaEl = document.getElementById("replica-id");
const statusBanner = document.getElementById("status-banner");
const refreshBtn = document.getElementById("refresh-btn");

const dialog = document.getElementById("register-dialog");
const dialogEventName = document.getElementById("dialog-event-name");
const dialogError = document.getElementById("dialog-error");
const dialogCloseBtn = document.getElementById("dialog-close-btn");
const dialogCancelBtn = document.getElementById("dialog-cancel-btn");
const registerForm = document.getElementById("register-form");
const regEventIdInput = document.getElementById("reg-event-id");
const regNameInput = document.getElementById("reg-name");
const regEmailInput = document.getElementById("reg-email");
const regSubmitBtn = document.getElementById("reg-submit-btn");

let lastTriggerButton = null;

function formatDate(iso) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    timeZoneName: "short",
  });
}

function escapeHtml(str) {
  return String(str)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function showBanner(type, htmlContent) {
  statusBanner.className = `banner banner--${type}`;
  statusBanner.innerHTML = htmlContent;
}

function clearBanner() {
  statusBanner.className = "banner hidden";
  statusBanner.textContent = "";
}

function renderLoading() {
  eventsContainer.innerHTML = `
    <div class="state-panel">
      <p class="state-panel__title">Loading open events...</p>
      <p class="state-panel__body">Fetching the latest schedule from registrationservice.</p>
    </div>
  `;
}

function renderEmpty() {
  eventsContainer.innerHTML = `
    <div class="state-panel">
      <p class="state-panel__title">No events published yet</p>
      <p class="state-panel__body">An admin needs to create at least one event before attendees can register.</p>
      <a href="/admin" class="btn-primary">Open Admin Console</a>
    </div>
  `;
}

function renderError(message) {
  eventsContainer.innerHTML = `
    <div class="state-panel">
      <p class="state-panel__title">Could not load events</p>
      <p class="state-panel__body">${escapeHtml(message)}</p>
      <button type="button" id="retry-load-btn" class="btn-primary">Try Again</button>
    </div>
  `;
  const retryBtn = document.getElementById("retry-load-btn");
  if (retryBtn) {
    retryBtn.addEventListener("click", loadEvents);
  }
}

function openRegisterModal(ev, triggerBtn) {
  lastTriggerButton = triggerBtn;
  regEventIdInput.value = String(ev.id);
  dialogEventName.textContent = `${ev.title} (${formatDate(ev.event_date)})`;
  dialogError.className = "banner banner--error hidden";
  dialogError.textContent = "";
  registerForm.reset();
  regEventIdInput.value = String(ev.id);
  dialog.showModal();
  regNameInput.focus();
}

function closeRegisterModal() {
  if (dialog.open) {
    dialog.close();
  }
  if (lastTriggerButton) {
    lastTriggerButton.focus();
    lastTriggerButton = null;
  }
}

function renderEvents(events) {
  if (!events || events.length === 0) {
    renderEmpty();
    return;
  }

  const grid = document.createElement("div");
  grid.className = "event-grid";

  events.forEach((ev) => {
    const isFull = ev.remaining_seats <= 0;
    const card = document.createElement("article");
    card.className = "card";

    card.innerHTML = `
      <div>
        <h3 class="card__title">${escapeHtml(ev.title)}</h3>
        <p class="card__meta">${escapeHtml(formatDate(ev.event_date))}</p>
        <p class="card__desc">${escapeHtml(ev.description || "Open session.")}</p>
      </div>
      <div class="card__footer">
        <span class="seat-count ${isFull ? "seat-count--full" : ""}">
          ${isFull ? "Sold out" : `${ev.remaining_seats} of ${ev.capacity} seats left`}
        </span>
        <button type="button" class="btn-primary" ${isFull ? "disabled" : ""}>
          ${isFull ? "Full" : "Register"}
        </button>
      </div>
    `;

    const btn = card.querySelector("button");
    if (!isFull) {
      btn.addEventListener("click", () => openRegisterModal(ev, btn));
    }
    grid.appendChild(card);
  });

  eventsContainer.innerHTML = "";
  eventsContainer.appendChild(grid);
}

async function loadEvents() {
  renderLoading();
  try {
    const res = await fetch("/api/events");
    const handledBy = res.headers.get("X-Handled-By");
    const data = await res.json();
    if (handledBy || data.handled_by) {
      replicaEl.textContent = handledBy || data.handled_by;
    }
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    renderEvents(data.events);
  } catch (err) {
    replicaEl.textContent = "unavailable";
    renderError(err.message || "Network error while contacting registrationservice.");
  }
}

registerForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  dialogError.className = "banner banner--error hidden";
  dialogError.textContent = "";

  const eventId = regEventIdInput.value;
  const name = regNameInput.value.trim();
  const email = regEmailInput.value.trim();

  if (!name || !email) {
    dialogError.textContent = "Please enter both your name and email address.";
    dialogError.className = "banner banner--error";
    return;
  }

  regSubmitBtn.disabled = true;
  regSubmitBtn.textContent = "Submitting...";

  try {
    const res = await fetch(`/api/events/${encodeURIComponent(eventId)}/registrations`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name, email }),
    });
    const handledBy = res.headers.get("X-Handled-By");
    const data = await res.json();
    if (handledBy || data.handled_by) {
      replicaEl.textContent = handledBy || data.handled_by;
    }
    if (!res.ok) {
      throw new Error(data.error || `Registration failed (HTTP ${res.status})`);
    }

    closeRegisterModal();
    showBanner(
      "success",
      `Registration #${escapeHtml(data.registration.id)} accepted for <strong>${escapeHtml(data.event_title)}</strong> (handled by <code>${escapeHtml(handledBy || data.handled_by || "unknown")}</code>). Confirmation email queued: check <a href="http://localhost:8025" target="_blank" rel="noopener noreferrer">Mailpit Inbox</a>.`
    );
    await loadEvents();
  } catch (err) {
    dialogError.textContent = err.message || "Could not complete registration.";
    dialogError.className = "banner banner--error";
  } finally {
    regSubmitBtn.disabled = false;
    regSubmitBtn.textContent = "Confirm Registration";
  }
});

dialogCloseBtn.addEventListener("click", closeRegisterModal);
dialogCancelBtn.addEventListener("click", closeRegisterModal);
dialog.addEventListener("cancel", (e) => {
  e.preventDefault();
  closeRegisterModal();
});

refreshBtn.addEventListener("click", () => {
  clearBanner();
  loadEvents();
});

loadEvents();
