const jsonHeaders = { "Content-Type": "application/json" };
let activeProjectID = "";
let nextEventCursor = "";

async function request(path, options = {}) {
  const response = await fetch(path, { ...options, headers: { ...jsonHeaders, ...options.headers } });
  if (response.status === 204) return null;
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error || `Request failed (${response.status})`);
  return data;
}

function showError(element, error) {
  element.textContent = error.message || String(error);
  element.classList.remove("hidden");
}

function closeModals() {
  document.querySelectorAll("dialog[open]").forEach((dialog) => dialog.close());
}

function setupModals() {
  document.querySelectorAll("[data-close-modal]").forEach((button) => {
    button.addEventListener("click", closeModals);
  });
  document.querySelectorAll("dialog").forEach((dialog) => {
    dialog.addEventListener("click", (event) => {
      if (event.target === dialog) dialog.close();
    });
  });
}

function projectLink(project, selectedID = "") {
  const link = document.createElement("a");
  link.className = `project-nav-item${project.id === selectedID ? " selected" : ""}`;
  link.href = `/project.html?id=${encodeURIComponent(project.id)}`;
  const dot = document.createElement("span");
  dot.className = "project-dot";
  const name = document.createElement("span");
  name.className = "project-nav-name";
  name.textContent = project.name;
  link.append(dot, name);
  return link;
}

function renderSidebar(projects, selectedID = "") {
  const list = document.getElementById("project-list");
  list.replaceChildren();
  projects.forEach((project) => list.append(projectLink(project, selectedID)));
  document.getElementById("project-count").textContent = projects.length;
}

function renderProjectCard(project) {
  const card = document.createElement("a");
  card.className = "project-card";
  card.href = `/project.html?id=${encodeURIComponent(project.id)}`;
  const titleRow = document.createElement("div");
  titleRow.className = "project-card-title";
  const icon = document.createElement("span");
  icon.className = "project-card-icon";
  icon.textContent = "◈";
  const title = document.createElement("h3");
  title.textContent = project.name;
  titleRow.append(icon, title);
  const description = document.createElement("p");
  description.className = "muted project-card-description";
  description.textContent = project.description || "No description provided.";
  const footer = document.createElement("div");
  footer.className = "project-card-footer";
  const endpointCount = document.createElement("span");
  endpointCount.textContent = `${project.endpoint_count} endpoint${project.endpoint_count === 1 ? "" : "s"}`;
  const id = document.createElement("code");
  id.textContent = project.id;
  footer.append(endpointCount, id);
  card.append(titleRow, description, footer);
  return card;
}

async function loadDashboard() {
  const error = document.getElementById("page-error");
  try {
    const projects = await request("/admin/api/projects");
    renderSidebar(projects);
    document.getElementById("total-projects").textContent = projects.length;
    document.getElementById("total-endpoints").textContent = projects.reduce((total, project) => total + project.endpoint_count, 0);
    const cards = document.getElementById("project-cards");
    cards.replaceChildren(...projects.map(renderProjectCard));
    document.getElementById("empty-projects").classList.toggle("hidden", projects.length > 0);
  } catch (err) {
    showError(error, err);
  }
}

async function createProject(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const error = document.getElementById("project-form-error");
  const button = document.getElementById("create-project-button");
  error.classList.add("hidden");
  button.disabled = true;
  button.textContent = "Creating…";
  try {
    const project = await request("/admin/api/projects", {
      method: "POST",
      body: JSON.stringify({
        name: document.getElementById("project-name").value.trim(),
        description: document.getElementById("project-description").value.trim()
      })
    });
    document.getElementById("new-api-key").value = project.api_key;
    closeModals();
    document.getElementById("key-modal").showModal();
    form.reset();
    await loadDashboard();
  } catch (err) {
    showError(error, err);
  } finally {
    button.disabled = false;
    button.textContent = "Create project";
  }
}

async function copyInput(inputID, buttonID) {
  const input = document.getElementById(inputID);
  const button = document.getElementById(buttonID);
  try {
    await navigator.clipboard.writeText(input.value);
    button.textContent = "Copied";
    setTimeout(() => { button.textContent = "Copy"; }, 1600);
  } catch {
    input.select();
    document.execCommand("copy");
    button.textContent = "Copied";
    setTimeout(() => { button.textContent = "Copy"; }, 1600);
  }
}

async function loadProject() {
  const error = document.getElementById("project-error");
  const projectID = new URLSearchParams(window.location.search).get("id");
  if (!projectID) {
    showError(error, new Error("No project was selected."));
    return;
  }
  activeProjectID = projectID;
  try {
    const projects = await request("/admin/api/projects");
    renderSidebar(projects, projectID);
    const project = projects.find((item) => item.id === projectID);
    if (!project) throw new Error("Project not found.");
    document.title = `${project.name} | Webhook Engine`;
    document.getElementById("project-title").textContent = project.name;
    document.getElementById("project-breadcrumb").textContent = project.name;
    document.getElementById("project-description").textContent = project.description || "Manage webhook destinations for this project.";
    document.getElementById("project-id").textContent = project.id;
    await loadProjectActivity(projectID);
  } catch (err) {
    showError(error, err);
  }
}

function formatDate(value) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function renderEndpoint(endpoint) {
  const card = document.createElement("article");
  card.className = "endpoint-card";
  const icon = document.createElement("span");
  icon.className = "endpoint-icon";
  icon.textContent = "↗";
  const info = document.createElement("div");
  info.className = "endpoint-info";
  const url = document.createElement("a");
  url.href = endpoint.target_url;
  url.target = "_blank";
  url.rel = "noopener noreferrer";
  url.textContent = endpoint.target_url;
  const events = document.createElement("p");
  events.className = "muted";
  try {
    events.textContent = `Events: ${JSON.parse(endpoint.event_types).join(", ")}`;
  } catch {
    events.textContent = `Events: ${endpoint.event_types}`;
  }
  info.append(url, events);
  const status = document.createElement("span");
  status.className = `endpoint-status${endpoint.is_active ? "" : " inactive"}`;
  status.textContent = endpoint.is_active ? "Active" : "Inactive";
  const actions = document.createElement("div");
  actions.className = "endpoint-actions";
  const editButton = document.createElement("button");
  editButton.className = "button button-secondary button-small";
  editButton.type = "button";
  editButton.textContent = "Edit";
  editButton.addEventListener("click", () => openEndpointEdit(endpoint));
  const deleteButton = document.createElement("button");
  deleteButton.className = "button button-danger button-small";
  deleteButton.type = "button";
  deleteButton.textContent = "Delete";
  deleteButton.addEventListener("click", () => deleteEndpoint(endpoint));
  actions.append(editButton, deleteButton);
  card.append(icon, info, status, actions);
  return card;
}

function renderEvent(event) {
  const card = document.createElement("article");
  card.className = "activity-card";
  const heading = document.createElement("div");
  heading.className = "activity-card-heading";
  const type = document.createElement("strong");
  type.textContent = event.event_type;
  const time = document.createElement("span");
  time.textContent = formatDate(event.created_at);
  heading.append(type, time);
  const eventID = document.createElement("code");
  eventID.textContent = event.id;
  const details = document.createElement("details");
  const summary = document.createElement("summary");
  summary.textContent = "View JSON payload";
  const payload = document.createElement("pre");
  payload.textContent = event.payload;
  details.append(summary, payload);
  card.append(heading, eventID, details);
  return card;
}

function renderJob(job) {
  const card = document.createElement("article");
  card.className = "activity-card job-card";
  const heading = document.createElement("div");
  heading.className = "activity-card-heading";
  const type = document.createElement("strong");
  type.textContent = job.event_type;
  const status = document.createElement("span");
  status.className = `job-status status-${job.status}`;
  status.textContent = job.status;
  const sendButton = document.createElement("button");
  sendButton.className = "button button-primary button-small";
  sendButton.type = "button";
  sendButton.textContent = job.status === "processing" ? "Sending…" : "Send now";
  sendButton.disabled = job.status === "processing";
  sendButton.addEventListener("click", () => sendJobNow(job, sendButton));
  heading.append(type, status, sendButton);
  const target = document.createElement("p");
  target.className = "job-target";
  target.textContent = job.target_url;
  const metadata = document.createElement("div");
  metadata.className = "job-metadata";
  const attempts = document.createElement("span");
  attempts.textContent = `Attempts: ${job.attempt_count}`;
  const nextRetry = document.createElement("span");
  nextRetry.textContent = `Next retry: ${formatDate(job.next_retry_at)}`;
  metadata.append(attempts, nextRetry);
  card.append(heading, target, metadata);
  return card;
}

async function loadProjectActivity(projectID) {
  const encodedID = encodeURIComponent(projectID);
  const eventParams = new URLSearchParams({ limit: "25" });
  const [endpoints, events, jobs] = await Promise.all([
    request(`/admin/api/projects/${encodedID}/endpoints`),
    request(`/admin/api/projects/${encodedID}/events?${eventParams}`),
    request(`/admin/api/projects/${encodedID}/jobs`)
  ]);
  document.getElementById("project-endpoint-count").textContent = endpoints.length;
  document.getElementById("project-event-count").textContent = events.events.length;
  document.getElementById("project-job-count").textContent = jobs.length;
  document.getElementById("endpoint-list").replaceChildren(...endpoints.map(renderEndpoint));
  document.getElementById("event-list").replaceChildren(...events.events.map(renderEvent));
  document.getElementById("job-list").replaceChildren(...jobs.map(renderJob));
  document.getElementById("empty-endpoints").classList.toggle("hidden", endpoints.length > 0);
  document.getElementById("empty-events").classList.toggle("hidden", events.events.length > 0);
  document.getElementById("empty-jobs").classList.toggle("hidden", jobs.length > 0);
  nextEventCursor = events.next_cursor;
  document.getElementById("load-more-events").classList.toggle("hidden", !nextEventCursor);
}

async function loadProjectJobs(projectID) {
  const jobs = await request(`/admin/api/projects/${encodeURIComponent(projectID)}/jobs`);
  document.getElementById("project-job-count").textContent = jobs.length;
  document.getElementById("job-list").replaceChildren(...jobs.map(renderJob));
  document.getElementById("empty-jobs").classList.toggle("hidden", jobs.length > 0);
}

async function loadMoreEvents() {
  const button = document.getElementById("load-more-events");
  if (!activeProjectID || !nextEventCursor || button.disabled) return;
  button.disabled = true;
  button.textContent = "Loading…";
  try {
    const params = new URLSearchParams({ cursor: nextEventCursor, limit: "25" });
    const page = await request(
      `/admin/api/projects/${encodeURIComponent(activeProjectID)}/events?${params}`
    );
    document.getElementById("event-list").append(...page.events.map(renderEvent));
    document.getElementById("project-event-count").textContent =
      document.getElementById("event-list").children.length;
    nextEventCursor = page.next_cursor;
    button.classList.toggle("hidden", !nextEventCursor);
  } catch (err) {
    showError(document.getElementById("project-error"), err);
  } finally {
    button.disabled = false;
    button.textContent = "Load more";
  }
}

function openEndpointEdit(endpoint) {
  document.getElementById("edit-endpoint-id").value = endpoint.id;
  document.getElementById("edit-endpoint-url").value = endpoint.target_url;
  try {
    document.getElementById("edit-event-types").value = JSON.parse(endpoint.event_types).join(", ");
  } catch {
    document.getElementById("edit-event-types").value = endpoint.event_types;
  }
  document.getElementById("edit-endpoint-error").classList.add("hidden");
  document.getElementById("edit-endpoint-modal").showModal();
}

async function saveEndpointEdit(event) {
  event.preventDefault();
  const endpointID = document.getElementById("edit-endpoint-id").value;
  const button = document.getElementById("save-endpoint-button");
  const error = document.getElementById("edit-endpoint-error");
  button.disabled = true;
  button.textContent = "Saving…";
  error.classList.add("hidden");
  try {
    const rawTypes = document.getElementById("edit-event-types").value.trim();
    await request(
      `/admin/api/projects/${encodeURIComponent(activeProjectID)}/endpoints/${encodeURIComponent(endpointID)}`,
      {
        method: "PUT",
        body: JSON.stringify({
          target_url: document.getElementById("edit-endpoint-url").value.trim(),
          event_types: rawTypes ? rawTypes.split(",").map((item) => item.trim()).filter(Boolean) : ["*"]
        })
      }
    );
    closeModals();
    await loadProjectActivity(activeProjectID);
  } catch (err) {
    showError(error, err);
  } finally {
    button.disabled = false;
    button.textContent = "Save changes";
  }
}

async function deleteEndpoint(endpoint) {
  if (!window.confirm("Delete this endpoint and its delivery history?")) return;
  try {
    await request(
      `/admin/api/projects/${encodeURIComponent(activeProjectID)}/endpoints/${encodeURIComponent(endpoint.id)}`,
      { method: "DELETE" }
    );
    await loadProjectActivity(activeProjectID);
  } catch (err) {
    showError(document.getElementById("project-error"), err);
  }
}

async function sendJobNow(job, button) {
  if (!window.confirm(`Send "${job.event_type}" to this endpoint now?`)) return;
  button.disabled = true;
  button.textContent = "Queueing…";
  try {
    await request(
      `/admin/api/projects/${encodeURIComponent(activeProjectID)}/jobs/${encodeURIComponent(job.id)}/send`,
      { method: "POST" }
    );
    await loadProjectJobs(activeProjectID);
  } catch (err) {
    showError(document.getElementById("project-error"), err);
    await loadProjectJobs(activeProjectID).catch((loadErr) => {
      showError(document.getElementById("project-error"), loadErr);
    });
  }
}

async function createEndpoint(event) {
  event.preventDefault();
  const projectID = new URLSearchParams(window.location.search).get("id");
  const error = document.getElementById("endpoint-form-error");
  const button = document.getElementById("create-endpoint-button");
  error.classList.add("hidden");
  button.disabled = true;
  button.textContent = "Adding…";
  try {
    const inputEvents = document.getElementById("event-types").value.trim();
    const result = await request(`/admin/api/projects/${encodeURIComponent(projectID)}/endpoints`, {
      method: "POST",
      body: JSON.stringify({
        target_url: document.getElementById("endpoint-url").value.trim(),
        event_types: inputEvents ? inputEvents.split(",").map((item) => item.trim()).filter(Boolean) : ["*"]
      })
    });
    document.getElementById("new-endpoint-secret").value = result.secret_key;
    closeModals();
    document.getElementById("secret-modal").showModal();
    document.getElementById("endpoint-form").reset();
    await loadProjectActivity(projectID);
  } catch (err) {
    showError(error, err);
  } finally {
    button.disabled = false;
    button.textContent = "Add endpoint";
  }
}

async function deleteProject() {
  const projectID = new URLSearchParams(window.location.search).get("id");
  if (!window.confirm("Delete this project and its endpoints? This cannot be undone.")) return;
  try {
    await request(`/admin/api/projects/${encodeURIComponent(projectID)}`, { method: "DELETE" });
    window.location.assign("/");
  } catch (err) {
    showError(document.getElementById("project-error"), err);
  }
}

document.addEventListener("DOMContentLoaded", () => {
  setupModals();
  document.querySelectorAll("[data-open-project-modal]").forEach((button) => {
    button.addEventListener("click", () => document.getElementById("project-modal").showModal());
  });
  document.querySelectorAll("[data-open-endpoint-modal]").forEach((button) => {
    button.addEventListener("click", () => document.getElementById("endpoint-modal").showModal());
  });
  const projectForm = document.getElementById("project-form");
  if (projectForm) projectForm.addEventListener("submit", createProject);
  const endpointForm = document.getElementById("endpoint-form");
  if (endpointForm) endpointForm.addEventListener("submit", createEndpoint);
  const editEndpointForm = document.getElementById("edit-endpoint-form");
  if (editEndpointForm) editEndpointForm.addEventListener("submit", saveEndpointEdit);
  document.getElementById("load-more-events")?.addEventListener("click", loadMoreEvents);
  document.getElementById("copy-api-key")?.addEventListener("click", () => copyInput("new-api-key", "copy-api-key"));
  document.getElementById("copy-endpoint-secret")?.addEventListener("click", () => copyInput("new-endpoint-secret", "copy-endpoint-secret"));
  document.getElementById("delete-project-button")?.addEventListener("click", deleteProject);
  document.getElementById("logout-button")?.addEventListener("click", async () => {
    await fetch("/logout", { method: "POST" });
    window.location.assign("/login");
  });
  if (document.body.dataset.page === "project") loadProject();
  else loadDashboard();
  if (new URLSearchParams(window.location.search).has("create")) {
    document.getElementById("project-modal")?.showModal();
  }
});