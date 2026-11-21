const TOKEN_KEY = "eventify_admin_jwt";

const loginSection = document.getElementById("login-section");
const dashboardSection = document.getElementById("dashboard-section");
const adminBanner = document.getElementById("admin-banner");
const replicaEl = document.getElementById("admin-replica-id");
const eventsContainer = document.getElementById("admin-events-container");

const loginForm = document.getElementById("login-form");
const loginSubmitBtn = document.getElementById("login-submit-btn");
const createEventForm = document.getElementById("create-event-form");
const createEventBtn = document.getElementById("create-event-btn");
const refreshBtn = document.getElementById("admin-refresh-btn");
const logoutBtn = document.getElementById("logout-btn");

function getToken() {
  return sessionStorage.getItem(TOKEN_KEY) || "";
}

function setToken(token) {
  sessionStorage.setItem(TOKEN_KEY, token);
}

function clearToken() {
  sessionStorage.removeItem(TOKEN_KEY);
}

function escapeHtml(str) {
  return String(str)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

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

function showBanner(type, message) {
  adminBanner.className = `banner banner--${type}`;
  adminBanner.textContent = message;
}

function clearBanner() {
  adminBanner.className = "banner hidden";
  adminBanner.textContent = "";
}

function updateView() {
  if (getToken()) {
    loginSection.classList.add("hidden");
    dashboardSection.classList.remove("hidden");
    loadAdminEvents();
  } else {
    dashboardSection.classList.add("hidden");
    loginSection.classList.remove("hidden");
  }
}

function renderAdminLoading() {
  eventsContainer.innerHTML = `
    <div class="state-panel">
      <p class="state-panel__title">Loading events and attendees...</p>
      <p class="state-panel__body">Verifying JWT and querying registrationservice.</p>
    </div>
  `;
}

function renderAdminEmpty() {
  eventsContainer.innerHTML = `
    <div class="state-panel">
      <p class="state-panel__title">No events created yet</p>
      <p class="state-panel__body">Use the form on the left to publish your first event.</p>
    </div>
  `;
}

function renderAdminError(message) {
  eventsContainer.innerHTML = `
    <div class="state-panel">
      <p class="state-panel__title">Could not load admin events</p>
      <p class="state-panel__body">${escapeHtml(message)}</p>
      <button type="button" id="admin-retry-btn" class="btn-primary">Try Again</button>
    </div>
  `;
  const retry = document.getElementById("admin-retry-btn");
  if (retry) retry.addEventListener("click", loadAdminEvents);
}

function renderAdminEvents(events) {
  if (!events || events.length === 0) {
    renderAdminEmpty();
    return;
  }

  const stack = document.createElement("div");
  stack.className = "form-stack";

  events.forEach((ev) => {
    const card = document.createElement("article");
    card.className = "card";

    const attendeesHtml =
      ev.registrations && ev.registrations.length > 0
        ? `<ul class="attendee-list">${ev.registrations
            .map(
              (r) =>
                `<li><strong>#${r.id} ${escapeHtml(r.attendee_name)}</strong> (${escapeHtml(r.attendee_email)})</li>`
            )
            .join("")}</ul>`
        : `<p class="card__meta" style="margin-top:8px;">No attendees registered yet.</p>`;

    card.innerHTML = `
      <div>
        <h3 class="card__title">${escapeHtml(ev.title)}</h3>
        <p class="card__meta">${escapeHtml(formatDate(ev.event_date))} | ${ev.registered_count}/${ev.capacity} registered</p>
        <p class="card__desc">${escapeHtml(ev.description || "No description provided.")}</p>
        ${attendeesHtml}
      </div>
    `;
    stack.appendChild(card);
  });

  eventsContainer.innerHTML = "";
  eventsContainer.appendChild(stack);
}

async function loadAdminEvents() {
  renderAdminLoading();
  try {
    const res = await fetch("/api/admin/events", {
      headers: { Authorization: `Bearer ${getToken()}` },
    });
    const handledBy = res.headers.get("X-Handled-By");
    const data = await res.json();
    if (handledBy || data.handled_by) {
      replicaEl.textContent = handledBy || data.handled_by;
    }
    if (res.status === 401) {
      clearToken();
      showBanner("error", "Session expired or invalid JWT secret. Please sign in again.");
      updateView();
      return;
    }
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    renderAdminEvents(data.events);
  } catch (err) {
    renderAdminError(err.message || "Network error while loading admin events.");
  }
}

loginForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  clearBanner();

  const email = document.getElementById("login-email").value.trim();
  const password = document.getElementById("login-password").value;

  loginSubmitBtn.disabled = true;
  loginSubmitBtn.textContent = "Signing in...";

  try {
    const res = await fetch("/api/admin/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, password }),
    });
    const handledBy = res.headers.get("X-Handled-By");
    const data = await res.json();
    if (handledBy || data.handled_by) {
      replicaEl.textContent = handledBy || data.handled_by;
    }
    if (!res.ok) {
      throw new Error(data.error || `Sign in failed (HTTP ${res.status})`);
    }
    setToken(data.token);
    loginForm.reset();
    showBanner("success", `Signed in as ${data.email} (stateless JWT issued by ${handledBy || data.handled_by || "replica"}).`);
    updateView();
  } catch (err) {
    showBanner("error", err.message || "Could not sign in.");
  } finally {
    loginSubmitBtn.disabled = false;
    loginSubmitBtn.textContent = "Sign In";
  }
});

createEventForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  clearBanner();

  const title = document.getElementById("ev-title").value.trim();
  const description = document.getElementById("ev-desc").value.trim();
  const eventDate = document.getElementById("ev-date").value;
  const capacity = Number(document.getElementById("ev-capacity").value);

  createEventBtn.disabled = true;
  createEventBtn.textContent = "Publishing...";

  try {
    const res = await fetch("/api/admin/events", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${getToken()}`,
      },
      body: JSON.stringify({
        title,
        description,
        event_date: eventDate,
        capacity,
      }),
    });
    const handledBy = res.headers.get("X-Handled-By");
    const data = await res.json();
    if (handledBy || data.handled_by) {
      replicaEl.textContent = handledBy || data.handled_by;
    }
    if (res.status === 401) {
      clearToken();
      showBanner("error", "Session expired. Please sign in again.");
      updateView();
      return;
    }
    if (!res.ok) {
      throw new Error(data.error || `Failed to create event (HTTP ${res.status})`);
    }

    createEventForm.reset();
    document.getElementById("ev-capacity").value = "30";
    showBanner("success", `Published "${data.event.title}" (handled by ${handledBy || data.handled_by || "replica"}).`);
    await loadAdminEvents();
  } catch (err) {
    showBanner("error", err.message || "Could not publish event.");
  } finally {
    createEventBtn.disabled = false;
    createEventBtn.textContent = "Publish Event";
  }
});

refreshBtn.addEventListener("click", () => {
  clearBanner();
  loadAdminEvents();
});

logoutBtn.addEventListener("click", () => {
  clearToken();
  clearBanner();
  replicaEl.textContent = "signed out";
  updateView();
});

// Pre-fill a sensible default future date (tomorrow 10:00 UTC) so the form is quick to test.
const dateInput = document.getElementById("ev-date");
if (dateInput && !dateInput.value) {
  const tomorrow = new Date(Date.now() + 24 * 60 * 60 * 1000);
  const yyyy = tomorrow.getUTCFullYear();
  const mm = String(tomorrow.getUTCMonth() + 1).padStart(2, "0");
  const dd = String(tomorrow.getUTCDate()).padStart(2, "0");
  dateInput.value = `${yyyy}-${mm}-${dd}T10:00`;
}

updateView();
