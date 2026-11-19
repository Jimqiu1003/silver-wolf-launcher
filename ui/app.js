import { Call } from "/wails/runtime.js";

const el = (id) => document.getElementById(id);
const call = (method, ...args) => Call.ByName(`main.Launcher.${method}`, ...args);
const controls = [...document.querySelectorAll("[data-action]")];
let busy = false;
let checking = false;
let state;

function theme(genshin) {
  document.body.classList.toggle("theme-genshin", genshin);
  el("rail-theme").setAttribute("aria-pressed", String(!genshin));
  el("genshin-theme").setAttribute("aria-pressed", String(genshin));
  localStorage.setItem("silver-wolf-theme", genshin ? "genshin" : "rail");
}
el("rail-theme").addEventListener("click", () => theme(false));
el("genshin-theme").addEventListener("click", () => theme(true));
theme(localStorage.getItem("silver-wolf-theme") === "genshin");

function updateButtons() {
  for (const button of controls) {
    const { game, action } = button.dataset;
    const ready = game === "asta"
      ? state?.astaScripts && state?.powerShell7
      : action === "launcher" ? state?.cyrene : state?.hsrScripts;
    button.disabled = !ready;
    button.setAttribute("aria-disabled", String(busy || !ready));
  }
  el("save").setAttribute("aria-disabled", String(busy));
}

function badge(id, done, text) {
  const label = id === "rail-state" ? `崩铁：${text}` : `AstaPS：${text}`;
  if (el(id).textContent !== label) el(id).textContent = label;
  el(id).dataset.ready = String(done);
}

async function refresh(manual = false) {
  if (checking) return;
  checking = true;
  el("refresh").setAttribute("aria-disabled", "true");
  try {
    state = await call("Status");
    badge("rail-state", state.hsrPort, state.hsrPort ? "端口可达" : "端口未响应");
    const astaReady = state.astaHttp && state.astaRegions && state.mongo === "healthy";
    badge("asta-state", astaReady, astaReady ? "服务端就绪" : "尚未就绪");
    el("rail-note").textContent = state.cyrene ? "连接交给现有的 Cyrene 配置。" : "找不到公共 Cyrene 启动入口。";
    el("client-note").textContent = state.genshinPath
      ? "已识别客户端路径，游戏连接待验证。"
      : "客户端待接入。可在本地路径设置里登记客户端目录。";
    const mongo = { healthy: "健康", starting: "启动中", unhealthy: "异常", unknown: "未确认" }[state.mongo];
    el("asta-note").textContent = !state.astaScripts ? "找不到 AstaPS 运维脚本。请检查本地路径设置。"
      : !state.powerShell7 ? "启停和备份需要 PowerShell 7。"
      : `MongoDB ${mongo} · Dispatch ${state.astaHttp && state.astaRegions ? "已响应" : "未确认"}`;
  } catch {
    state = undefined;
    badge("rail-state", false, "检测失败");
    badge("asta-state", false, "检测失败");
  } finally {
    checking = false;
    el("refresh").setAttribute("aria-disabled", "false");
    updateButtons();
    if (manual && !busy) el("result").textContent = state ? "状态已刷新。" : "状态检测失败。";
  }
}

async function run(button) {
  if (busy || button.disabled) return;
  const { game, action } = button.dataset;
  busy = true;
  updateButtons();
  el("result").textContent = action === "start" && game === "asta"
    ? "正在启动 AstaPS。脚本会先等 MongoDB，再等资源加载和 Dispatch 就绪。"
    : `正在执行「${button.textContent}」…`;
  try {
    el("result").textContent = await call("Run", game, action);
  } catch (error) {
    el("result").textContent = error.message || String(error);
  } finally {
    busy = false;
    updateButtons();
    await refresh();
  }
}

for (const button of controls) button.addEventListener("click", () => run(button));
el("refresh").addEventListener("click", () => refresh(true));
el("logs").addEventListener("click", async () => {
  el("log-panel").hidden = false;
  el("log-text").textContent = "读取中…";
  el("log-text").focus();
  try {
    el("log-text").textContent = (await call("AstaLog")) || "当前日志没有可显示的启动事件。";
  } catch (error) {
    el("log-text").textContent = error.message || String(error);
  }
});
el("hide-logs").addEventListener("click", () => {
  el("log-panel").hidden = true;
  el("logs").focus();
});

el("paths").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (busy) return;
  busy = true;
  updateButtons();
  try {
    await call("SaveSettings", el("root").value, el("genshin-dir").value);
    await loadPaths();
    el("result").textContent = "已保存本地路径。";
    await refresh();
  } catch (error) {
    el("result").textContent = error.message || String(error);
  } finally {
    busy = false;
    updateButtons();
  }
});

async function loadPaths() {
  const settings = await call("LoadSettings");
  el("root").value = settings.root;
  el("genshin-dir").value = settings.genshinDir;
}

try {
  await loadPaths();
} catch (error) {
  el("result").textContent = error.message || String(error);
}
await refresh();
setInterval(refresh, 8000);
