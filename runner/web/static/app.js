const colors = {go:"#1769ff", java:"#ff5c35", python:"#00a878"};
const labels = {go:"Go", java:"Java", python:"Python"};
const number = new Intl.NumberFormat("ru-RU", {maximumFractionDigits:1});
let activeExperiment = null;
let pollTimer = null;

async function api(path, options) {
  const response = await fetch(path, options);
  const body = await response.json();
  if (!response.ok) throw new Error(body.error?.message || `HTTP ${response.status}`);
  return body;
}

document.querySelector("#experimentForm").addEventListener("submit", async event => {
  event.preventDefault();
  const form = new FormData(event.currentTarget);
  const payload = {
    name: form.get("name"),
    workload: form.get("workload"),
    size: Number(form.get("size")),
    requests: Number(form.get("requests")),
    concurrency: Number(form.get("concurrency")),
    warmup: Number(form.get("warmup")),
    targets: form.getAll("targets")
  };
  const error = document.querySelector("#formError");
  error.textContent = "";
  try {
    const experiment = await api("/api/v1/experiments", {
      method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify(payload)
    });
    activeExperiment = experiment.id;
    showRunning(experiment);
    startPolling();
  } catch (exception) {
    error.textContent = exception.message;
  }
});

function showRunning(experiment) {
  document.querySelector("#emptyResult").classList.remove("hidden");
  document.querySelector("#resultContent").classList.add("hidden");
  document.querySelector("#resultTitle").textContent = experiment.config.name;
  const status = document.querySelector("#status");
  status.className = "status running";
  status.querySelector("span").textContent = "Эксперимент выполняется";
  document.querySelector("#emptyResult").innerHTML = `<div class="target-lines"><i></i><i></i><i></i></div><b>Идут измерения</b><p>Прогрев и нагрузочный прогон выполняются последовательно.</p>`;
}

function startPolling() {
  clearInterval(pollTimer);
  pollTimer = setInterval(checkExperiment, 700);
  checkExperiment();
}

async function checkExperiment() {
  if (!activeExperiment) return;
  const experiment = await api(`/api/v1/experiments/${activeExperiment}`);
  if (experiment.status === "completed") {
    clearInterval(pollTimer);
    renderExperiment(experiment);
    loadHistory();
  } else if (experiment.status === "failed") {
    clearInterval(pollTimer);
    const status = document.querySelector("#status");
    status.className = "status failed";
    status.querySelector("span").textContent = "Ошибка";
    document.querySelector("#emptyResult").innerHTML = `<b>Эксперимент остановлен</b><p>${escapeHTML(experiment.error)}</p>`;
  }
}

function renderExperiment(experiment) {
  activeExperiment = experiment.id;
  document.querySelector("#emptyResult").classList.add("hidden");
  document.querySelector("#resultContent").classList.remove("hidden");
  document.querySelector("#resultTitle").textContent = experiment.config.name;
  const status = document.querySelector("#status");
  status.className = "status completed";
  status.querySelector("span").textContent = "Завершён";
  const winner = experiment.results[0];
  document.querySelector("#winner").innerHTML = `<span>ЛУЧШИЙ РЕЗУЛЬТАТ</span><b>${labels[winner.target]} · ${number.format(winner.throughput_rps)} RPS</b>`;
  const max = Math.max(...experiment.results.map(item => item.throughput_rps));
  document.querySelector("#throughputChart").innerHTML = experiment.results.map(item => `
    <div class="bar-row"><label>${labels[item.target]}</label><div class="bar-track"><i style="width:${item.throughput_rps/max*100}%;background:${colors[item.target]}"></i></div><b>${number.format(item.throughput_rps)}</b></div>
  `).join("");
  document.querySelector("#resultRows").innerHTML = experiment.results.map(item => `
    <tr><td><i class="runtime-dot" style="background:${colors[item.target]}"></i>${labels[item.target]}</td><td>${number.format(item.throughput_rps)}</td><td>${item.mean_ms.toFixed(2)} мс</td><td>${item.p50_ms.toFixed(2)}</td><td>${item.p95_ms.toFixed(2)}</td><td>${item.p99_ms.toFixed(2)}</td><td>${item.failed}</td></tr>
  `).join("");
  document.querySelector("#conclusion").textContent = experiment.conclusion;
  window.scrollTo({top:document.querySelector(".workspace").offsetTop - 20, behavior:"smooth"});
}

async function loadHistory() {
  const data = await api("/api/v1/experiments?limit=20");
  const root = document.querySelector("#historyList");
  if (!data.items.length) return;
  root.innerHTML = data.items.map((item, index) => {
    const best = item.results?.[0];
    return `<div class="history-item" data-id="${item.id}">
      <span>${String(index+1).padStart(2,"0")}</span><b>${escapeHTML(item.config.name)}</b>
      <span>${workloadName(item.config.workload)} · n=${number.format(item.config.size)}</span>
      <span>${best ? `${labels[best.target]} · ${number.format(best.throughput_rps)} RPS` : item.status}</span>
      <span>${new Date(item.created_at).toLocaleString("ru-RU")}</span><span class="arrow">→</span>
    </div>`;
  }).join("");
  root.querySelectorAll("[data-id]").forEach(row => row.addEventListener("click", async () => {
    const experiment = await api(`/api/v1/experiments/${row.dataset.id}`);
    if (experiment.status === "completed") renderExperiment(experiment);
  }));
}

function workloadName(value) {
  return {sort:"Сортировка", hash:"SHA-256", json:"JSON"}[value] || value;
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, char => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[char]));
}

document.querySelector("#refreshHistory").addEventListener("click", loadHistory);
document.querySelector("[name=workload]").addEventListener("change", event => {
  const size = document.querySelector("[name=size]");
  if (event.target.value === "json" && Number(size.value) > 20000) size.value = 10000;
  size.max = event.target.value === "json" ? 20000 : 100000;
});
loadHistory().catch(console.error);
