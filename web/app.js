"use strict";

// ---------- Persistent UI Preferences ----------
const UI_PREFS_KEY = "billing_ui_prefs_v1";
const LEGACY_DRAFT_KEY = "billing_invoice_draft_v1";
const TABS_KEY = "billing_open_tabs_v1";

function loadPrefs() {
  try {
    return JSON.parse(localStorage.getItem(UI_PREFS_KEY) || "{}");
  } catch {
    return {};
  }
}

function savePrefs(patch) {
  const next = { ...loadPrefs(), ...patch };
  try { localStorage.setItem(UI_PREFS_KEY, JSON.stringify(next)); } catch {}
}

function loadTabs() {
  try {
    const raw = localStorage.getItem(TABS_KEY);
    if (raw) {
      const parsed = JSON.parse(raw);
      if (Array.isArray(parsed)) return parsed;
    }
    const legacy = JSON.parse(localStorage.getItem(LEGACY_DRAFT_KEY) || "null");
    if (legacy) {
      localStorage.removeItem(LEGACY_DRAFT_KEY);
      return [{ id: `new-${Date.now()}`, kind: "new", invoiceId: null, title: "New Invoice", dirty: true, draft: legacy }];
    }
  } catch {}
  return [];
}

function saveTabs() {
  try { localStorage.setItem(TABS_KEY, JSON.stringify(state.invoiceTabs)); } catch {}
}

const initialPrefs = loadPrefs();
const initialTabs = loadTabs();

const state = {
  route: "home", // home | invoices | quotes | items | calculator | expenses | customers | reports | settings | invoice-detail | invoice-form
  settingsTab: initialPrefs.settingsTab || "profile",
  settings: null,
  states: {},
  dashboard: null,
  items: [],
  customers: [],
  expenses: [],
  report: null,
  monthReport: null,
  allInvoices: [],
  invoices: [],
  invoiceTabs: initialTabs,
  activeTabId: null,
  invoiceFilter: {
    status: initialPrefs.invoiceStatus || "all",
    q: initialPrefs.invoiceQuery || "",
    customerId: initialPrefs.invoiceCustomerId || 0,
    customerName: initialPrefs.invoiceCustomerName || "",
  },
  reportPeriod: initialPrefs.reportPeriod || "",
  expensePeriod: initialPrefs.expensePeriod || "",
  expenseQuery: "",
  itemQuery: "",
  customerQuery: "",
  activeInvoice: null,
  editingInvoice: null,
  gstCalc: initialPrefs.gstCalc || { mode: "exclusive", amount: "1000.00", rate: "18" },
  sidebarCollapsed: Boolean(initialPrefs.sidebarCollapsed),
  assetRev: Date.now(),
  auth: { checked: false, authenticated: false, locked: false, user: null },
};

const RENDER_TOKEN = new URLSearchParams(window.location.search).get("render_token") || "";
const authGateEl = document.getElementById("auth-gate");
function assetURL(path) {
  if (!RENDER_TOKEN) return path;
  return `${path}${path.includes("?") ? "&" : "?"}render_token=${encodeURIComponent(RENDER_TOKEN)}`;
}

const appEl = document.getElementById("app");
const tbTitleEl = document.getElementById("tb-title");
const tbSubEl = document.getElementById("tb-subtitle");
const tbActionsEl = document.getElementById("tb-actions");
const sbNavEl = document.getElementById("sb-nav");
const sidebarEl = document.getElementById("sidebar");
const invTabsBarEl = document.getElementById("inv-tabs-bar");
const modalBackdrop = document.getElementById("modal-backdrop");
const modalEl = document.getElementById("modal");
const toastsEl = document.getElementById("toasts");

const CURRENCIES = ["INR", "USD", "EUR", "GBP", "CAD", "AUD", "JPY", "SGD"];
const GST_SLABS = ["0", "5", "12", "18", "28"];
const EXPENSE_CATEGORIES = ["Purchase", "Rent", "Electricity / Utilities", "Salary", "Transport / Delivery", "Repairs", "Office Supplies", "Other"];
const PAYMENT_METHODS = [
  ["upi", "UPI"], ["bank_transfer", "Bank transfer"], ["cash", "Cash"],
  ["card", "Card"], ["check", "Cheque"], ["other", "Other"],
];
const TAX_TYPES = [
  ["cgst_sgst", "GST (CGST + SGST)"],
  ["igst", "IGST (Inter-state)"],
  ["none", "No GST"],
];

// ---------- Safe SVG Icons ----------

const ICONS = {
  home: ["M3 9l9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", "M9 22V12h6v10"],
  invoices: ["M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z", "M14 2v6h6", "M8 13h8", "M8 17h6"],
  quotes: ["M9 5H7a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2", "M9 5a2 2 0 0 0 2 2h2a2 2 0 0 0 2-2", "M9 5a2 2 0 0 1 2-2h2a2 2 0 0 1 2 2", "M9 12h6", "M9 16h4"],
  items: ["M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z", "M3.27 6.96L12 12.01l8.73-5.05", "M12 22.08V12"],
  expenses: ["M21 12V7H5a2 2 0 0 1 0-4h14v4", "M3 5v14a2 2 0 0 0 2 2h16v-5", "M18 12a2 2 0 0 0 0 4h4v-4z"],
  customers: ["M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2", "M9 7m-4 0a4 4 0 1 0 8 0a4 4 0 1 0 -8 0", "M23 21v-2a4 4 0 0 0-3-3.87", "M16 3.13a4 4 0 0 1 0 7.75"],
  reports: ["M18 20V10", "M12 20V4", "M6 20v-6"],
  settings: ["M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z", "M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 0 1 0 4h-.09c-.658.003-1.25.396-1.51 1z"],
  search: ["M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16z", "M21 21l-4.35-4.35"],
  check: ["M20 6L9 17l-5-5"],
  alert: ["M12 9v4", "M12 17h.01", "M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"],
  clock: ["M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20z", "M12 6v6l4 2"],
  printer: ["M6 9V2h12v7", "M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2", "M6 14h12v8H6z"],
  edit: ["M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7", "M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"],
  copy: ["M9 9h11a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2z", "M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"],
  trash: ["M3 6h18", "M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6", "M10 11v6", "M14 11v6", "M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"],
  plus: ["M12 5v14", "M5 12h14"],
  arrowLeft: ["M19 12H5", "M12 19l-7-7 7-7"],
  swap: ["M16 3l4 4-4 4", "M20 7H4", "M8 21l-4-4 4-4", "M4 17h16"],
  calc: ["M4 2h16a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2z", "M8 6h8", "M8 10h2", "M14 10h2", "M8 14h2", "M14 14h2", "M8 18h2", "M14 18h2"],
  send: ["M22 2L11 13", "M22 2l-7 20-4-9-9-4 20-7z"],
  wallet: ["M20 7H4a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2z", "M16 7V5a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v2", "M16 14h.01"],
  upload: ["M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4", "M17 8l-5-5-5 5", "M12 3v12"],
  download: ["M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4", "M7 10l5 5 5-5", "M12 15V3"],
  sun: ["M12 1v2", "M12 21v2", "M4.22 4.22l1.42 1.42", "M18.36 18.36l1.42 1.42", "M1 12h2", "M21 12h2", "M4.22 19.78l1.42-1.42", "M18.36 5.64l1.42-1.42", "M12 7a5 5 0 1 0 0 10a5 5 0 1 0 0 -10"],
  moon: ["M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"],
  more: ["M12 12m-1.5 0a1.5 1.5 0 1 0 3 0a1.5 1.5 0 1 0 -3 0", "M19 12m-1.5 0a1.5 1.5 0 1 0 3 0a1.5 1.5 0 1 0 -3 0", "M5 12m-1.5 0a1.5 1.5 0 1 0 3 0a1.5 1.5 0 1 0 -3 0"],
  sheet: ["M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z", "M14 2v6h6", "M8 13h8", "M8 17h8", "M12 11v8"],
  share: ["M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5z"],
  mail: ["M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z", "M22 6l-10 7L2 6"],
  save: ["M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z", "M17 21v-8H7v8", "M7 3v5h8"],
  refund: ["M3 12a9 9 0 1 0 3-6.7L3 8", "M3 3v5h5"],
  chevronDown: ["M6 9l6 6 6-6"],
  chevronLeft: ["M15 18l-6-6 6-6"],
  chevronRight: ["M9 18l6-6-6-6"],
  calendar: ["M8 2v4", "M16 2v4", "M3 10h18", "M5 4h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z"],
  lock: ["M5 11h14a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2z", "M7 11V7a5 5 0 0 1 10 0v4"],
  logOut: ["M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4", "M16 17l5-5-5-5", "M21 12H9"],
  panelLeftClose: ["M3 3h18v18H3z", "M9 3v18", "M16 15l-3-3 3-3"],
  panelLeftOpen: ["M3 3h18v18H3z", "M9 3v18", "M14 9l3 3-3 3"],
};

function icon(name, cls = "icon") {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("fill", "none");
  svg.setAttribute("stroke", "currentColor");
  svg.setAttribute("stroke-width", "1.85");
  svg.setAttribute("stroke-linecap", "round");
  svg.setAttribute("stroke-linejoin", "round");
  svg.setAttribute("class", cls);
  svg.setAttribute("aria-hidden", "true");
  for (const d of ICONS[name] || []) {
    const p = document.createElementNS(ns, "path");
    p.setAttribute("d", d);
    svg.appendChild(p);
  }
  return svg;
}

// ---------- Helpers ----------

function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, val] of Object.entries(attrs || {})) {
    if (val === null || val === undefined || val === false) continue;
    if (key === "class") node.className = val;
    else if (key === "text") node.textContent = String(val);
    else if (key.startsWith("on") && typeof val === "function") node.addEventListener(key.slice(2).toLowerCase(), val);
    else if (key === "value") node.value = val;
    else if (key === "checked") node.checked = Boolean(val);
    else if (key === "selected") node.selected = Boolean(val);
    else if (key === "disabled") node.disabled = Boolean(val);
    else node.setAttribute(key, val === true ? "" : String(val));
  }
  for (const child of children.flat(Infinity)) {
    if (child === null || child === undefined || child === false) continue;
    node.appendChild(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return node;
}

function setChildren(parent, ...children) {
  const nodes = children.flat(Infinity).filter((c) => c !== null && c !== undefined && c !== false);
  parent.replaceChildren(...nodes);
}

function toast(msg, kind = "") {
  const ic = kind === "error" ? icon("alert", "icon") : kind === "success" ? icon("check", "icon") : null;
  const node = el("div", { class: `toast ${kind}` }, ic, el("span", { text: msg }));
  toastsEl.appendChild(node);
  setTimeout(() => node.remove(), 3400);
}

async function api(url, opts = {}) {
  const extraHeaders = RENDER_TOKEN ? { "X-Render-Token": RENDER_TOKEN } : {};
  const res = await fetch(url, { headers: { "Content-Type": "application/json", ...extraHeaders, ...(opts.headers || {}) }, ...opts });
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if ((res.status === 401 || res.status === 423) && !url.startsWith("/api/auth/") && !RENDER_TOKEN) {
    state.auth = { checked: true, authenticated: res.status === 423, locked: res.status === 423, user: state.auth.user };
    renderAuthGate();
  }
  if (!res.ok) throw new Error(data.error || `Request failed (${res.status})`);
  return data;
}

function formatMoney(cents, currency) {
  const cur = currency || state.settings?.default_currency || "INR";
  const amount = (Number(cents) || 0) / 100;
  try {
    return new Intl.NumberFormat(cur === "INR" ? "en-IN" : undefined, {
      style: "currency", currency: cur, minimumFractionDigits: 2, maximumFractionDigits: 2,
    }).format(amount);
  } catch { return `${cur} ${amount.toFixed(2)}`; }
}

function formatBytes(b) {
  if (b < 1024) return `${b} B`;
  if (b < 1024 * 1024) return `${(b / 1024).toFixed(1)} KB`;
  return `${(b / (1024 * 1024)).toFixed(2)} MB`;
}

function centsToInput(cents) { return ((Number(cents) || 0) / 100).toFixed(2); }
function roundDiv(num, den) { return den <= 0 ? 0 : Math.floor((num + Math.floor(den / 2)) / den); }

function computeGSTBreakdown(priceCents, gstRateBPS, mode) {
  const p = Math.max(0, Math.round(Number(priceCents) || 0));
  const rate = Math.max(0, Math.min(10000, Math.round(Number(gstRateBPS) || 0)));
  let base = 0, tax = 0, total = 0;
  if (mode === "inclusive") {
    total = p; base = roundDiv(total * 10000, 10000 + rate); tax = total - base;
  } else {
    base = p; tax = roundDiv(base * rate, 10000); total = base + tax;
  }
  const cgst = Math.floor(tax / 2);
  return { base, tax, cgst, sgst: tax - cgst, total };
}

function parseMoneyToCents(raw) {
  const cleaned = String(raw ?? "").replace(/,/g, "").trim();
  if (cleaned === "") return 0;
  if (!/^\d+(\.\d{1,2})?$/.test(cleaned)) throw new Error(`Invalid amount "${raw}"`);
  const [whole, frac = ""] = cleaned.split(".");
  return Number(whole) * 100 + Number((frac + "00").slice(0, 2));
}

function parsePercentToBPS(raw) {
  const cleaned = String(raw ?? "").trim();
  if (cleaned === "") return 0;
  if (!/^\d+(\.\d{1,2})?$/.test(cleaned)) throw new Error(`Invalid GST rate "${raw}"`);
  const [whole, frac = ""] = cleaned.split(".");
  const bps = Number(whole) * 100 + Number((frac + "00").slice(0, 2));
  if (bps > 10000) throw new Error("GST rate cannot exceed 100%");
  return bps;
}

function bpsToInput(bps) {
  const n = Number(bps) || 0;
  return n % 100 === 0 ? String(n / 100) : (n / 100).toFixed(2).replace(/0+$/, "");
}

function formatDate(iso) {
  if (!iso) return "—";
  const [y, m, d] = iso.split("-").map(Number);
  if (!y || !m || !d) return iso;
  return new Date(y, m - 1, d).toLocaleDateString("en-IN", { year: "numeric", month: "short", day: "numeric" });
}

function daysFromToday(iso) {
  if (!iso) return null;
  const [y, m, d] = iso.split("-").map(Number);
  const target = new Date(y, m - 1, d);
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  return Math.round((target - today) / 86400000);
}

function todayISO() {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
}

function currentMonthISO() {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

function addDaysISO(iso, days) {
  const [y, m, d] = iso.split("-").map(Number);
  const dt = new Date(y, m - 1, d);
  dt.setDate(dt.getDate() + (Number(days) || 0));
  return `${dt.getFullYear()}-${String(dt.getMonth() + 1).padStart(2, "0")}-${String(dt.getDate()).padStart(2, "0")}`;
}

function stateLabel(code) { return !code ? "" : (state.states[code] ? `${code} - ${state.states[code]}` : code); }

let activeCustomSelect = null;

function closeCustomSelect(restoreFocus = false) {
  if (!activeCustomSelect) return;
  const { menu, trigger, onOutside, onReposition, onKey } = activeCustomSelect;
  document.removeEventListener("mousedown", onOutside, true);
  document.removeEventListener("keydown", onKey, true);
  window.removeEventListener("scroll", onReposition, true);
  window.removeEventListener("resize", onReposition);
  trigger.classList.remove("open");
  trigger.setAttribute("aria-expanded", "false");
  menu.remove();
  activeCustomSelect = null;
  if (restoreFocus) trigger.focus();
}

function createDatePicker({ value = "", placeholder = "Select date", allowClear = false, className = "", style = "", onChange = null } = {}) {
  let current = String(value || "").slice(0, 10);
  const labelEl = el("span", { class: "dd-label" });
  const trigger = el("button", {
    type: "button",
    class: `select dd-trigger${className ? " " + className : ""}`,
    style: style && style.includes("width:") ? `${style};width:100%` : style,
    "aria-haspopup": "dialog",
    "aria-expanded": "false",
  }, labelEl, icon("calendar", "dd-chevron"));
  const wrap = el("div", { class: "dd-wrap", style: style && style.includes("width:") ? style : "" }, trigger);

  const syncLabel = () => {
    labelEl.textContent = current ? formatDate(current) : placeholder;
    trigger.classList.toggle("is-placeholder", !current);
  };
  syncLabel();

  const openCal = () => {
    if (activeCustomSelect && activeCustomSelect.trigger === trigger) { closeCustomSelect(); return; }
    closeCustomSelect();

    const today = todayISO();
    const base = /^\d{4}-\d{2}-\d{2}$/.test(current) ? current : today;
    let [viewY, viewM] = base.split("-").map(Number);

    const menu = el("div", { class: "dd-menu cal-menu", role: "dialog" });
    const titleEl = el("span", { class: "cal-title" });
    const gridEl = el("div", { class: "cal-grid" });

    const pick = (iso) => {
      const prev = current;
      current = iso;
      syncLabel();
      closeCustomSelect(true);
      if (prev !== current && typeof onChange === "function") onChange({ target: wrap, value: current });
    };

    const renderGrid = () => {
      const monthLabel = new Date(viewY, viewM - 1, 1).toLocaleDateString("en-US", { month: "long", year: "numeric" });
      titleEl.textContent = monthLabel;
      const firstDow = new Date(viewY, viewM - 1, 1).getDay();
      const daysInMonth = new Date(viewY, viewM, 0).getDate();
      const prevDays = new Date(viewY, viewM - 1, 0).getDate();
      const cells = [];

      for (let i = firstDow - 1; i >= 0; i--) {
        const d = prevDays - i;
        const m = viewM === 1 ? 12 : viewM - 1;
        const y = viewM === 1 ? viewY - 1 : viewY;
        const iso = `${y}-${String(m).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
        cells.push(el("button", { type: "button", class: `cal-day is-out${iso === current ? " is-selected" : ""}`, text: String(d), onMouseDown: (e) => { e.preventDefault(); pick(iso); } }));
      }
      for (let d = 1; d <= daysInMonth; d++) {
        const iso = `${viewY}-${String(viewM).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
        const cls = `cal-day${iso === today ? " is-today" : ""}${iso === current ? " is-selected" : ""}`;
        cells.push(el("button", { type: "button", class: cls, text: String(d), onMouseDown: (e) => { e.preventDefault(); pick(iso); } }));
      }
      const rem = (7 - (cells.length % 7)) % 7;
      for (let d = 1; d <= rem; d++) {
        const m = viewM === 12 ? 1 : viewM + 1;
        const y = viewM === 12 ? viewY + 1 : viewY;
        const iso = `${y}-${String(m).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
        cells.push(el("button", { type: "button", class: `cal-day is-out${iso === current ? " is-selected" : ""}`, text: String(d), onMouseDown: (e) => { e.preventDefault(); pick(iso); } }));
      }
      gridEl.replaceChildren(...cells);
    };

    const shiftMonth = (delta) => {
      viewM += delta;
      if (viewM < 1) { viewM = 12; viewY--; }
      if (viewM > 12) { viewM = 1; viewY++; }
      renderGrid();
    };

    menu.append(
      el("div", { class: "cal-head" },
        el("button", { type: "button", class: "cal-nav", onMouseDown: (e) => { e.preventDefault(); shiftMonth(-1); } }, icon("chevronLeft", "icon-sm")),
        titleEl,
        el("button", { type: "button", class: "cal-nav", onMouseDown: (e) => { e.preventDefault(); shiftMonth(1); } }, icon("chevronRight", "icon-sm"))
      ),
      el("div", { class: "cal-weekdays" }, ["Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"].map((d) => el("span", { text: d }))),
      gridEl,
      el("div", { class: "cal-foot" },
        el("button", { type: "button", class: "cal-foot-btn", text: "Today", onMouseDown: (e) => { e.preventDefault(); pick(today); } }),
        allowClear ? el("button", { type: "button", class: "cal-foot-btn muted", text: "Clear", onMouseDown: (e) => { e.preventDefault(); pick(""); } }) : el("span")
      )
    );
    renderGrid();

    const position = () => {
      const r = trigger.getBoundingClientRect();
      const left = Math.max(8, Math.min(r.left, window.innerWidth - 266));
      menu.style.left = `${left}px`;
      menu.style.width = "258px";
      const spaceBelow = window.innerHeight - r.bottom - 10;
      const spaceAbove = r.top - 10;
      if (spaceBelow < 280 && spaceAbove > spaceBelow) {
        menu.style.top = "auto";
        menu.style.bottom = `${window.innerHeight - r.top + 4}px`;
      } else {
        menu.style.bottom = "auto";
        menu.style.top = `${r.bottom + 4}px`;
      }
    };

    const onOutside = (e) => { if (!menu.contains(e.target) && !trigger.contains(e.target)) closeCustomSelect(); };
    const onReposition = () => position();
    const onKey = (e) => { if (e.key === "Escape") { e.preventDefault(); closeCustomSelect(true); } };

    document.body.appendChild(menu);
    position();
    trigger.classList.add("open");
    trigger.setAttribute("aria-expanded", "true");
    document.addEventListener("mousedown", onOutside, true);
    document.addEventListener("keydown", onKey, true);
    window.addEventListener("scroll", onReposition, true);
    window.addEventListener("resize", onReposition);
    activeCustomSelect = { menu, trigger, onOutside, onReposition, onKey };
  };

  trigger.addEventListener("click", openCal);
  Object.defineProperty(wrap, "value", {
    get() { return current; },
    set(v) { current = String(v || "").slice(0, 10); syncLabel(); },
  });
  return wrap;
}

function createMonthPicker({ value = "", placeholder = "All Months", className = "", style = "", onChange = null } = {}) {
  let current = String(value || "").slice(0, 7);
  const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  const labelEl = el("span", { class: "dd-label" });
  const trigger = el("button", {
    type: "button",
    class: `select dd-trigger${className ? " " + className : ""}`,
    style: style && style.includes("width:") ? `${style};width:100%` : style,
    "aria-haspopup": "dialog",
    "aria-expanded": "false",
  }, labelEl, icon("calendar", "dd-chevron"));
  const wrap = el("div", { class: "dd-wrap", style: style && style.includes("width:") ? style : "" }, trigger);

  const formatYM = (ym) => {
    if (!/^\d{4}-\d{2}$/.test(ym)) return placeholder;
    const [y, m] = ym.split("-").map(Number);
    return `${MONTHS[m - 1]} ${y}`;
  };

  const syncLabel = () => {
    labelEl.textContent = current ? formatYM(current) : placeholder;
    trigger.classList.toggle("is-placeholder", !current);
  };
  syncLabel();

  const openCal = () => {
    if (activeCustomSelect && activeCustomSelect.trigger === trigger) { closeCustomSelect(); return; }
    closeCustomSelect();

    const thisMonth = currentMonthISO();
    let viewY = /^\d{4}-\d{2}$/.test(current) ? Number(current.slice(0, 4)) : Number(thisMonth.slice(0, 4));
    const menu = el("div", { class: "dd-menu cal-menu", role: "dialog" });
    const yearEl = el("span", { class: "cal-title" });
    const gridEl = el("div", { class: "cal-months" });

    const pick = (ym) => {
      const prev = current;
      current = ym;
      syncLabel();
      closeCustomSelect(true);
      if (prev !== current && typeof onChange === "function") onChange({ target: wrap, value: current });
    };

    const renderMonths = () => {
      yearEl.textContent = String(viewY);
      gridEl.replaceChildren(...MONTHS.map((name, idx) => {
        const ym = `${viewY}-${String(idx + 1).padStart(2, "0")}`;
        return el("button", {
          type: "button",
          class: `cal-month${ym === current ? " is-selected" : ""}`,
          text: name,
          onMouseDown: (e) => { e.preventDefault(); pick(ym); },
        });
      }));
    };

    menu.append(
      el("div", { class: "cal-head" },
        el("button", { type: "button", class: "cal-nav", onMouseDown: (e) => { e.preventDefault(); viewY--; renderMonths(); } }, icon("chevronLeft", "icon-sm")),
        yearEl,
        el("button", { type: "button", class: "cal-nav", onMouseDown: (e) => { e.preventDefault(); viewY++; renderMonths(); } }, icon("chevronRight", "icon-sm"))
      ),
      gridEl,
      el("div", { class: "cal-foot" },
        el("button", { type: "button", class: "cal-foot-btn", text: "This Month", onMouseDown: (e) => { e.preventDefault(); pick(thisMonth); } }),
        el("button", { type: "button", class: "cal-foot-btn muted", text: "All Time", onMouseDown: (e) => { e.preventDefault(); pick(""); } })
      )
    );
    renderMonths();

    const position = () => {
      const r = trigger.getBoundingClientRect();
      const left = Math.max(8, Math.min(r.left, window.innerWidth - 266));
      menu.style.left = `${left}px`;
      menu.style.width = "258px";
      const spaceBelow = window.innerHeight - r.bottom - 10;
      const spaceAbove = r.top - 10;
      if (spaceBelow < 250 && spaceAbove > spaceBelow) {
        menu.style.top = "auto";
        menu.style.bottom = `${window.innerHeight - r.top + 4}px`;
      } else {
        menu.style.bottom = "auto";
        menu.style.top = `${r.bottom + 4}px`;
      }
    };

    const onOutside = (e) => { if (!menu.contains(e.target) && !trigger.contains(e.target)) closeCustomSelect(); };
    const onReposition = () => position();
    const onKey = (e) => { if (e.key === "Escape") { e.preventDefault(); closeCustomSelect(true); } };

    document.body.appendChild(menu);
    position();
    trigger.classList.add("open");
    trigger.setAttribute("aria-expanded", "true");
    document.addEventListener("mousedown", onOutside, true);
    document.addEventListener("keydown", onKey, true);
    window.addEventListener("scroll", onReposition, true);
    window.addEventListener("resize", onReposition);
    activeCustomSelect = { menu, trigger, onOutside, onReposition, onKey };
  };

  trigger.addEventListener("click", openCal);
  Object.defineProperty(wrap, "value", {
    get() { return current; },
    set(v) { current = String(v || "").slice(0, 7); syncLabel(); },
  });
  return wrap;
}

function createSelect({ options = [], value = "", placeholder = "Select…", disabled = false, searchable = null, className = "", style = "", onChange = null } = {}) {
  let opts = options.map((o) => ({ value: String(o.value ?? ""), label: String(o.label ?? o.value ?? "") }));
  let current = value === null || value === undefined ? "" : String(value);
  let isDisabled = Boolean(disabled);

  const labelEl = el("span", { class: "dd-label" });
  const trigger = el("button", {
    type: "button",
    class: `select dd-trigger${className ? " " + className : ""}`,
    style,
    disabled: isDisabled,
    "aria-haspopup": "listbox",
    "aria-expanded": "false",
  }, labelEl, icon("chevronDown", "dd-chevron"));

  const wrap = el("div", { class: "dd-wrap", style: style && style.includes("width:") ? style : "" }, trigger);
  if (style && style.includes("width:")) trigger.style.width = "100%";

  const syncLabel = () => {
    const found = opts.find((o) => o.value === current);
    if (found) {
      labelEl.textContent = found.label;
      trigger.classList.toggle("is-placeholder", found.value === "" && opts.length > 0 && placeholder !== null && found.label === placeholder);
    } else if (placeholder) {
      labelEl.textContent = placeholder;
      trigger.classList.add("is-placeholder");
    } else {
      labelEl.textContent = opts[0]?.label || "";
      trigger.classList.remove("is-placeholder");
    }
  };
  syncLabel();

  const openMenu = () => {
    if (isDisabled) return;
    if (activeCustomSelect && activeCustomSelect.trigger === trigger) {
      closeCustomSelect(true);
      return;
    }
    closeItemAutocomplete();
    closeCustomSelect();

    const useSearch = searchable !== null ? Boolean(searchable) : opts.length > 7;
    const menu = el("div", { class: "dd-menu", role: "listbox" });
    const searchIn = useSearch ? el("input", { class: "dd-search", type: "text", placeholder: "Search…", autocomplete: "off" }) : null;
    const listEl = el("div", { class: "dd-list" });
    if (searchIn) menu.appendChild(el("div", { class: "dd-search-wrap" }, searchIn));
    menu.appendChild(listEl);
    document.body.appendChild(menu);

    let filtered = opts;
    let activeIdx = Math.max(0, opts.findIndex((o) => o.value === current));

    const position = () => {
      const r = trigger.getBoundingClientRect();
      if (!document.body.contains(trigger) || (r.width === 0 && r.height === 0)) {
        closeCustomSelect();
        return;
      }
      const width = Math.max(r.width, 130);
      let left = r.left;
      if (left + width > window.innerWidth - 10) left = Math.max(10, window.innerWidth - width - 10);
      const spaceBelow = window.innerHeight - r.bottom - 10;
      const spaceAbove = r.top - 10;
      menu.style.width = `${width}px`;
      menu.style.left = `${left}px`;
      if (spaceBelow < 180 && spaceAbove > spaceBelow) {
        menu.style.top = "auto";
        menu.style.bottom = `${window.innerHeight - r.top + 4}px`;
        listEl.style.maxHeight = `${Math.max(96, Math.min(260, spaceAbove - (useSearch ? 46 : 0)))}px`;
      } else {
        menu.style.bottom = "auto";
        menu.style.top = `${r.bottom + 4}px`;
        listEl.style.maxHeight = `${Math.max(96, Math.min(260, spaceBelow - (useSearch ? 46 : 0)))}px`;
      }
    };

    const pick = (opt) => {
      const prev = current;
      current = opt.value;
      syncLabel();
      closeCustomSelect(true);
      if (prev !== current && typeof onChange === "function") onChange({ target: wrap, value: current });
    };

    const renderList = () => {
      const q = (searchIn?.value || "").trim().toLowerCase();
      filtered = q ? opts.filter((o) => o.label.toLowerCase().includes(q) || o.value.toLowerCase().includes(q)) : opts;
      if (activeIdx >= filtered.length) activeIdx = 0;
      if (!filtered.length) {
        listEl.replaceChildren(el("div", { class: "dd-empty", text: "No matches" }));
        position();
        return;
      }
      listEl.replaceChildren(...filtered.map((opt, idx) => {
        const isSel = opt.value === current;
        return el("button", {
          type: "button",
          class: `dd-option${isSel ? " selected" : ""}${idx === activeIdx ? " active" : ""}`,
          role: "option",
          "aria-selected": isSel ? "true" : "false",
          onMouseDown: (e) => { e.preventDefault(); pick(opt); },
          onMouseEnter: () => {
            activeIdx = idx;
            listEl.querySelectorAll(".dd-option").forEach((n, i) => n.classList.toggle("active", i === activeIdx));
          },
        },
          el("span", { class: "dd-option-text", text: opt.label }),
          isSel ? icon("check", "dd-check") : null
        );
      }));
      position();
      listEl.querySelectorAll(".dd-option")[activeIdx]?.scrollIntoView({ block: "nearest" });
    };

    if (searchIn) searchIn.addEventListener("input", () => { activeIdx = 0; renderList(); });

    const onOutside = (e) => {
      if (!menu.contains(e.target) && !trigger.contains(e.target)) closeCustomSelect();
    };
    const onReposition = (e) => {
      if (e && e.target && menu.contains(e.target)) return;
      position();
    };
    const onKey = (e) => {
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); closeCustomSelect(true); }
      else if (e.key === "ArrowDown") {
        e.preventDefault();
        if (!filtered.length) return;
        activeIdx = (activeIdx + 1) % filtered.length;
        const nodes = listEl.querySelectorAll(".dd-option");
        nodes.forEach((n, i) => n.classList.toggle("active", i === activeIdx));
        nodes[activeIdx]?.scrollIntoView({ block: "nearest" });
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        if (!filtered.length) return;
        activeIdx = (activeIdx - 1 + filtered.length) % filtered.length;
        const nodes = listEl.querySelectorAll(".dd-option");
        nodes.forEach((n, i) => n.classList.toggle("active", i === activeIdx));
        nodes[activeIdx]?.scrollIntoView({ block: "nearest" });
      } else if (e.key === "Enter") {
        if (filtered[activeIdx]) { e.preventDefault(); pick(filtered[activeIdx]); }
      } else if (e.key === "Tab") {
        closeCustomSelect();
      }
    };

    trigger.classList.add("open");
    trigger.setAttribute("aria-expanded", "true");
    document.addEventListener("mousedown", onOutside, true);
    document.addEventListener("keydown", onKey, true);
    window.addEventListener("scroll", onReposition, true);
    window.addEventListener("resize", onReposition);

    activeCustomSelect = { menu, trigger, onOutside, onReposition, onKey };
    renderList();
    if (searchIn) setTimeout(() => searchIn.focus(), 0);
  };

  trigger.addEventListener("click", openMenu);
  trigger.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (!activeCustomSelect || activeCustomSelect.trigger !== trigger) openMenu();
    }
  });

  Object.defineProperty(wrap, "value", {
    get() { return current; },
    set(v) {
      current = v === null || v === undefined ? "" : String(v);
      syncLabel();
    },
  });
  Object.defineProperty(wrap, "disabled", {
    get() { return isDisabled; },
    set(v) {
      isDisabled = Boolean(v);
      trigger.disabled = isDisabled;
      if (isDisabled && activeCustomSelect?.trigger === trigger) closeCustomSelect();
    },
  });
  wrap.setOptions = (nextOpts, nextVal) => {
    opts = nextOpts.map((o) => ({ value: String(o.value ?? ""), label: String(o.label ?? o.value ?? "") }));
    if (nextVal !== undefined) current = nextVal === null ? "" : String(nextVal);
    syncLabel();
  };
  wrap.focus = () => trigger.focus();
  return wrap;
}

function stateSelectEl(selectedCode, onChange = null) {
  const entries = Object.entries(state.states || {}).sort((a, b) => a[0].localeCompare(b[0]));
  return createSelect({
    value: selectedCode || "",
    placeholder: "Select state…",
    searchable: true,
    options: [
      { value: "", label: "Select state…" },
      ...entries.map(([code, name]) => ({ value: code, label: `${code} - ${name}` })),
    ],
    onChange,
  });
}

function currencySelectEl(selectedCode, onChange = null) {
  const cur = String(selectedCode || "INR").trim().toUpperCase();
  const list = CURRENCIES.includes(cur) ? CURRENCIES : [cur, ...CURRENCIES];
  return createSelect({
    value: cur,
    searchable: false,
    options: list.map((c) => ({ value: c, label: c })),
    onChange,
  });
}

function gstRateSelectEl(selectedVal, disabled, onChange) {
  const val = String(selectedVal ?? "18").trim();
  const options = GST_SLABS.includes(val) ? GST_SLABS : [...GST_SLABS, val].sort((a, b) => Number(a) - Number(b));
  return createSelect({
    value: val,
    disabled,
    searchable: false,
    className: "num",
    options: options.map((slab) => ({ value: slab, label: `${slab}%` })),
    onChange,
  });
}

let activeItemMenu = null;

function closeItemAutocomplete() {
  if (!activeItemMenu) return;
  const { menu, onOutside, onReposition } = activeItemMenu;
  document.removeEventListener("mousedown", onOutside, true);
  window.removeEventListener("scroll", onReposition, true);
  window.removeEventListener("resize", onReposition);
  menu.remove();
  activeItemMenu = null;
}

function openItemAutocomplete(input, getItems, getPriceMode, getCurrency, onSelect) {
  closeItemAutocomplete();

  const menu = el("div", { class: "item-ac-menu", role: "listbox" });
  document.body.appendChild(menu);

  let activeIdx = 0;
  let matches = [];

  const position = () => {
    const r = input.getBoundingClientRect();
    if (!document.body.contains(input) || (r.width === 0 && r.height === 0)) {
      closeItemAutocomplete();
      return;
    }
    const width = Math.max(r.width, 310);
    let left = r.left;
    if (left + width > window.innerWidth - 12) left = Math.max(12, window.innerWidth - width - 12);
    const spaceBelow = window.innerHeight - r.bottom - 10;
    const spaceAbove = r.top - 10;
    menu.style.width = `${width}px`;
    menu.style.left = `${left}px`;
    if (spaceBelow < 210 && spaceAbove > spaceBelow) {
      menu.style.top = "auto";
      menu.style.bottom = `${window.innerHeight - r.top + 4}px`;
      menu.style.maxHeight = `${Math.min(290, spaceAbove)}px`;
    } else {
      menu.style.bottom = "auto";
      menu.style.top = `${r.bottom + 4}px`;
      menu.style.maxHeight = `${Math.min(290, Math.max(120, spaceBelow))}px`;
    }
  };

  const render = () => {
    const q = input.value.trim().toLowerCase();
    const all = getItems() || [];
    matches = q
      ? all.filter((it) =>
          (it.name || "").toLowerCase().includes(q) ||
          (it.hsn_code || "").toLowerCase().includes(q) ||
          (it.sku || "").toLowerCase().includes(q) ||
          (it.description || "").toLowerCase().includes(q)
        )
      : all;
    matches = matches.slice(0, 40);
    if (activeIdx >= matches.length) activeIdx = 0;

    if (!matches.length) {
      const msg = all.length
        ? `No saved match for “${input.value.trim()}” — will add as a custom line item.`
        : "No saved items yet — type a name to add a custom line item.";
      menu.replaceChildren(el("div", { class: "item-ac-empty", text: msg }));
      position();
      return;
    }

    const mode = getPriceMode();
    const cur = getCurrency();
    menu.replaceChildren(...matches.map((it, i) => {
      const metaParts = [];
      if (it.hsn_code) metaParts.push(`HSN ${it.hsn_code}`);
      if (it.sku) metaParts.push(it.sku);
      const isLow = it.track_stock && Number(it.stock_qty) <= Number(it.low_stock_threshold);
      const priceCents = mode === "inclusive" ? it.final_price_cents : it.base_price_cents;
      return el("button", {
        type: "button",
        class: `item-ac-item${i === activeIdx ? " active" : ""}`,
        role: "option",
        onMouseDown: (e) => {
          e.preventDefault();
          closeItemAutocomplete();
          onSelect(it);
        },
        onMouseEnter: () => {
          activeIdx = i;
          menu.querySelectorAll(".item-ac-item").forEach((node, idx) => node.classList.toggle("active", idx === activeIdx));
        },
      },
        el("div", { class: "item-ac-main" },
          el("div", { class: "item-ac-name", text: it.name }),
          el("div", { class: "item-ac-meta" },
            metaParts.join(" · "),
            it.track_stock ? el("span", { class: isLow ? "item-ac-low" : "", text: `${metaParts.length ? " · " : ""}Stock: ${it.stock_qty} ${it.unit || "pcs"}` }) : null
          )
        ),
        el("div", { class: "item-ac-side" },
          el("div", { class: "item-ac-price", text: formatMoney(priceCents, cur) }),
          el("div", { class: "item-ac-gst", text: `${bpsToInput(it.gst_rate_bps)}% GST` })
        )
      );
    }));
    position();
  };

  const onOutside = (e) => {
    if (e.target !== input && !menu.contains(e.target)) closeItemAutocomplete();
  };
  const onReposition = () => position();

  document.addEventListener("mousedown", onOutside, true);
  window.addEventListener("scroll", onReposition, true);
  window.addEventListener("resize", onReposition);

  activeItemMenu = { menu, input, onOutside, onReposition, render,
    move(delta) {
      if (!matches.length) return;
      activeIdx = (activeIdx + delta + matches.length) % matches.length;
      const nodes = menu.querySelectorAll(".item-ac-item");
      nodes.forEach((node, idx) => node.classList.toggle("active", idx === activeIdx));
      nodes[activeIdx]?.scrollIntoView({ block: "nearest" });
    },
    pick() {
      if (!matches.length) return false;
      const chosen = matches[activeIdx];
      closeItemAutocomplete();
      onSelect(chosen);
      return true;
    },
  };
  render();
}

function methodLabel(code) { return (PAYMENT_METHODS.find(([k]) => k === code) || [null, code])[1]; }

function statusBadge(inv) {
  const label = inv.is_overdue ? "overdue" : inv.status;
  return el("span", { class: `badge badge-dot badge-${label}`, text: label });
}

function monogram(name) {
  const words = String(name || "B").trim().split(/\s+/).filter(Boolean);
  return words.length >= 2 ? (words[0][0] + words[1][0]).toUpperCase() : (words[0] || "B").slice(0, 2).toUpperCase();
}

function amountInWords(cents, currency) {
  const ones = ["", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"];
  const tens = ["", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"];
  function twoDigit(n) { return n < 20 ? ones[n] : tens[Math.floor(n / 10)] + (n % 10 ? " " + ones[n % 10] : ""); }
  function threeDigit(n) { const h = Math.floor(n / 100), r = n % 100; return (h ? ones[h] + " Hundred" + (r ? " " : "") : "") + twoDigit(r); }
  function toWordsIndian(n) {
    if (n === 0) return "Zero";
    const parts = [];
    const crore = Math.floor(n / 10000000); n %= 10000000;
    const lakh = Math.floor(n / 100000); n %= 100000;
    const thousand = Math.floor(n / 1000); n %= 1000;
    if (crore) parts.push(toWordsIndian(crore) + " Crore");
    if (lakh) parts.push(twoDigit(lakh) + " Lakh");
    if (thousand) parts.push(twoDigit(thousand) + " Thousand");
    if (n) parts.push(threeDigit(n));
    return parts.join(" ");
  }
  function toWordsIntl(n) {
    if (n === 0) return "Zero";
    const parts = [];
    const billion = Math.floor(n / 1e9); n %= 1e9;
    const million = Math.floor(n / 1e6); n %= 1e6;
    const thousand = Math.floor(n / 1000); n %= 1000;
    if (billion) parts.push(threeDigit(billion) + " Billion");
    if (million) parts.push(threeDigit(million) + " Million");
    if (thousand) parts.push(threeDigit(thousand) + " Thousand");
    if (n) parts.push(threeDigit(n));
    return parts.join(" ");
  }
  const whole = Math.floor(Math.max(0, Number(cents) || 0) / 100);
  const sub = Math.max(0, Number(cents) || 0) % 100;
  const units = { INR: ["Rupees", "Paise", true], USD: ["Dollars", "Cents", false], EUR: ["Euros", "Cents", false], GBP: ["Pounds", "Pence", false] };
  const [majorName, minorName, useIndian] = units[currency] || [currency, "Units", false];
  const fn = useIndian ? toWordsIndian : toWordsIntl;
  return sub > 0 ? `${majorName} ${fn(whole)} and ${fn(sub)} ${minorName} Only` : `${majorName} ${fn(whole)} Only`;
}

function gstSlabButtons(currentValue, onPick) {
  return el("div", { class: "slab-row" }, GST_SLABS.map((slab) => el("button", { type: "button", class: `slab-btn ${String(currentValue).trim() === slab ? "active" : ""}`, text: `${slab}%`, onClick: () => onPick(slab) })));
}

function makeDropdown(triggerLabel, triggerIcon, entries) {
  const panel = el("div", { class: "menu-panel hidden" });
  for (const item of entries) {
    if (item.href) {
      panel.appendChild(el("a", { class: "menu-item", href: item.href, download: item.download || "", target: item.target || null, onClick: () => panel.classList.add("hidden") }, icon(item.icon, "icon-sm"), el("span", { text: item.label })));
    } else {
      panel.appendChild(el("button", { type: "button", class: "menu-item", onClick: () => { panel.classList.add("hidden"); item.onClick(); } }, icon(item.icon, "icon-sm"), el("span", { text: item.label })));
    }
  }
  const btn = el("button", {
    type: "button", class: "btn",
    onClick: (e) => {
      e.stopPropagation();
      const wasOpen = !panel.classList.contains("hidden");
      document.querySelectorAll(".menu-panel").forEach((p) => p.classList.add("hidden"));
      if (!wasOpen) panel.classList.remove("hidden");
    },
  }, icon(triggerIcon, "icon-sm"), el("span", { text: triggerLabel }));
  return el("div", { class: "menu-wrap" }, btn, panel);
}

document.addEventListener("click", () => { document.querySelectorAll(".menu-panel").forEach((p) => p.classList.add("hidden")); });

function setHeader(title, subtitle, ...actions) {
  tbTitleEl.textContent = title;
  tbSubEl.textContent = subtitle || "";
  tbSubEl.classList.toggle("hidden", !subtitle);
  setChildren(tbActionsEl, actions);
  const biz = state.settings?.business_name || "Sun Qwin Enterprises";
  document.title = title ? `${title} — ${biz}` : biz;
}

// ---------- Sidebar Shell ----------

function toggleSidebarCollapse() {
  state.sidebarCollapsed = !state.sidebarCollapsed;
  savePrefs({ sidebarCollapsed: state.sidebarCollapsed });
  renderSidebar();
}

function renderSidebar() {
  const st = state.settings;
  const d = state.dashboard;

  sidebarEl.classList.toggle("collapsed", state.sidebarCollapsed);
  const collapseBtn = document.getElementById("sb-collapse-btn");
  if (collapseBtn) {
    collapseBtn.replaceChildren(icon(state.sidebarCollapsed ? "panelLeftOpen" : "panelLeftClose", "icon-sm"));
    collapseBtn.title = state.sidebarCollapsed ? "Expand sidebar ([)" : "Minimize sidebar ([)";
    collapseBtn.setAttribute("aria-label", collapseBtn.title);
  }

  const logoEl = document.getElementById("sb-logo");
  if (st?.has_logo) {
    logoEl.replaceChildren(el("img", { src: `/api/settings/asset/logo?v=${state.assetRev}`, alt: st.business_name }));
  } else {
    logoEl.textContent = monogram(st?.business_name || "Sun Qwin Enterprises");
  }
  document.getElementById("brand-title").textContent = st?.business_name || "Sun Qwin Enterprises";
  document.getElementById("brand-sub").textContent = st?.tax_id ? `GSTIN: ${st.tax_id}` : "GST Invoice Manager";

  const navLink = (routeKey, ic, label, badge = null, badgeCls = "") => {
    const active = state.route === routeKey ||
      (routeKey === "invoices" && state.route === "invoice-detail" && state.activeInvoice?.status !== "quote") ||
      (routeKey === "quotes" && state.route === "invoice-detail" && state.activeInvoice?.status === "quote") ||
      (routeKey === "invoices" && state.route === "invoice-form");
    return el("button", {
      type: "button",
      class: `sb-link ${active ? "active" : ""}`,
      title: state.sidebarCollapsed ? label : null,
      onClick: () => { navigate(`#/${routeKey}`); },
    },
      icon(ic, "icon"),
      el("span", { class: "sb-label", text: label }),
      badge !== null && badge !== undefined && badge > 0 ? el("span", { class: `sb-badge ${badgeCls}`, text: String(badge) }) : null
    );
  };

  const dirtyTabsCount = state.invoiceTabs.filter((t) => t.dirty).length;
  const sellBadge = dirtyTabsCount > 0 ? dirtyTabsCount : (d?.overdue_count || 0);
  const sellBadgeCls = dirtyTabsCount > 0 ? "accent" : "danger";

  sbNavEl.replaceChildren(
    el("div", { class: "sb-group" },
      el("div", { class: "sb-group-label", text: "Overview" }),
      navLink("home", "home", "Home")
    ),
    el("div", { class: "sb-group" },
      el("div", { class: "sb-group-label", text: "Sell" }),
      navLink("invoices", "invoices", "Invoices", sellBadge, sellBadgeCls),
      navLink("quotes", "quotes", "Quotes", d?.quote_count || 0),
      navLink("expenses", "expenses", "Expenses")
    ),
    el("div", { class: "sb-group" },
      el("div", { class: "sb-group-label", text: "Directory" }),
      navLink("items", "items", "Items & Stock", d?.low_stock_count || 0, "warn"),
      navLink("customers", "customers", "Customers", d?.customer_count || 0)
    ),
    el("div", { class: "sb-group" },
      el("div", { class: "sb-group-label", text: "Insights" }),
      navLink("reports", "reports", "Reports & GSTR-1"),
      navLink("calculator", "calc", "Tools")
    )
  );

  const settingsBtn = document.getElementById("sb-settings-btn");
  const isAdmin = state.auth.user?.role === "admin";
  settingsBtn.style.display = isAdmin ? "" : "none";
  settingsBtn.className = `sb-link ${state.route === "settings" ? "active" : ""}`;
  settingsBtn.title = state.sidebarCollapsed ? "Settings" : "";
  settingsBtn.replaceChildren(icon("settings", "icon"), el("span", { class: "sb-label", text: "Settings" }));

  const lockBtn = document.getElementById("sb-lock-btn");
  if (lockBtn) {
    lockBtn.title = state.sidebarCollapsed ? "Lock (PIN)" : "";
    lockBtn.replaceChildren(icon("lock", "icon"), el("span", { class: "sb-label", text: "Lock" }));
  }
  const logoutBtn = document.getElementById("sb-logout-btn");
  if (logoutBtn) {
    const uname = state.auth.user?.display_name || "User";
    logoutBtn.title = state.sidebarCollapsed ? `Sign out (${uname})` : "";
    logoutBtn.replaceChildren(icon("logOut", "icon"), el("span", { class: "sb-label", text: `Sign out · ${uname}` }));
  }
}

// ---------- Persistent Multi-Invoice Tabs ----------

function tabHash(tab) {
  if (tab.kind === "new") return `#/invoices/new/${tab.id}`;
  if (tab.kind === "quote-new") return `#/quotes/new/${tab.id}`;
  if (tab.kind === "edit") return `#/invoices/${tab.invoiceId}/edit`;
  return `#/invoices/${tab.invoiceId}`;
}

function makeTabId(prefix) {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
}

function renderInvoiceTabs() {
  if (!invTabsBarEl) return;
  const onSellSection = ["invoices", "invoice-detail", "invoice-form"].includes(state.route);
  invTabsBarEl.classList.toggle("hidden", !onSellSection);
  if (!onSellSection) return;

  const homeActive = state.route === "invoices";
  const homeTab = el("button", {
    type: "button",
    class: `inv-tab-home ${homeActive ? "active" : ""}`,
    role: "tab",
    "aria-selected": homeActive ? "true" : "false",
    onClick: () => navigate("#/invoices"),
  }, icon("invoices", "icon-sm"), "All Invoices");

  const tabs = state.invoiceTabs.map((t) => {
    const active = state.activeTabId === t.id && (state.route === "invoice-detail" || state.route === "invoice-form");
    return el("div", {
      class: `inv-tab ${active ? "active" : ""}`,
      role: "tab",
      "aria-selected": active ? "true" : "false",
      tabindex: "0",
      title: t.title,
      onClick: (e) => {
        if (e.target.closest(".inv-tab-close")) return;
        navigate(tabHash(t));
      },
      onKeyDown: (e) => {
        if (e.key === "Enter" || e.key === " ") { e.preventDefault(); navigate(tabHash(t)); }
      },
    },
      t.dirty ? el("span", { class: "inv-tab-dot", title: "Unsaved changes" }) : null,
      el("span", { class: "inv-tab-title", text: t.title }),
      el("button", {
        type: "button",
        class: "inv-tab-close",
        title: "Close tab",
        "aria-label": `Close ${t.title}`,
        text: "×",
        onClick: (e) => { e.stopPropagation(); closeInvoiceTab(t.id); },
      })
    );
  });

  const addBtn = el("button", {
    type: "button",
    class: "inv-tab-add",
    title: "Open another invoice tab",
    "aria-label": "New invoice tab",
    onClick: () => openNewInvoiceTab(true, "new"),
  }, icon("plus", "icon-sm"), "New Invoice");

  setChildren(
    invTabsBarEl,
    homeTab,
    state.invoiceTabs.length ? el("span", { class: "inv-tab-sep" }) : null,
    ...tabs,
    addBtn
  );
  invTabsBarEl.querySelector(".inv-tab.active")?.scrollIntoView({ inline: "nearest", block: "nearest" });
}

function openNewInvoiceTab(forceNew = false, kind = "new") {
  if (!forceNew) {
    const existingEmpty = state.invoiceTabs.find((t) => t.kind === kind && !t.dirty);
    if (existingEmpty) {
      state.activeTabId = existingEmpty.id;
      navigate(tabHash(existingEmpty));
      return existingEmpty;
    }
  }
  const tab = {
    id: makeTabId(kind === "quote-new" ? "qnew" : "new"),
    kind,
    invoiceId: null,
    title: kind === "quote-new" ? "New Quote" : "New Invoice",
    dirty: false,
    draft: null,
  };
  state.invoiceTabs.push(tab);
  state.activeTabId = tab.id;
  saveTabs();
  navigate(tabHash(tab));
  return tab;
}

function upsertInvoiceTab(inv, mode = "view") {
  let tab = state.invoiceTabs.find((t) => t.invoiceId === inv.id);
  if (!tab) {
    tab = { id: `inv-${inv.id}`, kind: mode, invoiceId: inv.id, title: inv.invoice_number, dirty: false, draft: null };
    state.invoiceTabs.push(tab);
  } else {
    tab.kind = mode;
    tab.title = mode === "edit" ? `Edit ${inv.invoice_number}` : inv.invoice_number;
  }
  state.activeTabId = tab.id;
  saveTabs();
  return tab;
}

function removeTabByInvoiceId(invoiceId) {
  const idx = state.invoiceTabs.findIndex((t) => t.invoiceId === invoiceId);
  if (idx === -1) return;
  const wasActive = state.invoiceTabs[idx].id === state.activeTabId;
  state.invoiceTabs.splice(idx, 1);
  if (wasActive) state.activeTabId = null;
  saveTabs();
  renderInvoiceTabs();
}

function closeInvoiceTab(tabId) {
  const idx = state.invoiceTabs.findIndex((t) => t.id === tabId);
  if (idx === -1) return;
  const tab = state.invoiceTabs[idx];
  if (tab.dirty && !confirm(`Close "${tab.title}" and discard unsaved changes?`)) return;
  const wasActive = state.activeTabId === tabId && (state.route === "invoice-detail" || state.route === "invoice-form");
  state.invoiceTabs.splice(idx, 1);
  saveTabs();
  if (wasActive) {
    const next = state.invoiceTabs[idx] || state.invoiceTabs[idx - 1];
    if (next) {
      state.activeTabId = next.id;
      navigate(tabHash(next));
    } else {
      state.activeTabId = null;
      navigate("#/invoices");
    }
  } else {
    renderInvoiceTabs();
  }
}

// ---------- Persistent Hash Router ----------

function navigate(hash, replace = false) {
  if (replace) history.replaceState(null, "", hash);
  else if (window.location.hash !== hash) window.location.hash = hash;
  else handleRoute();
}

async function ensureAuth() {
  if (RENDER_TOKEN) {
    state.auth = { checked: true, authenticated: true, locked: false, user: { username: "render", display_name: "PDF", role: "user" } };
    return true;
  }
  const info = await api("/api/auth/status");
  state.auth = { checked: true, authenticated: Boolean(info.authenticated), locked: Boolean(info.locked), user: info.user || null };
  renderAuthGate();
  return state.auth.authenticated && !state.auth.locked;
}

let activePinKeyHandler = null;
function renderAuthGate() {
  if (activePinKeyHandler) {
    document.removeEventListener("keydown", activePinKeyHandler);
    activePinKeyHandler = null;
  }
  if (RENDER_TOKEN || (state.auth.authenticated && !state.auth.locked)) {
    authGateEl.classList.add("hidden");
    authGateEl.replaceChildren();
    return;
  }
  authGateEl.classList.remove("hidden");
  const errBox = el("div", { class: "form-error hidden", style: "margin-bottom:12px" });

  if (state.auth.authenticated && state.auth.locked) {
    let pin = "";
    const dots = Array.from({ length: 4 }, () => el("span", { class: "pin-dot" }));
    const syncDots = () => dots.forEach((d, i) => d.classList.toggle("filled", i < pin.length));
    const submitPin = async () => {
      errBox.classList.add("hidden");
      try {
        const info = await api("/api/auth/unlock-pin", { method: "POST", body: JSON.stringify({ pin }) });
        state.auth = { checked: true, authenticated: true, locked: false, user: info.user || state.auth.user };
        renderAuthGate();
        renderSidebar();
        await handleRoute();
      } catch (e) {
        pin = "";
        syncDots();
        setChildren(errBox, icon("alert", "icon"), el("span", { text: e.message }));
        errBox.classList.remove("hidden");
      }
    };
    const pushDigit = (d) => {
      if (pin.length >= 4) return;
      pin += d;
      syncDots();
      if (pin.length === 4) submitPin();
    };
    const popDigit = () => {
      pin = pin.slice(0, -1);
      syncDots();
    };
    activePinKeyHandler = (e) => {
      if (/^[0-9]$/.test(e.key)) { e.preventDefault(); pushDigit(e.key); }
      else if (e.key === "Backspace") { e.preventDefault(); popDigit(); }
    };
    document.addEventListener("keydown", activePinKeyHandler);

    const keys = ["1", "2", "3", "4", "5", "6", "7", "8", "9", "Clear", "0", "⌫"];
    authGateEl.replaceChildren(
      el("div", { class: "auth-card" },
        el("div", { class: "auth-head" },
          el("h2", { text: "App Locked" }),
          el("p", { text: `${state.auth.user?.display_name || "User"} · Enter 4-digit PIN` })
        ),
        errBox,
        el("div", { class: "pin-dots" }, ...dots),
        el("div", { class: "pin-pad" }, keys.map((k) => {
          if (k === "Clear") return el("button", { type: "button", class: "pin-key muted", text: "Clear", onClick: () => { pin = ""; syncDots(); } });
          if (k === "⌫") return el("button", { type: "button", class: "pin-key muted", text: "⌫", onClick: popDigit });
          return el("button", { type: "button", class: "pin-key", text: k, onClick: () => pushDigit(k) });
        })),
        el("div", { style: "text-align:center;margin-top:14px" },
          el("button", { type: "button", class: "btn btn-sm btn-ghost", text: "Switch User / Sign Out", onClick: async () => {
            await api("/api/auth/logout", { method: "POST" }).catch(() => {});
            state.auth = { checked: true, authenticated: false, locked: false, user: null };
            renderAuthGate();
          }})
        )
      )
    );
    return;
  }

  let selectedUser = "admin";
  const userIn = el("input", { class: "input", value: "admin", placeholder: "admin or rabi" });
  const passIn = el("input", { class: "input", type: "password", placeholder: "Password" });
  const adminSeg = el("button", { type: "button", class: "seg-btn active", text: "Admin", onClick: () => { selectedUser = "admin"; userIn.value = "admin"; adminSeg.classList.add("active"); userSeg.classList.remove("active"); passIn.focus(); } });
  const userSeg = el("button", { type: "button", class: "seg-btn", text: "Rabi", onClick: () => { selectedUser = "rabi"; userIn.value = "rabi"; userSeg.classList.add("active"); adminSeg.classList.remove("active"); passIn.focus(); } });
  const submitBtn = el("button", { type: "submit", class: "btn btn-primary", style: "width:100%;justify-content:center", text: "Sign In" });

  const form = el("form", { onSubmit: async (e) => {
    e.preventDefault();
    errBox.classList.add("hidden");
    submitBtn.disabled = true;
    try {
      const info = await api("/api/auth/login", { method: "POST", body: JSON.stringify({ username: userIn.value.trim() || selectedUser, password: passIn.value }) });
      state.auth = { checked: true, authenticated: true, locked: false, user: info.user || null };
      renderAuthGate();
      await loadCore();
      renderSidebar();
      await handleRoute();
    } catch (err) {
      setChildren(errBox, icon("alert", "icon"), el("span", { text: err.message }));
      errBox.classList.remove("hidden");
    } finally {
      submitBtn.disabled = false;
    }
  }},
    el("div", { style: "display:flex;justify-content:center;margin-bottom:14px" }, el("div", { class: "seg-group" }, adminSeg, userSeg)),
    el("div", { class: "field", style: "margin-bottom:10px" }, el("label", { text: "Username" }), userIn),
    el("div", { class: "field", style: "margin-bottom:14px" }, el("label", { text: "Password" }), passIn),
    submitBtn
  );

  authGateEl.replaceChildren(
    el("div", { class: "auth-card" },
      el("div", { class: "auth-head" },
        el("h2", { text: "Sun Qwin Enterprises" }),
        el("p", { text: "Sign in to continue" })
      ),
      errBox,
      form
    )
  );
  setTimeout(() => passIn.focus(), 20);
}

async function handleRoute() {
  closeItemAutocomplete();
  closeCustomSelect();
  const raw = (window.location.hash || "#/home").replace(/^#/, "");
  const parts = raw.split("/").filter(Boolean);
  const head = parts[0] || "home";

  try {
    if (!state.auth.checked) {
      const ok = await ensureAuth();
      if (!ok) return;
    } else if (!state.auth.authenticated || state.auth.locked) {
      renderAuthGate();
      return;
    }
    if (!state.settings) await loadCore();
    else {
      // Refresh dashboard badges quietly
      api("/api/dashboard").then((d) => { state.dashboard = d; renderSidebar(); }).catch(() => {});
    }

    if (head === "invoices" && parts[1] === "new") {
      const tabId = parts[2];
      let tab = tabId ? state.invoiceTabs.find((t) => t.id === tabId) : null;
      if (!tab) {
        if (tabId) {
          tab = { id: tabId, kind: "new", invoiceId: null, title: "New Invoice", dirty: false, draft: null };
          state.invoiceTabs.push(tab);
          saveTabs();
        } else {
          const empty = state.invoiceTabs.find((t) => t.kind === "new" && !t.dirty);
          if (empty) tab = empty;
          else {
            tab = { id: makeTabId("new"), kind: "new", invoiceId: null, title: "New Invoice", dirty: false, draft: null };
            state.invoiceTabs.push(tab);
            saveTabs();
          }
          history.replaceState(null, "", tabHash(tab));
        }
      }
      state.activeTabId = tab.id;
      await openInvoiceForm(null, "draft", tab);
    } else if (head === "quotes" && parts[1] === "new") {
      const tabId = parts[2];
      let tab = tabId ? state.invoiceTabs.find((t) => t.id === tabId) : null;
      if (!tab) {
        if (tabId) {
          tab = { id: tabId, kind: "quote-new", invoiceId: null, title: "New Quote", dirty: false, draft: null };
          state.invoiceTabs.push(tab);
          saveTabs();
        } else {
          const empty = state.invoiceTabs.find((t) => t.kind === "quote-new" && !t.dirty);
          if (empty) tab = empty;
          else {
            tab = { id: makeTabId("qnew"), kind: "quote-new", invoiceId: null, title: "New Quote", dirty: false, draft: null };
            state.invoiceTabs.push(tab);
            saveTabs();
          }
          history.replaceState(null, "", tabHash(tab));
        }
      }
      state.activeTabId = tab.id;
      await openInvoiceForm(null, "quote", tab);
    } else if (head === "invoices" && parts[1] && parts[2] === "edit") {
      const inv = await api(`/api/invoices/${Number(parts[1])}`);
      const tab = upsertInvoiceTab(inv, "edit");
      await openInvoiceForm(inv, inv.status, tab);
    } else if (head === "invoices" && parts[1]) {
      await openInvoiceDetail(Number(parts[1]));
    } else if (head === "quotes") {
      state.activeTabId = null;
      await openQuotesView();
    } else if (head === "items") {
      state.activeTabId = null;
      await openItemsView();
    } else if (head === "calculator") {
      state.activeTabId = null;
      await openCalculatorView();
    } else if (head === "expenses") {
      state.activeTabId = null;
      await openExpensesView();
    } else if (head === "customers") {
      state.activeTabId = null;
      await openCustomersView();
    } else if (head === "reports") {
      state.activeTabId = null;
      await openReportsView();
    } else if (head === "settings") {
      state.activeTabId = null;
      if (parts[1]) {
        state.settingsTab = parts[1];
        savePrefs({ settingsTab: state.settingsTab });
      }
      await openSettingsView();
    } else if (head === "invoices") {
      state.activeTabId = null;
      await openInvoicesView();
    } else {
      state.activeTabId = null;
      await openHomeView();
    }
    renderInvoiceTabs();
  } catch (e) {
    setHeader("Error", e.message);
    appEl.replaceChildren(el("div", { class: "card card-pad" }, el("div", { class: "form-error" }, icon("alert", "icon"), el("span", { text: e.message }))));
  }
}

window.addEventListener("hashchange", handleRoute);

// ---------- Full-Window Editor ----------

function openModal(title, bodyNodes, footerNodes, wide = false) {
  closeCustomSelect();
  closeItemAutocomplete();
  modalEl.classList.toggle("modal-wide", Boolean(wide));
  modalEl.replaceChildren(
    el("div", { class: "modal-header" },
      el("div", { class: "modal-header-left" },
        el("button", { class: "btn btn-ghost btn-sm", type: "button", onClick: closeModal }, icon("arrowLeft", "icon-sm"), "Back"),
        el("h3", { text: title })
      ),
      el("button", { class: "btn btn-ghost btn-sm", type: "button", onClick: closeModal, "aria-label": "Close" }, "Close (Esc)")
    ),
    el("div", { class: "modal-body" }, el("div", { class: "modal-content" }, bodyNodes)),
    el("div", { class: "modal-footer" }, el("div", { class: "modal-footer-inner" }, footerNodes))
  );
  modalBackdrop.classList.remove("hidden");
}

function closeModal() {
  closeCustomSelect();
  closeItemAutocomplete();
  modalBackdrop.classList.add("hidden");
  modalEl.classList.remove("modal-wide");
  modalEl.replaceChildren();
}

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    closeCustomSelect();
    closeItemAutocomplete();
    document.querySelectorAll(".menu-panel").forEach((p) => p.classList.add("hidden"));
    if (!modalBackdrop.classList.contains("hidden")) closeModal();
    return;
  }
  const tag = (e.target?.tagName || "").toLowerCase();
  if (["input", "textarea", "select"].includes(tag) || e.metaKey || e.ctrlKey || e.altKey || !modalBackdrop.classList.contains("hidden")) return;
  if (e.key.toLowerCase() === "n" && state.route !== "invoice-form") { e.preventDefault(); openNewInvoiceTab(true, "new"); }
  else if (e.key === "[") { e.preventDefault(); toggleSidebarCollapse(); }
  else if (e.key === "/") { const s = document.querySelector(".search-input"); if (s) { e.preventDefault(); s.focus(); } }
  else if (e.key.toLowerCase() === "p" && state.route === "invoice-detail") { e.preventDefault(); window.print(); }
});

// ---------- Data Loading ----------

async function loadCore() {
  const [settings, states, customers, items, dashboard] = await Promise.all([
    api("/api/settings"),
    api("/api/states"),
    api("/api/customers"),
    api("/api/items"),
    api("/api/dashboard"),
  ]);
  state.settings = settings;
  state.states = states;
  state.customers = customers;
  state.items = items;
  state.dashboard = dashboard;
  renderSidebar();
}

async function openHomeView() {
  state.route = "home";
  const month = currentMonthISO();
  const [dashboard, allInvoices, monthReport] = await Promise.all([
    api("/api/dashboard"),
    api("/api/invoices"),
    api(`/api/reports?period=${encodeURIComponent(month)}`),
  ]);
  state.dashboard = dashboard;
  state.allInvoices = allInvoices;
  state.monthReport = monthReport;
  renderSidebar();
  renderHome();
}

async function openInvoicesView() {
  state.route = "invoices";
  const params = new URLSearchParams();
  if (state.invoiceFilter.status !== "all") params.set("status", state.invoiceFilter.status);
  if (state.invoiceFilter.q.trim()) params.set("q", state.invoiceFilter.q.trim());
  if (state.invoiceFilter.customerId) params.set("customer_id", String(state.invoiceFilter.customerId));
  const [dashboard, invoices] = await Promise.all([api("/api/dashboard"), api(`/api/invoices?${params.toString()}`)]);
  state.dashboard = dashboard;
  state.invoices = invoices;
  renderSidebar();
  renderInvoices(false);
}

async function openQuotesView() {
  state.route = "quotes";
  const params = new URLSearchParams({ status: "quote" });
  if (state.invoiceFilter.q.trim()) params.set("q", state.invoiceFilter.q.trim());
  const [dashboard, invoices] = await Promise.all([api("/api/dashboard"), api(`/api/invoices?${params.toString()}`)]);
  state.dashboard = dashboard;
  state.invoices = invoices;
  renderSidebar();
  renderInvoices(true);
}

async function openItemsView() {
  state.route = "items";
  const params = new URLSearchParams();
  if (state.itemQuery.trim()) params.set("q", state.itemQuery.trim());
  state.items = await api(`/api/items?${params.toString()}`);
  renderSidebar();
  renderItems();
}

async function openCalculatorView() {
  state.route = "calculator";
  renderSidebar();
  renderCalculator();
}

async function openExpensesView() {
  state.route = "expenses";
  const params = new URLSearchParams();
  if (state.expensePeriod) params.set("period", state.expensePeriod);
  if (state.expenseQuery.trim()) params.set("q", state.expenseQuery.trim());
  state.expenses = await api(`/api/expenses?${params.toString()}`);
  renderSidebar();
  renderExpenses();
}

async function openCustomersView() {
  state.route = "customers";
  const params = new URLSearchParams();
  if (state.customerQuery.trim()) params.set("q", state.customerQuery.trim());
  state.customers = await api(`/api/customers?${params.toString()}`);
  renderSidebar();
  renderCustomers();
}

async function openReportsView() {
  state.route = "reports";
  const params = new URLSearchParams();
  if (state.reportPeriod) params.set("period", state.reportPeriod);
  state.report = await api(`/api/reports?${params.toString()}`);
  renderSidebar();
  renderReports();
}

async function openSettingsView() {
  state.route = "settings";
  if (state.auth.user?.role !== "admin") {
    setHeader("Settings", "Admin permission required");
    appEl.replaceChildren(el("div", { class: "card card-pad" }, el("p", { class: "sub-cell", style: "margin:0", text: "Only Admin can view and edit Settings." })));
    renderSidebar();
    return;
  }
  const [st, backups, ghStatus] = await Promise.all([
    api("/api/settings"),
    api("/api/backup/list"),
    api("/api/backup/github/status").catch(() => ({ remote: "" })),
  ]);
  state.settings = st;
  renderSidebar();
  renderSettings(backups, ghStatus);
}

async function openInvoiceDetail(id) {
  state.route = "invoice-detail";
  state.activeInvoice = await api(`/api/invoices/${id}`);
  upsertInvoiceTab(state.activeInvoice, "view");
  renderSidebar();
  renderInvoiceTabs();
  renderInvoiceDetail();
}

async function openInvoiceForm(existing = null, defaultStatus = "draft", tab = null) {
  state.route = "invoice-form";
  state.editingInvoice = existing;
  await loadCore();
  renderSidebar();
  renderInvoiceTabs();
  renderInvoiceForm(defaultStatus, tab);
}

function reminderURL(customerName, phone, dueCents, currency = "INR") {
  const st = state.settings || {};
  const lines = [
    `Hello ${customerName || ""},`,
    `This is a gentle payment reminder from ${st.business_name || "Sun Qwin Enterprises"}.`,
    `Pending balance: ${formatMoney(dueCents, currency)}`,
  ];
  if (st.upi_id) lines.push(`UPI ID: ${st.upi_id}`);
  lines.push("Please let us know once paid. Thank you!");
  const digits = String(phone || "").replace(/\D/g, "");
  const waNum = digits.length === 10 ? "91" + digits : digits;
  return waNum ? `https://wa.me/${waNum}?text=${encodeURIComponent(lines.join("\n"))}` : `https://wa.me/?text=${encodeURIComponent(lines.join("\n"))}`;
}

async function openExternalURL(url) {
  try {
    await api("/api/open-external", { method: "POST", body: JSON.stringify({ url }) });
  } catch {
    window.open(url, "_blank", "noopener");
  }
}

function waLink(url, attrs, ...children) {
  return el("a", {
    ...attrs,
    href: url,
    target: "_blank",
    rel: "noopener",
    onClick: (e) => {
      e.preventDefault();
      openExternalURL(url);
    },
  }, ...children);
}

function printModalSheet() {
  document.body.classList.add("printing-modal");
  const cleanup = () => {
    document.body.classList.remove("printing-modal");
    window.removeEventListener("afterprint", cleanup);
  };
  window.addEventListener("afterprint", cleanup);
  window.print();
  setTimeout(cleanup, 1200);
}

function currentFYRange() {
  const now = new Date();
  const yr = now.getMonth() >= 3 ? now.getFullYear() : now.getFullYear() - 1;
  return { from: `${yr}-04-01`, to: `${yr + 1}-03-31` };
}

async function openCustomerLedgerModal(customerId, customerName = "", initialFrom = "", initialTo = "") {
  let from = initialFrom, to = initialTo;
  const st = state.settings || {};
  const bodyHost = el("div", {});

  const renderLedger = async () => {
    setChildren(bodyHost, el("div", { class: "sub-cell", style: "padding:32px;text-align:center", text: "Loading statement…" }));
    try {
      const params = new URLSearchParams();
      if (from) params.set("from", from);
      if (to) params.set("to", to);
      const qs = params.toString();
      const led = await api(`/api/customers/${customerId}/ledger${qs ? "?" + qs : ""}`);
      const c = led.customer;
      const cur = led.currency || st.default_currency || "INR";

      const fromIn = createDatePicker({ value: from, allowClear: true, placeholder: "Start", style: "width:146px;height:34px", onChange: (e) => { from = e.value; renderLedger(); } });
      const toIn = createDatePicker({ value: to, allowClear: true, placeholder: "End", style: "width:146px;height:34px", onChange: (e) => { to = e.value; renderLedger(); } });
      const fy = currentFYRange();
      const periodLabel = from || to ? `${from ? formatDate(from) : "Start"} — ${to ? formatDate(to) : "Today"}` : "All Time";

      const toolbar = el("div", { class: "ledger-toolbar no-print" },
        el("div", { class: "ledger-filters" },
          el("button", { type: "button", class: `btn btn-sm ${!from && !to ? "btn-primary" : ""}`, text: "All Time", onClick: () => { from = ""; to = ""; renderLedger(); } }),
          el("button", { type: "button", class: `btn btn-sm`, text: "This Month", onClick: () => { const m = currentMonthISO(); from = `${m}-01`; to = todayISO(); renderLedger(); } }),
          el("button", { type: "button", class: `btn btn-sm`, text: "This FY", onClick: () => { from = fy.from; to = fy.to; renderLedger(); } }),
          fromIn,
          el("span", { class: "sub-cell", text: "to" }),
          toIn
        ),
        el("div", { class: "actions-group" },
          led.closing_balance_cents > 0 ? waLink(reminderURL(c.name, c.phone, led.closing_balance_cents, cur), { class: "btn btn-sm btn-wa" }, icon("share", "icon-sm"), "WhatsApp Reminder") : null,
          el("button", { type: "button", class: "btn btn-sm btn-primary", onClick: printModalSheet }, icon("printer", "icon-sm"), "Print / PDF Statement")
        )
      );

      const sheet = el("article", { class: "invoice-sheet" },
        el("div", { class: "sheet-accent-bar" }),
        el("div", { class: "sheet-inner" },
          el("div", { class: "sheet-top" },
            el("div", { class: "sheet-brand" },
              st.has_logo
                ? el("img", { class: "sheet-logo-img", src: `/api/settings/asset/logo?v=${state.assetRev}`, alt: st.business_name })
                : el("div", { class: "sheet-monogram", text: monogram(st.business_name) }),
              el("div", { class: "sheet-business" },
                el("h2", { text: st.business_name }),
                el("div", { class: "sheet-contact" },
                  st.business_address ? el("div", { class: "pre-line", text: st.business_address }) : null,
                  [st.business_phone, st.business_email].filter(Boolean).length ? el("div", { text: [st.business_phone, st.business_email].filter(Boolean).join("  ·  ") }) : null
                ),
                st.tax_id ? el("div", { class: "sheet-gstin", text: `GSTIN  ${st.tax_id}` }) : null
              )
            ),
            el("div", { class: "sheet-meta" },
              el("div", { class: "sheet-doc-type", text: "Statement of Account" }),
              el("div", { class: "sheet-inv-num", style: "font-size:17px", text: c.name }),
              c.company ? el("div", { class: "sheet-contact", text: c.company }) : null,
              c.phone ? el("div", { class: "sheet-contact num", text: c.phone }) : null,
              c.tax_id ? el("div", { class: "sheet-gstin", text: `GSTIN  ${c.tax_id}` }) : null,
              el("div", { class: "sheet-contact", style: "margin-top:4px", text: `Period: ${periodLabel}` })
            )
          ),
          el("div", { class: "ledger-summary-grid" },
            el("div", { class: "ledger-sum-item" }, el("span", { class: "sheet-label", style: "margin:0", text: "Opening Balance" }), el("span", { class: "ledger-sum-val", text: formatMoney(led.opening_cents, cur) })),
            el("div", { class: "ledger-sum-item" }, el("span", { class: "sheet-label", style: "margin:0", text: "Total Billed (Dr)" }), el("span", { class: "ledger-sum-val", text: formatMoney(led.total_debit_cents, cur) })),
            el("div", { class: "ledger-sum-item" }, el("span", { class: "sheet-label", style: "margin:0", text: "Received / Credits (Cr)" }), el("span", { class: "ledger-sum-val paid", text: formatMoney(led.total_paid_cents + led.total_credit_cents, cur) })),
            el("div", { class: "ledger-sum-item right" }, el("span", { class: "sheet-label", style: "margin:0", text: "Closing Balance Due" }), el("span", { class: `ledger-sum-val ${led.closing_balance_cents > 0 ? "due" : "paid"}`, text: formatMoney(led.closing_balance_cents, cur) }))
          ),
          el("div", { class: "sheet-table" }, el("table", {},
            el("thead", {}, el("tr", {},
              el("th", { style: "width:96px", text: "Date" }),
              el("th", { style: "width:130px", text: "Ref #" }),
              el("th", { text: "Particulars" }),
              el("th", { style: "width:105px", class: "right", text: "Debit" }),
              el("th", { style: "width:105px", class: "right", text: "Credit" }),
              el("th", { style: "width:115px", class: "right", text: "Balance" })
            )),
            el("tbody", {},
              led.opening_cents !== 0 ? el("tr", {},
                el("td", { class: "sheet-muted", text: from ? formatDate(from) : "—" }),
                el("td", { class: "sheet-muted", text: "OPENING" }),
                el("td", { class: "sheet-item-desc", text: "Opening Balance b/f" }),
                el("td", { class: "right num sheet-muted", text: led.opening_cents > 0 ? formatMoney(led.opening_cents, cur) : "—" }),
                el("td", { class: "right num sheet-muted", text: led.opening_cents < 0 ? formatMoney(-led.opening_cents, cur) : "—" }),
                el("td", { class: "right num sheet-line-amt", text: formatMoney(led.opening_cents, cur) })
              ) : null,
              !led.entries.length ? el("tr", {}, el("td", { colspan: 6, class: "center sheet-muted", style: "padding:22px", text: "No transactions in this period." }))
                : led.entries.map((e) => el("tr", {},
                    el("td", { class: "num sheet-muted", text: formatDate(e.date) }),
                    el("td", { class: "num", style: "font-weight:600", text: e.ref }),
                    el("td", { class: "sheet-item-desc", text: e.description }),
                    el("td", { class: "right num", text: e.debit_cents > 0 ? formatMoney(e.debit_cents, cur) : "—" }),
                    el("td", { class: "right num", style: e.credit_cents > 0 ? "color:#047857;font-weight:600" : "color:#78716c", text: e.credit_cents > 0 ? formatMoney(e.credit_cents, cur) : "—" }),
                    el("td", { class: "right num sheet-line-amt", text: formatMoney(e.balance_cents, cur) })
                  ))
            )
          )),
          el("div", { class: "sheet-sign-row" },
            el("div", { class: "sheet-footer-note" },
              st.upi_id && led.closing_balance_cents > 0 ? el("div", { text: `Pay balance via UPI: ${st.upi_id}` }) : null,
              el("div", { text: `Generated on ${formatDate(todayISO())} · ${st.business_name}` })
            ),
            el("div", { class: "sheet-sign" },
              st.has_signature ? el("img", { class: "sheet-sig-img", src: `/api/settings/asset/signature?v=${state.assetRev}`, alt: "Signature" }) : el("div", { class: "sheet-sign-line" }),
              el("div", { class: "sheet-sign-label", text: `For ${st.business_name}` }),
              el("div", { class: "sheet-sign-sub", text: "Authorised Signatory" })
            )
          )
        )
      );

      setChildren(bodyHost, toolbar, sheet);
    } catch (e) {
      setChildren(bodyHost, el("div", { class: "form-error" }, icon("alert", "icon"), el("span", { text: e.message })));
    }
  };

  openModal(
    `Party Ledger — ${customerName || "Customer"}`,
    bodyHost,
    [el("button", { class: "btn", type: "button", text: "Close", onClick: closeModal })],
    true
  );
  await renderLedger();
}

function openPaymentReceiptModal(inv, payment) {
  const st = state.settings || {};
  const cust = inv.customer || {};
  const cur = inv.currency || st.default_currency || "INR";
  const receiptNo = `RCPT-${String(payment.id).padStart(4, "0")}`;

  const sheet = el("article", { class: "invoice-sheet" },
    el("div", { class: "sheet-accent-bar" }),
    el("div", { class: "sheet-inner" },
      el("div", { class: "sheet-top" },
        el("div", { class: "sheet-brand" },
          st.has_logo
            ? el("img", { class: "sheet-logo-img", src: assetURL(`/api/settings/asset/logo?v=${state.assetRev}`), alt: st.business_name })
            : el("div", { class: "sheet-monogram", text: monogram(st.business_name) }),
          el("div", { class: "sheet-business" },
            el("h2", { text: st.business_name }),
            el("div", { class: "sheet-contact" },
              st.business_address ? el("div", { class: "pre-line", text: st.business_address }) : null,
              [st.business_phone, st.business_email].filter(Boolean).length ? el("div", { text: [st.business_phone, st.business_email].filter(Boolean).join("  ·  ") }) : null
            ),
            st.tax_id ? el("div", { class: "sheet-gstin", text: `GSTIN  ${st.tax_id}` }) : null
          )
        ),
        el("div", { class: "sheet-meta" },
          el("div", { class: "sheet-doc-type" }, "Payment Receipt", el("span", { class: "sheet-status is-paid", text: "RECEIVED" })),
          el("div", { class: "sheet-inv-num num", text: receiptNo }),
          el("div", { class: "sheet-contact", text: `Date: ${formatDate(payment.paid_at)}` })
        )
      ),
      el("div", { class: "receipt-amount-band" },
        el("div", {},
          el("div", { class: "sheet-label", style: "margin-bottom:3px", text: "Amount Received" }),
          el("div", { class: "sheet-words-val", text: amountInWords(payment.amount_cents, cur) })
        ),
        el("div", { class: "receipt-amount-val num", text: formatMoney(payment.amount_cents, cur) })
      ),
      el("div", { class: "receipt-grid" },
        el("span", { class: "rg-k", text: "Received From" }), el("span", { class: "rg-v", text: [cust.name || inv.customer_name, cust.company].filter(Boolean).join(" · ") }),
        el("span", { class: "rg-k", text: "Against Invoice" }), el("span", { class: "rg-v num", text: `${inv.invoice_number} (Total ${formatMoney(inv.total_cents, cur)})` }),
        el("span", { class: "rg-k", text: "Payment Date" }), el("span", { class: "rg-v", text: formatDate(payment.paid_at) }),
        el("span", { class: "rg-k", text: "Payment Mode" }), el("span", { class: "rg-v", text: methodLabel(payment.method) }),
        payment.reference ? [el("span", { class: "rg-k", text: "Reference / UTR" }), el("span", { class: "rg-v num", text: payment.reference })] : null,
        payment.note ? [el("span", { class: "rg-k", text: "Note" }), el("span", { class: "rg-v", text: payment.note })] : null,
        el("span", { class: "rg-k", text: "Invoice Balance" }), el("span", { class: "rg-v num", style: inv.balance_due_cents === 0 ? "color:#047857" : "color:#c2410c", text: inv.balance_due_cents === 0 ? "Settled in full (₹0.00)" : formatMoney(inv.balance_due_cents, cur) })
      ),
      el("div", { class: "sheet-sign-row" },
        el("div", { class: "sheet-footer-note" },
          el("div", { text: `Thank you for your payment to ${st.business_name}.` }),
          el("div", { text: "This is a computer-generated payment receipt." })
        ),
        el("div", { class: "sheet-sign" },
          st.has_signature ? el("img", { class: "sheet-sig-img", src: assetURL(`/api/settings/asset/signature?v=${state.assetRev}`), alt: "Signature" }) : el("div", { class: "sheet-sign-line" }),
          el("div", { class: "sheet-sign-label", text: `For ${st.business_name}` }),
          el("div", { class: "sheet-sign-sub", text: "Authorised Signatory" })
        )
      )
    )
  );

  openModal(`Payment Receipt — ${receiptNo}`, sheet, [
    el("button", { class: "btn", type: "button", text: "Close", onClick: closeModal }),
    el("button", { class: "btn btn-primary", type: "button", onClick: printModalSheet }, icon("printer", "icon-sm"), "Print / PDF Receipt"),
  ]);
}

// ---------- Home Dashboard ----------

function renderHome() {
  const st = state.settings;
  const d = state.dashboard;
  const rep = state.monthReport;
  const cur = d.default_currency || "INR";
  const today = todayISO();
  const curMonth = currentMonthISO();

  const nonQuote = (state.allInvoices || []).filter((inv) => inv.status !== "quote" && inv.status !== "void");
  const curBills = nonQuote.filter((inv) => inv.currency === cur);
  const todayBills = curBills.filter((inv) => inv.issue_date === today);
  const todaySales = todayBills.reduce((s, inv) => s + (inv.total_cents || 0), 0);
  const thisMonthBills = curBills.filter((inv) => String(inv.issue_date || "").slice(0, 7) === curMonth);
  const thisMonthSales = thisMonthBills.reduce((s, inv) => s + (inv.total_cents || 0), 0);
  const thisMonthGST = thisMonthBills.reduce((s, inv) => s + (inv.tax_cents || 0), 0);
  const otherCurCount = nonQuote.length - curBills.length;

  const todayPretty = new Date().toLocaleDateString("en-IN", { weekday: "long", day: "numeric", month: "long", year: "numeric" });
  const dirtyCount = state.invoiceTabs.filter((t) => t.dirty).length;

  setHeader(
    "Home",
    `${st?.business_name || "Sun Qwin Enterprises"} · ${todayPretty}`,
    dirtyCount > 0
      ? el("button", { class: "btn", type: "button", onClick: () => { const t = state.invoiceTabs.find((x) => x.dirty); if (t) navigate(tabHash(t)); } }, icon("clock", "icon-sm"), `${dirtyCount} Open Draft${dirtyCount === 1 ? "" : "s"}`)
      : null
  );

  // Low stock alert (only when items actually need attention)
  const lowStockBanner = d.low_stock_count > 0
    ? el("div", { class: "warn-banner" },
        el("span", { text: `${d.low_stock_count} item${d.low_stock_count === 1 ? "" : "s"} running low on stock.` }),
        el("button", { type: "button", class: "btn btn-sm", text: "Check Stock", onClick: () => navigate("#/items") })
      )
    : null;

  const kpis = el("section", { class: "kpi-grid" },
    el("button", { class: "kpi-card", type: "button", onClick: () => { state.invoiceFilter = { status: "all", q: "", customerId: 0, customerName: "" }; savePrefs({ invoiceStatus: "all", invoiceQuery: "", invoiceCustomerId: 0, invoiceCustomerName: "" }); navigate("#/invoices"); } },
      el("div", { class: "kpi-top" }, el("span", { class: "kpi-label", text: "Today's Sales" }), el("span", { class: "kpi-icon accent" }, icon("invoices", "icon"))),
      el("div", { class: "kpi-value num", text: formatMoney(todaySales, cur) }),
      el("div", { class: "kpi-meta", text: `${todayBills.length} bill${todayBills.length === 1 ? "" : "s"} today` })
    ),
    el("button", { class: "kpi-card", type: "button", onClick: () => navigate("#/reports") },
      el("div", { class: "kpi-top" }, el("span", { class: "kpi-label", text: "This Month" }), el("span", { class: "kpi-icon slate" }, icon("reports", "icon"))),
      el("div", { class: "kpi-value num", text: formatMoney(thisMonthSales, cur) }),
      el("div", { class: "kpi-meta", text: `${thisMonthBills.length} bill${thisMonthBills.length === 1 ? "" : "s"} · GST ${formatMoney(thisMonthGST, cur)}` })
    ),
    el("button", { class: "kpi-card", type: "button", onClick: () => { state.invoiceFilter = { status: "paid", q: "", customerId: 0, customerName: "" }; savePrefs({ invoiceStatus: "paid", invoiceQuery: "", invoiceCustomerId: 0, invoiceCustomerName: "" }); navigate("#/invoices"); } },
      el("div", { class: "kpi-top" }, el("span", { class: "kpi-label", text: "Collected" }), el("span", { class: "kpi-icon green" }, icon("check", "icon"))),
      el("div", { class: "kpi-value paid num", text: formatMoney(d.paid_cents, cur) }),
      el("div", { class: "kpi-meta", text: `${d.paid_count} paid bill${d.paid_count === 1 ? "" : "s"}` })
    ),
    el("button", { class: "kpi-card", type: "button", onClick: () => { state.invoiceFilter = { status: d.overdue_count > 0 ? "overdue" : "sent", q: "", customerId: 0, customerName: "" }; savePrefs({ invoiceStatus: state.invoiceFilter.status, invoiceQuery: "", invoiceCustomerId: 0, invoiceCustomerName: "" }); navigate("#/invoices"); } },
      el("div", { class: "kpi-top" }, el("span", { class: "kpi-label", text: "Pending Dues" }), el("span", { class: `kpi-icon ${d.overdue_count > 0 ? "red" : "accent"}` }, icon(d.overdue_count > 0 ? "alert" : "clock", "icon"))),
      el("div", { class: `kpi-value num ${d.overdue_cents > 0 ? "overdue" : ""}`, text: formatMoney(d.outstanding_cents, cur) }),
      el("div", { class: "kpi-meta", text: d.overdue_count > 0 ? `${d.overdue_count} overdue · ${formatMoney(d.overdue_cents, cur)}` : `${d.sent_count} awaiting payment` })
    )
  );

  // Recent Sales / Previous Invoices
  const recent = (state.allInvoices || []).filter((inv) => inv.status !== "quote").slice(0, 8);
  const recentCard = el("section", { class: "card" },
    el("div", { class: "card-head" },
      el("h3", { text: "Recent Sales" }),
      el("button", { class: "btn btn-sm btn-ghost", type: "button", onClick: () => navigate("#/invoices") }, "View all →")
    ),
    !recent.length
      ? el("div", { class: "empty-state", style: "padding:40px 20px" },
          el("div", { class: "empty-icon" }, icon("invoices", "icon-lg")),
          el("h3", { text: "No sales yet" }),
          el("p", { text: "Create your first GST invoice to see sales history here." }),
          el("button", { class: "btn btn-primary", type: "button", onClick: () => openNewInvoiceTab(false, "new") }, icon("plus", "icon-sm"), "Create First Invoice")
        )
      : el("div", { class: "table-wrap" }, el("table", {},
          el("thead", {}, el("tr", {},
            el("th", { text: "Invoice" }),
            el("th", { text: "Customer" }),
            el("th", { text: "Status" }),
            el("th", { class: "right", text: "Total" }),
            el("th", { class: "right", text: "Balance" })
          )),
          el("tbody", {}, recent.map((inv) => el("tr", { class: "clickable", onClick: () => navigate(`#/invoices/${inv.id}`) },
            el("td", {}, el("div", { class: "inv-num-link num", text: inv.invoice_number }), el("div", { class: "sub-cell", text: formatDate(inv.issue_date) })),
            el("td", {}, el("div", { class: "primary-cell", text: inv.customer_name }), inv.customer_company ? el("div", { class: "sub-cell", text: inv.customer_company }) : null),
            el("td", {}, statusBadge(inv)),
            el("td", { class: "right num primary-cell", text: formatMoney(inv.total_cents, inv.currency) }),
            el("td", { class: "right num", style: inv.balance_due_cents > 0 && inv.status !== "void" ? "font-weight:650" : "color:var(--text-muted)", text: inv.status === "void" ? "—" : formatMoney(inv.balance_due_cents, inv.currency) })
          )))
        ))
  );

  // Last 6 Months Sales Chart
  const months = [];
  const now = new Date();
  for (let i = 5; i >= 0; i--) {
    const dt = new Date(now.getFullYear(), now.getMonth() - i, 1);
    const key = `${dt.getFullYear()}-${String(dt.getMonth() + 1).padStart(2, "0")}`;
    const label = dt.toLocaleDateString("en-IN", { month: "short" });
    months.push({ key, label, total: 0, count: 0 });
  }
  const monthMap = new Map(months.map((m) => [m.key, m]));
  for (const inv of curBills) {
    const key = String(inv.issue_date || "").slice(0, 7);
    const slot = monthMap.get(key);
    if (slot) { slot.total += inv.total_cents || 0; slot.count += 1; }
  }
  const maxMonth = Math.max(1, ...months.map((m) => m.total));
  const compactAmount = (cents) => {
    const v = cents / 100;
    if (v === 0) return "0";
    if (v >= 100000) return `${(v / 100000).toFixed(1)}L`;
    if (v >= 1000) return `${(v / 1000).toFixed(v >= 10000 ? 0 : 1)}k`;
    return String(Math.round(v));
  };

  const chartCard = el("section", { class: "card" },
    el("div", { class: "card-head" },
      el("h3", { text: "Last 6 Months" }),
      el("span", { class: "sub-cell", text: otherCurCount > 0 ? `${curBills.length} ${cur} · ${otherCurCount} other` : `${curBills.length} total bills` })
    ),
    el("div", { class: "home-chart-wrap" },
      el("div", { class: "home-chart-bars" }, months.map((m) => {
        const pct = m.total > 0 ? Math.max(6, Math.round((m.total / maxMonth) * 100)) : 0;
        return el("div", { class: `home-bar-col ${m.key === curMonth ? "current" : ""}`, title: `${m.label}: ${formatMoney(m.total, cur)} (${m.count} bill${m.count === 1 ? "" : "s"})` },
          el("div", { class: "home-bar-val", text: compactAmount(m.total) }),
          el("div", { class: "home-bar-track" }, el("div", { class: "home-bar-fill", style: `height:${pct}%` })),
          el("div", { class: "home-bar-label", text: m.label })
        );
      }))
    )
  );

  // Side summary: Pending customer dues (if any) or Top selling items
  const aging = rep?.customer_aging || [];
  const topItems = rep?.top_items || [];
  const sideCard = aging.length > 0
    ? el("section", { class: "card" },
        el("div", { class: "card-head" }, el("h3", { text: "Pending Customer Dues" }), el("span", { class: "sub-cell", text: `${aging.length} due` })),
        el("div", { class: "home-mini-list" }, aging.slice(0, 5).map((a) => el("div", { class: "home-mini-row-flex" },
          el("button", {
            type: "button",
            class: "home-mini-link",
            onClick: () => openCustomerLedgerModal(a.customer_id, a.customer_name),
          },
            el("div", { class: "primary-cell", text: a.customer_name }),
            el("div", { class: "sub-cell", text: `${a.invoice_count} bill${a.invoice_count === 1 ? "" : "s"} · View ledger` })
          ),
          el("div", { class: "num primary-cell", style: a.overdue_cents > 0 ? "color:var(--danger)" : "", text: formatMoney(a.due_cents, cur) }),
          waLink(reminderURL(a.customer_name, a.phone, a.due_cents, cur), {
            class: "btn btn-sm btn-wa",
            title: "Send WhatsApp payment reminder",
          }, icon("share", "icon-sm"))
        )))
      )
    : el("section", { class: "card" },
        el("div", { class: "card-head" }, el("h3", { text: "Top Items This Month" }), el("span", { class: "sub-cell", text: `${d.item_count} saved` })),
        !topItems.length
          ? el("div", { class: "sub-cell", style: "padding:18px", text: "All invoices are settled." })
          : el("div", { class: "home-mini-list" }, topItems.slice(0, 5).map((t) => el("div", { class: "home-mini-row" },
              el("div", {}, el("div", { class: "primary-cell", text: t.description }), el("div", { class: "sub-cell num", text: `Qty: ${t.quantity}` })),
              el("div", { class: "num primary-cell", text: formatMoney(t.revenue_cents, cur) })
            )))
      );

  // Full Monthly Calendar Card
  const billsByDate = new Map();
  for (const inv of curBills) {
    const k = String(inv.issue_date || "").slice(0, 10);
    if (!k) continue;
    if (!billsByDate.has(k)) billsByDate.set(k, []);
    billsByDate.get(k).push(inv);
  }
  let calYear = Number(today.slice(0, 4));
  let calMonth = Number(today.slice(5, 7));
  let calSelected = today;
  const calTitleEl = el("h3");
  const calGridEl = el("div", { class: "cal-grid" });
  const calSummaryEl = el("div", { class: "home-cal-summary" });
  const calBillsEl = el("div", { class: "home-cal-bills" });

  const renderHomeCalendar = () => {
    calTitleEl.textContent = new Date(calYear, calMonth - 1, 1).toLocaleDateString("en-US", { month: "long", year: "numeric" });
    const firstDow = new Date(calYear, calMonth - 1, 1).getDay();
    const daysInMonth = new Date(calYear, calMonth, 0).getDate();
    const prevDays = new Date(calYear, calMonth - 1, 0).getDate();
    const cells = [];

    const makeCell = (y, m, d, isOut) => {
      const iso = `${y}-${String(m).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
      const hasBills = billsByDate.has(iso);
      const cls = `cal-day${isOut ? " is-out" : ""}${iso === today ? " is-today" : ""}${iso === calSelected ? " is-selected" : ""}`;
      return el("button", {
        type: "button",
        class: cls,
        onClick: () => {
          calSelected = iso;
          if (isOut) { calYear = y; calMonth = m; }
          renderHomeCalendar();
        },
      }, String(d), hasBills ? el("span", { class: "home-cal-dot" }) : null);
    };

    for (let i = firstDow - 1; i >= 0; i--) {
      const m = calMonth === 1 ? 12 : calMonth - 1;
      const y = calMonth === 1 ? calYear - 1 : calYear;
      cells.push(makeCell(y, m, prevDays - i, true));
    }
    for (let d = 1; d <= daysInMonth; d++) cells.push(makeCell(calYear, calMonth, d, false));
    const rem = (7 - (cells.length % 7)) % 7;
    for (let d = 1; d <= rem; d++) {
      const m = calMonth === 12 ? 1 : calMonth + 1;
      const y = calMonth === 12 ? calYear + 1 : calYear;
      cells.push(makeCell(y, m, d, true));
    }
    calGridEl.replaceChildren(...cells);

    const dayList = billsByDate.get(calSelected) || [];
    const dayTotal = dayList.reduce((s, inv) => s + (inv.total_cents || 0), 0);
    calSummaryEl.replaceChildren(
      el("span", { text: `${formatDate(calSelected)} · ${dayList.length} bill${dayList.length === 1 ? "" : "s"}` }),
      el("span", { class: "num primary-cell", text: dayList.length ? formatMoney(dayTotal, cur) : "—" })
    );
    calBillsEl.replaceChildren(...dayList.slice(0, 3).map((inv) =>
      el("button", {
        type: "button",
        class: "home-cal-bill",
        onClick: () => navigate(`#/invoices/${inv.id}`),
      },
        el("span", { class: "num", text: `${inv.invoice_number} · ${inv.customer_name}` }),
        el("span", { class: "num primary-cell", text: formatMoney(inv.total_cents, inv.currency) })
      )
    ));
    calBillsEl.style.display = dayList.length ? "flex" : "none";
  };

  const shiftHomeCal = (delta) => {
    calMonth += delta;
    if (calMonth < 1) { calMonth = 12; calYear--; }
    if (calMonth > 12) { calMonth = 1; calYear++; }
    renderHomeCalendar();
  };

  const calendarCard = el("section", { class: "card" },
    el("div", { class: "card-head" },
      calTitleEl,
      el("div", { class: "actions-group" },
        el("button", { type: "button", class: "cal-nav", title: "Previous month", onClick: () => shiftHomeCal(-1) }, icon("chevronLeft", "icon-sm")),
        el("button", { type: "button", class: "btn btn-sm btn-ghost", text: "Today", onClick: () => { calYear = Number(today.slice(0, 4)); calMonth = Number(today.slice(5, 7)); calSelected = today; renderHomeCalendar(); } }),
        el("button", { type: "button", class: "cal-nav", title: "Next month", onClick: () => shiftHomeCal(1) }, icon("chevronRight", "icon-sm"))
      )
    ),
    el("div", { class: "home-cal-body" },
      el("div", { class: "cal-weekdays" }, ["Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"].map((w) => el("span", { text: w }))),
      calGridEl,
      calSummaryEl,
      calBillsEl
    )
  );
  renderHomeCalendar();

  setChildren(appEl,
    lowStockBanner,
    kpis,
    el("div", { class: "home-grid" },
      el("div", { class: "home-main-stack" }, recentCard, sideCard),
      el("div", { class: "home-side-stack" }, calendarCard, chartCard)
    )
  );
}

// ---------- Invoices & Quotes View ----------

function renderInvoices(isQuotes = false) {
  const d = state.dashboard;
  const cur = d.default_currency;

  const setFilter = (status) => {
    state.invoiceFilter.status = status;
    savePrefs({ invoiceStatus: status });
    openInvoicesView().catch((e) => toast(e.message, "error"));
  };

  const exportParams = new URLSearchParams();
  if (state.invoiceFilter.status !== "all") exportParams.set("status", state.invoiceFilter.status);
  if (state.invoiceFilter.q.trim()) exportParams.set("q", state.invoiceFilter.q.trim());
  if (state.invoiceFilter.customerId) exportParams.set("customer_id", String(state.invoiceFilter.customerId));
  const exportHref = `/api/invoices/export.xlsx${exportParams.toString() ? "?" + exportParams.toString() : ""}`;

  setHeader(
    isQuotes ? "Quotes & Estimates" : "Invoices",
    isQuotes ? "Share estimates first, then convert to Tax Invoice in 1 click" : `${d.total_invoices} bills · ${formatMoney(d.outstanding_cents, cur)} pending`,
    isQuotes
      ? el("button", { class: "btn btn-primary", onClick: () => openNewInvoiceTab(false, "quote-new") }, icon("plus", "icon-sm"), "New Quote")
      : [
          el("a", { class: "btn", href: exportHref, download: `invoices-${todayISO()}.xlsx`, title: "Export invoices list to Excel" }, icon("download", "icon-sm"), "Export Excel"),
          el("button", { class: "btn", onClick: () => openNewInvoiceTab(false, "quote-new") }, icon("quotes", "icon-sm"), "New Quote"),
          el("button", { class: "btn btn-primary", onClick: () => openNewInvoiceTab(false, "new") }, icon("plus", "icon-sm"), "New Invoice"),
        ]
  );

  const tabs = isQuotes ? null : [["all", "All"], ["draft", "Draft"], ["sent", "Sent"], ["paid", "Paid"], ["overdue", "Overdue"], ["void", "Void"]].map(([k, lbl]) =>
    el("button", { class: `tab-btn ${state.invoiceFilter.status === k ? "active" : ""}`, text: lbl, onClick: () => setFilter(k) })
  );

  let searchTimer = null;
  const searchInput = el("input", {
    class: "input search-input", type: "search", placeholder: isQuotes ? "Search quote # or customer…" : "Search invoice # or customer…", value: state.invoiceFilter.q,
    onInput: (e) => {
      state.invoiceFilter.q = e.target.value;
      savePrefs({ invoiceQuery: state.invoiceFilter.q });
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => { (isQuotes ? openQuotesView() : openInvoicesView()).catch((err) => toast(err.message, "error")); }, 220);
    },
  });

  const customerChip = (!isQuotes && state.invoiceFilter.customerId)
    ? el("span", { class: "chip" }, `Customer: ${state.invoiceFilter.customerName}`,
        el("button", { text: "×", onClick: () => {
          state.invoiceFilter.customerId = 0; state.invoiceFilter.customerName = "";
          savePrefs({ invoiceCustomerId: 0, invoiceCustomerName: "" });
          openInvoicesView().catch((err) => toast(err.message, "error"));
        }}))
    : null;

  let body;
  if (!state.invoices.length) {
    body = el("div", { class: "empty-state" },
      el("div", { class: "empty-icon" }, icon(isQuotes ? "quotes" : "invoices", "icon-lg")),
      el("h3", { text: isQuotes ? "No quotes yet" : "No invoices found" }),
      el("p", { text: isQuotes ? "Create an estimate to share on WhatsApp or PDF, then convert it into an invoice when approved." : "Try clearing filters or create a new GST invoice." }),
      el("button", { class: "btn btn-primary", onClick: () => navigate(isQuotes ? "#/quotes/new" : "#/invoices/new") }, icon("plus", "icon-sm"), isQuotes ? "New Quote" : "New Invoice")
    );
  } else {
    body = el("div", { class: "table-wrap" }, el("table", {},
      el("thead", {}, el("tr", {},
        el("th", { text: isQuotes ? "Quote" : "Invoice" }),
        el("th", { text: "Customer" }),
        el("th", { text: isQuotes ? "Valid Until" : "Due" }),
        el("th", { text: "Status" }),
        el("th", { class: "right", text: "Total" }),
        isQuotes ? null : el("th", { class: "right", text: "Balance" })
      )),
      el("tbody", {}, state.invoices.map((inv) => {
        let dueHint = null;
        if (!isQuotes && inv.status === "sent" && inv.balance_due_cents > 0) {
          const delta = daysFromToday(inv.due_date);
          if (delta !== null && delta < 0) dueHint = el("div", { class: "due-hint overdue", text: `${Math.abs(delta)}d overdue` });
          else if (delta === 0) dueHint = el("div", { class: "due-hint soon", text: "Due today" });
          else if (delta !== null && delta <= 7) dueHint = el("div", { class: "due-hint soon", text: `Due in ${delta}d` });
        }
        return el("tr", { class: "clickable", onClick: () => navigate(`#/invoices/${inv.id}`) },
          el("td", {}, el("div", { class: "inv-num-link num", text: inv.invoice_number }), el("div", { class: "sub-cell", text: formatDate(inv.issue_date) })),
          el("td", {}, el("div", { class: "primary-cell", text: inv.customer_name }), inv.customer_company ? el("div", { class: "sub-cell", text: inv.customer_company }) : null),
          el("td", {}, el("div", { text: formatDate(inv.due_date) }), dueHint),
          el("td", {}, statusBadge(inv)),
          el("td", { class: "right" },
            el("div", { class: "num primary-cell", text: formatMoney(inv.total_cents, inv.currency) }),
            inv.tax_cents > 0 ? el("div", { class: "sub-cell num", text: `incl. ${formatMoney(inv.tax_cents, inv.currency)} GST` }) : null
          ),
          isQuotes ? null : el("td", { class: "right num", style: inv.balance_due_cents > 0 && inv.status !== "void" ? "font-weight:650" : "color:var(--text-muted)", text: inv.status === "void" ? "—" : formatMoney(inv.balance_due_cents, inv.currency) })
        );
      }))
    ));
  }

  setChildren(appEl,
    el("section", { class: "card" },
      el("div", { class: "toolbar" },
        el("div", { class: "filter-tabs" }, tabs, customerChip, isQuotes ? el("span", { class: "sub-cell", text: `${state.invoices.length} quote${state.invoices.length === 1 ? "" : "s"}` }) : null),
        el("div", { class: "search-box" }, icon("search", "icon"), searchInput)
      ),
      body
    )
  );
}

// ---------- Business Tools Hub (GST · Margin & Profit · Discount & EMI) ----------

function renderCalculator(activeTool = null) {
  const cur = state.settings?.default_currency || "INR";
  const tool = activeTool || state.activeTool || "gst";
  state.activeTool = tool;
  setHeader("Business Tools", "Everyday GST, pricing margin, discount, and EMI calculators");

  const toolTabBar = el("div", { class: "tool-tabs" },
    [
      ["gst", "GST Calculator"],
      ["margin", "Margin & Profit"],
      ["discount", "Discount & EMI"],
    ].map(([k, lbl]) => el("button", {
      type: "button",
      class: `tab-btn ${tool === k ? "active" : ""}`,
      text: lbl,
      onClick: () => renderCalculator(k),
    }))
  );

  let panel;
  if (tool === "margin") {
    let costMode = "inclusive", sellMode = "inclusive";
    const costIn = el("input", { class: "input num", placeholder: "0.00", value: "800.00" });
    const sellIn = el("input", { class: "input num", placeholder: "0.00", value: "1000.00" });
    const gstIn = el("input", { class: "input num", value: bpsToInput(state.settings?.default_tax_rate_bps ?? 1800) });
    const qtyIn = el("input", { class: "input num", type: "number", min: "1", step: "1", value: "1" });
    const costEx = el("button", { type: "button", class: "seg-btn", text: "Excl. GST", onClick: () => { costMode = "exclusive"; sync(); calcMargin(); } });
    const costInBtn = el("button", { type: "button", class: "seg-btn", text: "Incl. GST", onClick: () => { costMode = "inclusive"; sync(); calcMargin(); } });
    const sellEx = el("button", { type: "button", class: "seg-btn", text: "Excl. GST", onClick: () => { sellMode = "exclusive"; sync(); calcMargin(); } });
    const sellInBtn = el("button", { type: "button", class: "seg-btn", text: "Incl. GST", onClick: () => { sellMode = "inclusive"; sync(); calcMargin(); } });
    const oProfit = el("div", { class: "val num" }), oMargin = el("div", { class: "val num" }), oMarkup = el("div", { class: "val num" });
    const oITC = el("div", { class: "val num", style: "font-size:19px" }), oOut = el("div", { class: "val num", style: "font-size:19px" }), oNetGST = el("div", { class: "val num", style: "font-size:19px" });
    const noteEl = el("div", { class: "calc-formula" });

    const sync = () => {
      costEx.classList.toggle("active", costMode === "exclusive");
      costInBtn.classList.toggle("active", costMode === "inclusive");
      sellEx.classList.toggle("active", sellMode === "exclusive");
      sellInBtn.classList.toggle("active", sellMode === "inclusive");
    };
    const calcMargin = () => {
      try {
        const bps = parsePercentToBPS(gstIn.value);
        const qty = Math.max(1, Number(qtyIn.value) || 1);
        const cBr = computeGSTBreakdown(parseMoneyToCents(costIn.value), bps, costMode);
        const sBr = computeGSTBreakdown(parseMoneyToCents(sellIn.value), bps, sellMode);
        const costTotal = Math.round(cBr.base * qty);
        const sellTotal = Math.round(sBr.base * qty);
        const itc = Math.round(cBr.tax * qty);
        const outGst = Math.round(sBr.tax * qty);
        const netGst = outGst - itc;
        const profit = sellTotal - costTotal;
        const marginPct = sellTotal > 0 ? (profit / sellTotal) * 100 : 0;
        const markupPct = costTotal > 0 ? (profit / costTotal) * 100 : 0;

        oProfit.textContent = formatMoney(profit, cur);
        oProfit.style.color = profit >= 0 ? "var(--success)" : "var(--danger)";
        oMargin.textContent = `${marginPct.toFixed(1)}%`;
        oMarkup.textContent = `${markupPct.toFixed(1)}%`;
        oITC.textContent = formatMoney(itc, cur);
        oOut.textContent = formatMoney(outGst, cur);
        oNetGST.textContent = formatMoney(Math.max(0, netGst), cur);
        noteEl.textContent = `Qty ${qty}  ·  Cost (excl. GST): ${formatMoney(costTotal, cur)}  ·  Sale (excl. GST): ${formatMoney(sellTotal, cur)}  ·  GST Payable to Govt: ${formatMoney(netGst, cur)}`;
      } catch {
        oProfit.textContent = oMargin.textContent = oMarkup.textContent = "—";
        oITC.textContent = oOut.textContent = oNetGST.textContent = "—";
        noteEl.textContent = "Enter valid purchase price, selling price, and GST %.";
      }
    };
    [costIn, sellIn, gstIn, qtyIn].forEach((inp) => inp.addEventListener("input", calcMargin));
    sync(); calcMargin();

    panel = el("section", { class: "card card-pad", style: "max-width:960px" },
      el("div", { class: "form-grid" },
        el("div", { class: "field" }, el("label", { text: `Purchase / Cost Price (${cur})` }), costIn, el("div", { class: "seg-group", style: "margin-top:6px;width:fit-content" }, costEx, costInBtn)),
        el("div", { class: "field" }, el("label", { text: `Selling Price (${cur})` }), sellIn, el("div", { class: "seg-group", style: "margin-top:6px;width:fit-content" }, sellEx, sellInBtn)),
        el("div", { class: "field" }, el("label", { text: "GST Rate (%)" }), gstIn),
        el("div", { class: "field" }, el("label", { text: "Quantity" }), qtyIn)
      ),
      el("div", { class: "calc-grid-3" },
        el("div", { class: "calc-tile highlight" }, el("div", { class: "label", text: "Net Profit (Excl. GST)" }), oProfit),
        el("div", { class: "calc-tile" }, el("div", { class: "label", text: "Profit Margin %" }), oMargin),
        el("div", { class: "calc-tile" }, el("div", { class: "label", text: "Markup on Cost %" }), oMarkup),
        el("div", { class: "calc-tile" }, el("div", { class: "label", text: "Input GST Credit (ITC)" }), oITC),
        el("div", { class: "calc-tile" }, el("div", { class: "label", text: "Output GST Collected" }), oOut),
        el("div", { class: "calc-tile" }, el("div", { class: "label", text: "Net GST Payable" }), oNetGST)
      ),
      noteEl
    );
  } else if (tool === "discount") {
    // Trade Discount Calculator
    const dPrice = el("input", { class: "input num", value: "1000.00" });
    const d1 = el("input", { class: "input num", value: "10" });
    const d2 = el("input", { class: "input num", value: "5" });
    const dQty = el("input", { class: "input num", type: "number", min: "1", value: "1" });
    const dOutFinal = el("div", { class: "val num" }), dOutSave = el("div", { class: "val num", style: "font-size:19px" });
    const dNote = el("div", { class: "calc-formula" });
    const calcDisc = () => {
      try {
        const mrp = parseMoneyToCents(dPrice.value);
        const qty = Math.max(1, Number(dQty.value) || 1);
        const r1 = Math.max(0, Math.min(100, Number(d1.value) || 0));
        const r2 = Math.max(0, Math.min(100, Number(d2.value) || 0));
        const gross = mrp * qty;
        const after1 = gross * (1 - r1 / 100);
        const net = Math.round(after1 * (1 - r2 / 100));
        const save = gross - net;
        const eff = gross > 0 ? (save / gross) * 100 : 0;
        dOutFinal.textContent = formatMoney(net, cur);
        dOutSave.textContent = `${formatMoney(save, cur)} (${eff.toFixed(1)}%)`;
        dNote.textContent = `Per unit after discount: ${formatMoney(Math.round(net / qty), cur)}  ·  Gross: ${formatMoney(gross, cur)}`;
      } catch {
        dOutFinal.textContent = dOutSave.textContent = "—";
        dNote.textContent = "Enter valid price and discount percentages.";
      }
    };
    [dPrice, d1, d2, dQty].forEach((x) => x.addEventListener("input", calcDisc));
    calcDisc();

    // Simple EMI Calculator (handy for electronics/laptops!)
    const ePrice = el("input", { class: "input num", value: "50000.00" });
    const eDown = el("input", { class: "input num", value: "10000.00" });
    const eRate = el("input", { class: "input num", value: "12" });
    const eMonths = el("input", { class: "input num", type: "number", min: "1", value: "12" });
    const eOutEMI = el("div", { class: "val num" }), eOutInt = el("div", { class: "val num", style: "font-size:19px" });
    const eNote = el("div", { class: "calc-formula" });
    const calcEMI = () => {
      try {
        const price = parseMoneyToCents(ePrice.value) / 100;
        const down = parseMoneyToCents(eDown.value) / 100;
        const principal = Math.max(0, price - down);
        const n = Math.max(1, Math.round(Number(eMonths.value) || 12));
        const annual = Math.max(0, Number(eRate.value) || 0);
        const r = annual / 12 / 100;
        const emi = r === 0 ? principal / n : (principal * r * Math.pow(1 + r, n)) / (Math.pow(1 + r, n) - 1);
        const totalPay = emi * n;
        const totalInt = totalPay - principal;
        eOutEMI.textContent = formatMoney(Math.round(emi * 100), cur);
        eOutInt.textContent = formatMoney(Math.round(totalInt * 100), cur);
        eNote.textContent = `Loan: ${formatMoney(Math.round(principal * 100), cur)}  ·  Total Payable (EMI + Down): ${formatMoney(Math.round((totalPay + down) * 100), cur)}`;
      } catch {
        eOutEMI.textContent = eOutInt.textContent = "—";
        eNote.textContent = "Enter valid loan amount, rate, and tenure.";
      }
    };
    [ePrice, eDown, eRate, eMonths].forEach((x) => x.addEventListener("input", calcEMI));
    calcEMI();

    panel = el("div", { class: "tools-dual-grid" },
      el("section", { class: "card card-pad" },
        el("h3", { class: "section-title", text: "Trade Discount Calculator" }),
        el("div", { class: "form-grid" },
          el("div", { class: "field" }, el("label", { text: `Unit Price / MRP (${cur})` }), dPrice),
          el("div", { class: "field" }, el("label", { text: "Quantity" }), dQty),
          el("div", { class: "field" }, el("label", { text: "Discount 1 (%)" }), d1),
          el("div", { class: "field" }, el("label", { text: "Extra Discount 2 (%)" }), d2)
        ),
        el("div", { class: "calc-grid", style: "margin-top:16px" },
          el("div", { class: "calc-tile highlight" }, el("div", { class: "label", text: "Final Total" }), dOutFinal),
          el("div", { class: "calc-tile" }, el("div", { class: "label", text: "Total Saving" }), dOutSave)
        ),
        dNote
      ),
      el("section", { class: "card card-pad" },
        el("h3", { class: "section-title", text: "Simple EMI Calculator" }),
        el("div", { class: "form-grid" },
          el("div", { class: "field" }, el("label", { text: `Item Price (${cur})` }), ePrice),
          el("div", { class: "field" }, el("label", { text: `Down Payment (${cur})` }), eDown),
          el("div", { class: "field" }, el("label", { text: "Interest (% p.a.)" }), eRate),
          el("div", { class: "field" }, el("label", { text: "Tenure (Months)" }), eMonths)
        ),
        el("div", { class: "calc-grid", style: "margin-top:16px" },
          el("div", { class: "calc-tile highlight" }, el("div", { class: "label", text: "Monthly EMI" }), eOutEMI),
          el("div", { class: "calc-tile" }, el("div", { class: "label", text: "Total Interest" }), eOutInt)
        ),
        eNote
      )
    );
  } else {
    const calc = state.gstCalc;
    const amountLabel = el("label");
    const amountIn = el("input", { class: "input input-lg num", placeholder: "0.00", value: calc.amount, onInput: (e) => { calc.amount = e.target.value; savePrefs({ gstCalc: calc }); updateCalc(); } });
    const rateIn = el("input", { class: "input input-lg num", placeholder: "18", value: calc.rate, onInput: (e) => { calc.rate = e.target.value; savePrefs({ gstCalc: calc }); syncSlabs(); updateCalc(); } });
    const slabWrap = el("div");
    const modeExclBtn = el("button", { type: "button", class: "seg-btn", text: "Before GST → Final Price", onClick: () => { calc.mode = "exclusive"; savePrefs({ gstCalc: calc }); syncMode(); updateCalc(); } });
    const modeInclBtn = el("button", { type: "button", class: "seg-btn", text: "Final Price (MRP) → Before GST", onClick: () => { calc.mode = "inclusive"; savePrefs({ gstCalc: calc }); syncMode(); updateCalc(); } });
    const outBase = el("div", { class: "val num" }), outTax = el("div", { class: "val num" }), outSplit = el("div", { class: "val num", style: "font-size:18px" }), outFinal = el("div", { class: "val num" });
    const formulaEl = el("div", { class: "calc-formula" });
    const calcErr = el("div", { class: "form-error hidden", style: "margin-top:12px" });

    function syncMode() {
      modeExclBtn.classList.toggle("active", calc.mode === "exclusive");
      modeInclBtn.classList.toggle("active", calc.mode === "inclusive");
      amountLabel.textContent = calc.mode === "exclusive" ? `Enter Price Before GST (${cur})` : `Enter Final Price After GST (${cur})`;
    }
    function syncSlabs() { slabWrap.replaceChildren(gstSlabButtons(calc.rate, (slab) => { calc.rate = slab; rateIn.value = slab; savePrefs({ gstCalc: calc }); syncSlabs(); updateCalc(); })); }
    function updateCalc() {
      calcErr.classList.add("hidden");
      try {
        const bps = parsePercentToBPS(calc.rate);
        const br = computeGSTBreakdown(parseMoneyToCents(calc.amount), bps, calc.mode);
        outBase.textContent = formatMoney(br.base, cur);
        outTax.textContent = formatMoney(br.tax, cur);
        outSplit.textContent = `${formatMoney(br.cgst, cur)}  +  ${formatMoney(br.sgst, cur)}`;
        outFinal.textContent = formatMoney(br.total, cur);
        formulaEl.textContent = calc.mode === "exclusive"
          ? `${formatMoney(br.base, cur)}  +  ${bpsToInput(bps)}% GST (${formatMoney(br.tax, cur)})  =  ${formatMoney(br.total, cur)}`
          : `${formatMoney(br.total, cur)}  ÷  ${(1 + bps / 10000).toFixed(2)}  =  ${formatMoney(br.base, cur)} before GST`;
      } catch (e) { calcErr.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); calcErr.classList.remove("hidden"); }
    }
    syncMode(); syncSlabs(); updateCalc();

    panel = el("section", { class: "card card-pad", style: "max-width:900px" },
      el("div", { style: "margin-bottom:20px" }, el("div", { class: "seg-group" }, modeExclBtn, modeInclBtn)),
      el("div", { class: "form-grid" },
        el("div", { class: "field" }, amountLabel, amountIn),
        el("div", { class: "field" }, el("label", { text: "GST Rate (%)" }), rateIn, slabWrap)
      ),
      calcErr,
      el("div", { class: "calc-grid" },
        el("div", { class: "calc-tile" }, el("div", { class: "label", text: "Price Before GST" }), outBase),
        el("div", { class: "calc-tile highlight" }, el("div", { class: "label", text: "Final Price (After GST)" }), outFinal),
        el("div", { class: "calc-tile" }, el("div", { class: "label", text: "Total GST" }), outTax),
        el("div", { class: "calc-tile" }, el("div", { class: "label", text: "CGST + SGST Split" }), outSplit)
      ),
      formulaEl,
      el("div", { style: "display:flex;justify-content:flex-end;gap:10px;margin-top:20px" },
        el("button", { type: "button", class: "btn", onClick: () => { calc.mode = calc.mode === "exclusive" ? "inclusive" : "exclusive"; savePrefs({ gstCalc: calc }); syncMode(); updateCalc(); } }, icon("swap", "icon-sm"), "Flip Direction"),
        el("button", { type: "button", class: "btn btn-primary", onClick: () => {
          let cents = 0, bps = 1800; try { cents = parseMoneyToCents(calc.amount); bps = parsePercentToBPS(calc.rate); } catch {}
          openItemModal({ name: "", description: "", sku: "", hsn_code: "", unit: "pcs", price_cents: cents, price_mode: calc.mode, gst_rate_bps: bps, track_stock: false, stock_qty: 0, low_stock_threshold: 5 }, true);
        }}, icon("plus", "icon-sm"), "Save as Catalog Item")
      )
    );
  }

  setChildren(appEl, toolTabBar, panel);
}

// ---------- Items & Stock View ----------

function renderItems() {
  const cur = state.settings?.default_currency || "INR";

  setHeader(
    "Items & Stock",
    `${state.items.length} saved product${state.items.length === 1 ? "" : "s"} / service${state.items.length === 1 ? "" : "s"}`,
    el("a", { class: "btn", href: "/api/items/template.xlsx", download: "items-template.xlsx", title: "Download ready-to-fill Excel format" }, icon("sheet", "icon-sm"), "Template"),
    el("a", { class: "btn", href: "/api/items/export.xlsx", download: "items-catalog.xlsx", title: "Export saved items to Excel" }, icon("download", "icon-sm"), "Export Excel"),
    el("button", { class: "btn", type: "button", onClick: () => openBulkImportModal("catalog"), title: "Import items from Excel, CSV, or PDF" }, icon("upload", "icon-sm"), "Import Excel / PDF"),
    el("button", { class: "btn btn-primary", type: "button", onClick: () => openItemModal() }, icon("plus", "icon-sm"), "New Item")
  );

  let searchTimer = null;
  const searchInput = el("input", {
    class: "input search-input", type: "search", placeholder: "Search name, HSN, or SKU…", value: state.itemQuery,
    onInput: (e) => { state.itemQuery = e.target.value; clearTimeout(searchTimer); searchTimer = setTimeout(() => { openItemsView().catch((err) => toast(err.message, "error")); }, 220); },
  });

  const body = !state.items.length
    ? el("div", { class: "empty-state" },
        el("div", { class: "empty-icon" }, icon("items", "icon-lg")),
        el("h3", { text: "No items saved yet" }),
        el("p", { text: "Add items manually or import a list from Excel, CSV, or PDF." }),
        el("div", { class: "actions-group", style: "justify-content:center" },
          el("button", { class: "btn", onClick: () => openBulkImportModal("catalog") }, icon("upload", "icon-sm"), "Import Excel / PDF"),
          el("button", { class: "btn btn-primary", onClick: () => openItemModal() }, icon("plus", "icon-sm"), "New Item")
        )
      )
    : el("div", { class: "table-wrap" }, el("table", {},
        el("thead", {}, el("tr", {},
          el("th", { text: "Item" }), el("th", { text: "HSN / Unit" }), el("th", { class: "right", text: "Stock" }),
          el("th", { class: "right", text: "Before GST" }), el("th", { class: "right", text: "GST" }),
          el("th", { class: "right", text: "Final Price" }), el("th", { class: "right", text: "Actions" })
        )),
        el("tbody", {}, state.items.map((it) => el("tr", {},
          el("td", {}, el("div", { class: "primary-cell", text: it.name }), it.description ? el("div", { class: "sub-cell", text: it.description }) : null),
          el("td", { class: "sub-cell num", text: [it.hsn_code ? `HSN ${it.hsn_code}` : "", it.unit].filter(Boolean).join(" · ") || "—" }),
          el("td", { class: "right num" },
            it.track_stock ? [el("span", { style: it.is_low_stock ? "font-weight:700;color:var(--warn)" : "", text: `${it.stock_qty} ${it.unit}` }), it.is_low_stock ? el("div", {}, el("span", { class: "badge badge-low", text: "Low stock" })) : null] : el("span", { class: "sub-cell", text: "—" })
          ),
          el("td", { class: "right num", text: formatMoney(it.base_price_cents, cur) }),
          el("td", { class: "right" }, el("div", { class: "num", text: `${bpsToInput(it.gst_rate_bps)}%` }), el("div", { class: "sub-cell num", text: formatMoney(it.tax_cents, cur) })),
          el("td", { class: "right" }, el("div", { class: "num primary-cell", text: formatMoney(it.final_price_cents, cur) }), el("div", { class: "sub-cell", text: it.price_mode === "inclusive" ? "Entered incl." : "Entered excl." })),
          el("td", { class: "right" }, el("div", { class: "actions-group", style: "justify-content:flex-end" },
            el("button", { class: "btn btn-sm", onClick: () => openItemModal(it) }, icon("edit", "icon-sm"), "Edit"),
            el("button", { class: "btn btn-sm btn-danger", title: "Delete", onClick: async () => {
              if (!confirm(`Delete "${it.name}"?`)) return;
              try { await api(`/api/items/${it.id}`, { method: "DELETE" }); toast("Item deleted", "success"); await openItemsView(); } catch (e) { toast(e.message, "error"); }
            }}, icon("trash", "icon-sm"))
          ))
        )))
      ));

  appEl.replaceChildren(
    el("section", { class: "card" },
      el("div", { class: "toolbar" }, el("div", { class: "search-box" }, icon("search", "icon"), searchInput), el("span", { class: "sub-cell", text: `${state.items.length} item${state.items.length === 1 ? "" : "s"}` })),
      body
    )
  );
}

function openBulkImportModal(targetMode = "catalog", onInvoiceImport = null) {
  const cur = state.settings?.default_currency || "INR";
  let defaultMode = state.settings?.default_price_mode || "exclusive";
  let defaultGST = bpsToInput(state.settings?.default_tax_rate_bps ?? 1800);
  let rows = [], warnings = [], filename = "";
  const errBox = el("div", { class: "form-error hidden" });

  function renderUploadStep() {
    errBox.classList.add("hidden");
    const fileInput = el("input", { type: "file", accept: ".xlsx,.csv,.pdf", class: "hidden" });
    const modeSel = createSelect({
      value: defaultMode,
      options: [
        { value: "exclusive", label: "Before GST (Exclusive)" },
        { value: "inclusive", label: "After GST (Inclusive)" },
      ],
      onChange: (e) => { defaultMode = e.target.value; },
    });
    const gstIn = el("input", { class: "input num", value: defaultGST, onInput: (e) => { defaultGST = e.target.value; } });
    const uploadFile = async (file) => {
      if (!file) return;
      errBox.classList.add("hidden");
      const fd = new FormData(); fd.append("file", file); fd.append("price_mode", defaultMode); fd.append("gst_rate", defaultGST.trim());
      dropzone.replaceChildren(el("div", { class: "empty-icon" }, icon("clock", "icon-lg")), el("h4", { text: `Reading ${file.name}…` }), el("p", { text: "Extracting items and GST rates." }));
      try {
        const res = await fetch("/api/items/import/preview", { method: "POST", body: fd });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.error || "Could not read file");
        filename = data.filename || file.name; warnings = data.warnings || [];
        rows = (data.items || []).map((it) => ({
          selected: true, name: it.name || "", description: it.description || "", sku: it.sku || "", hsn_code: it.hsn_code || "",
          unit: it.unit || "pcs", quantity: String(it.quantity > 0 ? it.quantity : 1), price: centsToInput(it.price_cents),
          price_mode: it.price_mode || defaultMode, gst_rate: bpsToInput(it.gst_rate_bps),
        }));
        renderReviewStep();
      } catch (e) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); errBox.classList.remove("hidden"); renderUploadStep(); }
    };
    const dropzone = el("div", {
      class: "dropzone", onClick: () => fileInput.click(),
      onDragover: (e) => { e.preventDefault(); dropzone.classList.add("dragover"); },
      onDragleave: () => dropzone.classList.remove("dragover"),
      onDrop: (e) => { e.preventDefault(); dropzone.classList.remove("dragover"); uploadFile(e.dataTransfer?.files?.[0]); },
    }, el("div", { class: "empty-icon" }, icon("upload", "icon-lg")), el("h4", { text: "Click to choose Excel (.xlsx), CSV, or PDF" }), el("p", { text: "Or drag and drop here. You review every row before saving." }));
    fileInput.addEventListener("change", () => uploadFile(fileInput.files?.[0]));
    openModal(targetMode === "invoice" ? "Import Items into Invoice" : "Import Items from Excel / CSV / PDF",
      el("div", {}, errBox, fileInput, dropzone,
        el("div", { class: "form-grid", style: "margin-top:16px" },
          el("div", { class: "field" }, el("label", { text: "Default Price Mode" }), modeSel),
          el("div", { class: "field" }, el("label", { text: "Default GST %" }), gstIn)
        ),
        el("div", { style: "margin-top:16px;display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:8px" },
          el("span", { class: "sub-cell", text: "Need the ready Excel format?" }),
          el("a", { class: "btn btn-sm", href: "/api/items/template.xlsx", download: "items-template.xlsx" }, icon("download", "icon-sm"), "Excel Template")
        )
      ), [el("button", { class: "btn", text: "Cancel", onClick: closeModal })], true);
  }

  function renderReviewStep() {
    errBox.classList.add("hidden");
    const tbody = el("tbody");
    const importBtn = el("button", { class: "btn btn-primary" });
    function updateCountBtn() {
      const n = rows.filter((r) => r.selected).length;
      importBtn.textContent = targetMode === "invoice" ? `Add ${n} Item${n === 1 ? "" : "s"}` : `Import ${n} Item${n === 1 ? "" : "s"}`;
      importBtn.disabled = n === 0;
    }
    function renderRows() {
      if (!rows.length) { tbody.replaceChildren(el("tr", {}, el("td", { colspan: 10, class: "center sub-cell", style: "padding:24px", text: "No items found." }))); updateCountBtn(); return; }
      tbody.replaceChildren(...rows.map((r, idx) => {
        const finalCell = el("td", { class: "right num", style: "font-weight:650;white-space:nowrap" });
        const updateFinal = () => { try { finalCell.textContent = formatMoney(computeGSTBreakdown(parseMoneyToCents(r.price), parsePercentToBPS(r.gst_rate), r.price_mode).total, cur); } catch { finalCell.textContent = "—"; } };
        updateFinal();
        return el("tr", {},
          el("td", { class: "center" }, el("input", { type: "checkbox", checked: r.selected, onChange: (e) => { r.selected = e.target.checked; updateCountBtn(); } })),
          el("td", { style: "min-width:190px" }, el("input", { class: "input", value: r.name, onInput: (e) => { r.name = e.target.value; } })),
          el("td", { style: "width:94px" }, el("input", { class: "input num", value: r.hsn_code, onInput: (e) => { r.hsn_code = e.target.value; } })),
          targetMode === "invoice" ? el("td", { style: "width:70px" }, el("input", { class: "input num right", type: "number", step: "0.01", min: "0.01", value: r.quantity, onInput: (e) => { r.quantity = e.target.value; } })) : null,
          el("td", { style: "width:68px" }, el("input", { class: "input", value: r.unit, onInput: (e) => { r.unit = e.target.value; } })),
          el("td", { style: "width:98px" }, el("input", { class: "input num right", value: r.price, onInput: (e) => { r.price = e.target.value; updateFinal(); } })),
          el("td", { style: "width:108px" }, createSelect({
            value: r.price_mode,
            options: [{ value: "exclusive", label: "Excl." }, { value: "inclusive", label: "Incl." }],
            onChange: (e) => { r.price_mode = e.target.value; updateFinal(); },
          })),
          el("td", { style: "width:66px" }, el("input", { class: "input num right", value: r.gst_rate, onInput: (e) => { r.gst_rate = e.target.value; updateFinal(); } })),
          finalCell,
          el("td", { class: "right", style: "width:32px" }, el("button", { class: "btn btn-ghost btn-sm", text: "✕", onClick: () => { rows.splice(idx, 1); renderRows(); } }))
        );
      }));
      updateCountBtn();
    }
    importBtn.addEventListener("click", async () => {
      errBox.classList.add("hidden"); const chosen = rows.filter((r) => r.selected); if (!chosen.length) return; importBtn.disabled = true;
      try {
        if (targetMode === "invoice" && onInvoiceImport) {
          onInvoiceImport(chosen.map((r, i) => { if (!r.name.trim()) throw new Error(`Row ${i + 1} needs a name.`); return { description: r.description ? `${r.name.trim()} — ${r.description}` : r.name.trim(), hsn_code: r.hsn_code.trim(), quantity: Math.max(0.01, Number(r.quantity) || 1), price_cents: parseMoneyToCents(r.price), price_mode: r.price_mode, gst_rate_bps: parsePercentToBPS(r.gst_rate) }; }));
          closeModal(); toast(`Added ${chosen.length} items`, "success"); return;
        }
        const res = await api("/api/items/bulk", { method: "POST", body: JSON.stringify({ items: chosen.map((r, i) => { if (!r.name.trim()) throw new Error(`Row ${i + 1} needs a name.`); return { name: r.name.trim(), description: r.description.trim(), sku: r.sku.trim(), hsn_code: r.hsn_code.trim(), unit: r.unit.trim() || "pcs", price_cents: parseMoneyToCents(r.price), price_mode: r.price_mode, gst_rate_bps: parsePercentToBPS(r.gst_rate) }; }) }) });
        closeModal(); toast(`Imported ${res.count} items`, "success"); await openItemsView();
      } catch (e) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); errBox.classList.remove("hidden"); updateCountBtn(); }
    });
    const selectAll = el("input", { type: "checkbox", checked: rows.length > 0 && rows.every((r) => r.selected), onChange: (e) => { rows.forEach((r) => { r.selected = e.target.checked; }); renderRows(); } });
    renderRows();
    openModal(`Review ${rows.length} Items — ${filename}`,
      el("div", {}, errBox, warnings.map((w) => el("div", { class: "warn-banner" }, icon("alert", "icon"), el("span", { text: w }))),
        el("div", { class: "table-wrap" }, el("table", { class: "import-table" },
          el("thead", {}, el("tr", {}, el("th", { class: "center", style: "width:34px" }, selectAll), el("th", { text: "Name" }), el("th", { text: "HSN" }), targetMode === "invoice" ? el("th", { class: "right", text: "Qty" }) : null, el("th", { text: "Unit" }), el("th", { class: "right", text: "Price" }), el("th", { text: "Mode" }), el("th", { class: "right", text: "GST %" }), el("th", { class: "right", text: "Final" }), el("th", {}))), tbody))),
      [el("button", { class: "btn btn-ghost", text: "← Another file", onClick: renderUploadStep }), el("button", { class: "btn", text: "Cancel", onClick: closeModal }), importBtn], true);
  }
  renderUploadStep();
}

function openItemModal(existing = null, isPrefill = false, onSaved = null) {
  const isEdit = Boolean(existing && existing.id && !isPrefill);
  const cur = state.settings?.default_currency || "INR";
  let mode = existing?.price_mode || state.settings?.default_price_mode || "exclusive";
  const errBox = el("div", { class: "form-error hidden" });
  const nameIn = el("input", { class: "input", value: existing?.name || "", placeholder: "e.g. Wireless Mouse" });
  const descIn = el("input", { class: "input", value: existing?.description || "", placeholder: "Optional detail" });
  const skuIn = el("input", { class: "input", value: existing?.sku || "", placeholder: "SKU-001" });
  const hsnIn = el("input", { class: "input", value: existing?.hsn_code || "", placeholder: "8471" });
  const unitIn = el("input", { class: "input", value: existing?.unit || "pcs" });
  const priceLabel = el("label");
  const priceIn = el("input", { class: "input num", value: existing ? centsToInput(existing.price_cents) : "", placeholder: "0.00", onInput: () => updatePreview() });
  const gstIn = el("input", { class: "input num", value: existing ? bpsToInput(existing.gst_rate_bps) : bpsToInput(state.settings?.default_tax_rate_bps ?? 1800), onInput: () => { syncSlabs(); updatePreview(); } });
  const trackChk = el("input", { type: "checkbox", checked: Boolean(existing?.track_stock), onChange: () => syncStock() });
  const stockQtyIn = el("input", { class: "input num", type: "number", step: "0.01", value: String(existing?.stock_qty ?? 0) });
  const lowStockIn = el("input", { class: "input num", type: "number", step: "0.01", min: "0", value: String(existing?.low_stock_threshold ?? 5) });
  const stockFields = el("div", { class: "form-grid", style: "margin-top:8px" }, el("div", { class: "field" }, el("label", { text: "Current Stock Qty" }), stockQtyIn), el("div", { class: "field" }, el("label", { text: "Low Stock Alert At" }), lowStockIn));
  function syncStock() { stockFields.classList.toggle("hidden", !trackChk.checked); }
  syncStock();
  const slabWrap = el("div");
  const exclBtn = el("button", { type: "button", class: "seg-btn", text: "Before GST", onClick: () => { mode = "exclusive"; syncMode(); updatePreview(); } });
  const inclBtn = el("button", { type: "button", class: "seg-btn", text: "After GST (MRP)", onClick: () => { mode = "inclusive"; syncMode(); updatePreview(); } });
  const pvBase = el("span", { class: "num" }), pvTax = el("span", { class: "num" }), pvFinal = el("span", { class: "num" });
  function syncMode() { exclBtn.classList.toggle("active", mode === "exclusive"); inclBtn.classList.toggle("active", mode === "inclusive"); priceLabel.textContent = mode === "exclusive" ? `Price Before GST (${cur}) *` : `Final Price After GST (${cur}) *`; }
  function syncSlabs() { slabWrap.replaceChildren(gstSlabButtons(gstIn.value, (slab) => { gstIn.value = slab; syncSlabs(); updatePreview(); })); }
  function updatePreview() { try { const bps = parsePercentToBPS(gstIn.value); const br = computeGSTBreakdown(parseMoneyToCents(priceIn.value), bps, mode); pvBase.textContent = formatMoney(br.base, cur); pvTax.textContent = `${formatMoney(br.tax, cur)} (${bpsToInput(bps)}%)`; pvFinal.textContent = formatMoney(br.total, cur); } catch { pvBase.textContent = pvTax.textContent = pvFinal.textContent = "—"; } }
  syncMode(); syncSlabs(); updatePreview();

  const saveBtn = el("button", { class: "btn btn-primary", text: isEdit ? "Save Changes" : "Save Item", onClick: async () => {
    errBox.classList.add("hidden");
    try {
      const payload = { name: nameIn.value.trim(), description: descIn.value.trim(), sku: skuIn.value.trim(), hsn_code: hsnIn.value.trim(), unit: unitIn.value.trim() || "pcs", price_cents: parseMoneyToCents(priceIn.value), price_mode: mode, gst_rate_bps: parsePercentToBPS(gstIn.value), track_stock: trackChk.checked, stock_qty: Number(stockQtyIn.value) || 0, low_stock_threshold: Math.max(0, Number(lowStockIn.value) || 0) };
      if (!payload.name) throw new Error("Item name is required.");
      saveBtn.disabled = true;
      const saved = isEdit ? await api(`/api/items/${existing.id}`, { method: "PUT", body: JSON.stringify(payload) }) : await api("/api/items", { method: "POST", body: JSON.stringify(payload) });
      closeModal(); toast(isEdit ? "Item updated" : "Item added", "success");
      if (onSaved) onSaved(saved); else await openItemsView();
    } catch (e) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); errBox.classList.remove("hidden"); }
    finally { saveBtn.disabled = false; }
  }});

  openModal(isEdit ? "Edit Item" : "New Item", el("div", {}, errBox, el("div", { class: "form-grid" },
    el("div", { class: "field full" }, el("label", { text: "Item Name *" }), nameIn),
    el("div", { class: "field full" }, el("label", { text: "Description" }), descIn),
    el("div", { class: "field" }, el("label", { text: "HSN / SAC Code" }), hsnIn),
    el("div", { class: "field" }, el("label", { text: "SKU" }), skuIn),
    el("div", { class: "field full" }, el("label", { text: "Price Mode" }), el("div", { class: "seg-group" }, exclBtn, inclBtn)),
    el("div", { class: "field" }, priceLabel, priceIn),
    el("div", { class: "field" }, el("label", { text: "Unit" }), unitIn),
    el("div", { class: "field full" }, el("label", { text: "GST Rate (%)" }), gstIn, slabWrap),
    el("div", { class: "field full" }, el("label", { class: "roundoff-toggle", title: "Auto-deduct stock on invoices" }, trackChk, "Track stock"), stockFields)
  ), el("div", { class: "item-preview-box" },
    el("div", { class: "item-preview-row" }, el("span", { class: "sub-cell", text: "Before GST" }), pvBase),
    el("div", { class: "item-preview-row" }, el("span", { class: "sub-cell", text: "GST Amount" }), pvTax),
    el("div", { class: "item-preview-row strong" }, el("span", { text: "Final Price (After GST)" }), pvFinal)
  )), [el("button", { class: "btn", text: "Cancel", onClick: closeModal }), saveBtn]);
  setTimeout(() => nameIn.focus(), 20);
}

// ---------- Expenses View ----------

function renderExpenses() {
  const cur = state.settings?.default_currency || "INR";
  const totalSpend = state.expenses.reduce((s, e) => s + e.total_cents, 0);
  const totalITC = state.expenses.reduce((s, e) => s + e.gst_cents, 0);
  setHeader("Expenses", "Supplier purchase bills & Input GST credit (ITC)",
    el("button", { class: "btn btn-primary", onClick: () => openExpenseModal() }, icon("plus", "icon-sm"), "Add Expense")
  );

  const monthIn = el("input", { class: "input", type: "month", style: "width:170px;height:36px", value: state.expensePeriod, onChange: (e) => { state.expensePeriod = e.target.value; savePrefs({ expensePeriod: state.expensePeriod }); openExpensesView().catch((err) => toast(err.message, "error")); } });
  let searchTimer = null;
  const searchIn = el("input", { class: "input search-input", type: "search", placeholder: "Search vendor or bill #…", value: state.expenseQuery, onInput: (e) => { state.expenseQuery = e.target.value; clearTimeout(searchTimer); searchTimer = setTimeout(() => { openExpensesView().catch((err) => toast(err.message, "error")); }, 220); } });

  const body = !state.expenses.length
    ? el("div", { class: "empty-state" }, el("div", { class: "empty-icon" }, icon("expenses", "icon-lg")), el("h3", { text: "No expenses recorded" }), el("p", { text: "Add purchase bills to claim Input GST credit (ITC) and track profit." }), el("button", { class: "btn btn-primary", onClick: () => openExpenseModal() }, icon("plus", "icon-sm"), "Add Expense"))
    : el("div", { class: "table-wrap" }, el("table", {},
        el("thead", {}, el("tr", {}, el("th", { text: "Vendor / Bill" }), el("th", { text: "Date" }), el("th", { text: "Category" }), el("th", { class: "right", text: "Taxable" }), el("th", { class: "right", text: "Input GST" }), el("th", { class: "right", text: "Total" }), el("th", { class: "right", text: "Actions" }))),
        el("tbody", {}, state.expenses.map((e) => el("tr", {},
          el("td", {}, el("div", { class: "primary-cell", text: e.vendor }), el("div", { class: "sub-cell num", text: [e.bill_number, e.gstin].filter(Boolean).join(" · ") || "—" })),
          el("td", { class: "sub-cell", text: formatDate(e.bill_date) }),
          el("td", {}, el("span", { class: "badge badge-draft", text: e.category })),
          el("td", { class: "right num", text: formatMoney(e.taxable_cents, cur) }),
          el("td", { class: "right num sub-cell", text: e.gst_rate_bps > 0 ? `${formatMoney(e.gst_cents, cur)} (${bpsToInput(e.gst_rate_bps)}%)` : "—" }),
          el("td", { class: "right num primary-cell", text: formatMoney(e.total_cents, cur) }),
          el("td", { class: "right" }, el("div", { class: "actions-group", style: "justify-content:flex-end" },
            el("button", { class: "btn btn-sm", onClick: () => openExpenseModal(e) }, icon("edit", "icon-sm"), "Edit"),
            el("button", { class: "btn btn-sm btn-danger", onClick: async () => { if (!confirm(`Delete "${e.vendor}"?`)) return; try { await api(`/api/expenses/${e.id}`, { method: "DELETE" }); toast("Expense deleted", "success"); await openExpensesView(); } catch (err) { toast(err.message, "error"); } } }, icon("trash", "icon-sm"))
          ))
        )))
      ));

  appEl.replaceChildren(
    el("div", { class: "kpi-grid-3" },
      el("div", { class: "kpi-card" }, el("div", { class: "kpi-label", text: "Total Spend" }), el("div", { class: "kpi-value num", text: formatMoney(totalSpend, cur) })),
      el("div", { class: "kpi-card" }, el("div", { class: "kpi-label", text: "Input GST Credit (ITC)" }), el("div", { class: "kpi-value paid num", text: formatMoney(totalITC, cur) })),
      el("div", { class: "kpi-card" }, el("div", { class: "kpi-label", text: "Bills" }), el("div", { class: "kpi-value num", text: String(state.expenses.length) }))
    ),
    el("section", { class: "card" },
      el("div", { class: "toolbar" }, el("div", { class: "field-row" }, monthIn, state.expensePeriod ? el("button", { class: "btn btn-sm btn-ghost", text: "Clear", onClick: () => { state.expensePeriod = ""; savePrefs({ expensePeriod: "" }); openExpensesView(); } }) : null), el("div", { class: "search-box" }, icon("search", "icon"), searchIn)),
      body
    )
  );
}

function openExpenseModal(existing = null) {
  const cur = state.settings?.default_currency || "INR";
  let mode = existing?.price_mode || "inclusive";
  const errBox = el("div", { class: "form-error hidden" });
  const vendorIn = el("input", { class: "input", value: existing?.vendor || "", placeholder: "Supplier / vendor name" });
  const billNoIn = el("input", { class: "input", value: existing?.bill_number || "", placeholder: "Bill #" });
  const dateIn = createDatePicker({ value: existing?.bill_date || todayISO() });
  const catSel = createSelect({
    value: existing?.category || "Purchase",
    searchable: false,
    options: EXPENSE_CATEGORIES.map((c) => ({ value: c, label: c })),
  });
  const gstinIn = el("input", { class: "input", value: existing?.gstin || "", placeholder: "Supplier GSTIN (optional)" });
  const amtIn = el("input", { class: "input num", value: existing ? centsToInput(existing.entered_cents) : "", placeholder: "0.00", onInput: () => pv() });
  const rateIn = el("input", { class: "input num", value: existing ? bpsToInput(existing.gst_rate_bps) : "18", onInput: () => pv() });
  const notesIn = el("input", { class: "input", value: existing?.notes || "", placeholder: "Optional note" });
  const exclBtn = el("button", { type: "button", class: "seg-btn", text: "Before GST", onClick: () => { mode = "exclusive"; sync(); pv(); } });
  const inclBtn = el("button", { type: "button", class: "seg-btn", text: "After GST", onClick: () => { mode = "inclusive"; sync(); pv(); } });
  const pvEl = el("div", { class: "item-preview-box" });
  function sync() { exclBtn.classList.toggle("active", mode === "exclusive"); inclBtn.classList.toggle("active", mode === "inclusive"); }
  function pv() { try { const br = computeGSTBreakdown(parseMoneyToCents(amtIn.value), parsePercentToBPS(rateIn.value), mode); pvEl.replaceChildren(el("div", { class: "item-preview-row" }, el("span", { class: "sub-cell", text: "Taxable" }), el("span", { class: "num", text: formatMoney(br.base, cur) })), el("div", { class: "item-preview-row" }, el("span", { class: "sub-cell", text: "Input GST" }), el("span", { class: "num", text: formatMoney(br.tax, cur) })), el("div", { class: "item-preview-row strong" }, el("span", { text: "Total Bill" }), el("span", { class: "num", text: formatMoney(br.total, cur) }))); } catch { pvEl.replaceChildren(el("div", { class: "sub-cell", text: "Enter valid amount & GST %" })); } }
  sync(); pv();
  const saveBtn = el("button", { class: "btn btn-primary", text: existing ? "Save Changes" : "Add Expense", onClick: async () => {
    errBox.classList.add("hidden"); saveBtn.disabled = true;
    try {
      const payload = { vendor: vendorIn.value.trim(), bill_number: billNoIn.value.trim(), bill_date: dateIn.value, category: catSel.value, gstin: gstinIn.value.trim(), price_mode: mode, entered_cents: parseMoneyToCents(amtIn.value), gst_rate_bps: parsePercentToBPS(rateIn.value), notes: notesIn.value.trim() };
      if (existing) await api(`/api/expenses/${existing.id}`, { method: "PUT", body: JSON.stringify(payload) }); else await api("/api/expenses", { method: "POST", body: JSON.stringify(payload) });
      closeModal(); toast(existing ? "Expense updated" : "Expense added", "success"); await openExpensesView();
    } catch (e) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); errBox.classList.remove("hidden"); } finally { saveBtn.disabled = false; }
  }});
  openModal(existing ? "Edit Expense" : "New Expense / Purchase Bill", el("div", {}, errBox, el("div", { class: "form-grid" },
    el("div", { class: "field" }, el("label", { text: "Vendor *" }), vendorIn), el("div", { class: "field" }, el("label", { text: "Bill Date" }), dateIn),
    el("div", { class: "field" }, el("label", { text: "Bill #" }), billNoIn), el("div", { class: "field" }, el("label", { text: "Category" }), catSel),
    el("div", { class: "field full" }, el("label", { text: "Supplier GSTIN" }), gstinIn),
    el("div", { class: "field full" }, el("label", { text: "Amount Mode" }), el("div", { class: "seg-group" }, exclBtn, inclBtn)),
    el("div", { class: "field" }, el("label", { text: `Amount (${cur})` }), amtIn), el("div", { class: "field" }, el("label", { text: "GST %" }), rateIn),
    el("div", { class: "field full" }, el("label", { text: "Notes" }), notesIn)
  ), pvEl), [el("button", { class: "btn", text: "Cancel", onClick: closeModal }), saveBtn]);
  setTimeout(() => vendorIn.focus(), 20);
}

// ---------- Customers View ----------

function renderCustomers() {
  setHeader("Customers", `${state.customers.length} client${state.customers.length === 1 ? "" : "s"} in directory`,
    el("button", { class: "btn btn-primary", onClick: () => openCustomerModal() }, icon("plus", "icon-sm"), "New Customer")
  );
  let searchTimer = null;
  const searchInput = el("input", { class: "input search-input", type: "search", placeholder: "Search customers or GSTIN…", value: state.customerQuery, onInput: (e) => { state.customerQuery = e.target.value; clearTimeout(searchTimer); searchTimer = setTimeout(() => { openCustomersView().catch((err) => toast(err.message, "error")); }, 220); } });
  const body = !state.customers.length
    ? el("div", { class: "empty-state" }, el("div", { class: "empty-icon" }, icon("customers", "icon-lg")), el("h3", { text: "No customers yet" }), el("p", { text: "Add client phone, state, and GSTIN once and reuse everywhere." }), el("button", { class: "btn btn-primary", onClick: () => openCustomerModal() }, icon("plus", "icon-sm"), "Add Customer"))
    : el("div", { class: "table-wrap" }, el("table", {},
        el("thead", {}, el("tr", {}, el("th", { text: "Customer" }), el("th", { text: "Contact" }), el("th", { text: "GSTIN / State" }), el("th", { class: "right", text: "Bills" }), el("th", { class: "right", text: "Balance" }), el("th", { class: "right", text: "Actions" }))),
        el("tbody", {}, state.customers.map((c) => el("tr", {},
          el("td", {}, el("div", { class: "primary-cell", text: c.name }), c.company ? el("div", { class: "sub-cell", text: c.company }) : null),
          el("td", {}, el("div", { text: c.phone || c.email || "—" }), c.phone && c.email ? el("div", { class: "sub-cell", text: c.email }) : null),
          el("td", { class: "sub-cell num" }, el("div", { text: c.tax_id || "—" }), c.state_code ? el("div", { text: stateLabel(c.state_code) }) : null),
          el("td", { class: "right num", text: String(c.invoice_count) }),
          el("td", { class: "right num primary-cell", text: formatMoney(c.balance_due_cents) }),
          el("td", { class: "right" }, el("div", { class: "actions-group", style: "justify-content:flex-end" },
            el("button", { class: "btn btn-sm", onClick: () => openCustomerLedgerModal(c.id, c.name) }, icon("sheet", "icon-sm"), "Ledger"),
            el("button", { class: "btn btn-sm btn-ghost", text: "Bills", onClick: () => {
              state.invoiceFilter = { status: "all", q: "", customerId: c.id, customerName: c.name };
              savePrefs({ invoiceStatus: "all", invoiceQuery: "", invoiceCustomerId: c.id, invoiceCustomerName: c.name });
              navigate("#/invoices");
            }}),
            el("button", { class: "btn btn-sm", onClick: () => openCustomerModal(c) }, icon("edit", "icon-sm"), "Edit"),
            el("button", { class: "btn btn-sm btn-danger", onClick: async () => { if (!confirm(`Delete "${c.name}"?`)) return; try { await api(`/api/customers/${c.id}`, { method: "DELETE" }); toast("Customer deleted", "success"); await openCustomersView(); } catch (e) { toast(e.message, "error"); } } }, icon("trash", "icon-sm"))
          ))
        )))
      ));
  appEl.replaceChildren(el("section", { class: "card" }, el("div", { class: "toolbar" }, el("div", { class: "search-box" }, icon("search", "icon"), searchInput), el("span", { class: "sub-cell", text: `${state.customers.length} total` })), body));
}

function openCustomerModal(existing = null, onSaved = null) {
  const errBox = el("div", { class: "form-error hidden" });
  const nameIn = el("input", { class: "input", value: existing?.name || "", placeholder: "Full name" });
  const companyIn = el("input", { class: "input", value: existing?.company || "", placeholder: "Shop / company" });
  const emailIn = el("input", { class: "input", type: "email", value: existing?.email || "", placeholder: "email@example.com" });
  const phoneIn = el("input", { class: "input", value: existing?.phone || "", placeholder: "+91 98000 00000" });
  const stateSel = stateSelectEl(existing?.state_code || "");
  const taxIn = el("input", { class: "input", value: existing?.tax_id || "", placeholder: "29ABCDE1234F1Z5", onInput: (e) => { const v = e.target.value.trim(); if (v.length >= 2 && state.states[v.slice(0, 2)]) stateSel.value = v.slice(0, 2); } });
  const addrIn = el("textarea", { class: "textarea", placeholder: "Billing address" }, existing?.address || "");
  const saveBtn = el("button", { class: "btn btn-primary", text: existing ? "Save Changes" : "Add Customer", onClick: async () => {
    errBox.classList.add("hidden");
    const payload = { name: nameIn.value.trim(), company: companyIn.value.trim(), email: emailIn.value.trim(), phone: phoneIn.value.trim(), tax_id: taxIn.value.trim(), state_code: stateSel.value, address: addrIn.value.trim() };
    if (!payload.name) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: "Customer name is required." })); errBox.classList.remove("hidden"); return; }
    saveBtn.disabled = true;
    try {
      const saved = existing ? await api(`/api/customers/${existing.id}`, { method: "PUT", body: JSON.stringify(payload) }) : await api("/api/customers", { method: "POST", body: JSON.stringify(payload) });
      closeModal(); toast(existing ? "Customer updated" : "Customer added", "success");
      if (onSaved) onSaved(saved); else await openCustomersView();
    } catch (e) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); errBox.classList.remove("hidden"); } finally { saveBtn.disabled = false; }
  }});
  openModal(existing ? "Edit Customer" : "New Customer", el("div", {}, errBox, el("div", { class: "form-grid" },
    el("div", { class: "field" }, el("label", { text: "Name *" }), nameIn), el("div", { class: "field" }, el("label", { text: "Company" }), companyIn),
    el("div", { class: "field" }, el("label", { text: "Phone" }), phoneIn), el("div", { class: "field" }, el("label", { text: "Email" }), emailIn),
    el("div", { class: "field" }, el("label", { text: "GSTIN (auto-fills state)" }), taxIn), el("div", { class: "field" }, el("label", { text: "State" }), stateSel),
    el("div", { class: "field full" }, el("label", { text: "Address" }), addrIn)
  )), [el("button", { class: "btn", text: "Cancel", onClick: closeModal }), saveBtn]);
  setTimeout(() => nameIn.focus(), 20);
}

// ---------- Reports & GSTR-1 View ----------

function renderReports() {
  const rep = state.report;
  const cur = rep.currency || "INR";
  const exportUrl = `/api/reports/gstr1.xlsx${state.reportPeriod ? `?period=${encodeURIComponent(state.reportPeriod)}` : ""}`;
  const monthIn = createMonthPicker({ value: state.reportPeriod, style: "width:160px;height:36px", onChange: (e) => { state.reportPeriod = e.target.value; savePrefs({ reportPeriod: state.reportPeriod }); openReportsView().catch((err) => toast(err.message, "error")); } });

  setHeader("Reports & GSTR-1", rep.period ? `Period: ${rep.period}` : "All Time Summary",
    monthIn,
    el("button", { class: "btn btn-sm btn-ghost", text: "All", onClick: () => { state.reportPeriod = ""; savePrefs({ reportPeriod: "" }); openReportsView(); } }),
    el("button", { class: "btn btn-sm btn-ghost", text: "This Month", onClick: () => { state.reportPeriod = currentMonthISO(); savePrefs({ reportPeriod: state.reportPeriod }); openReportsView(); } }),
    el("a", { class: "btn btn-primary", href: exportUrl, download: `gstr1-${state.reportPeriod || "all"}.xlsx` }, icon("download", "icon-sm"), "Export GSTR-1")
  );

  const slabCard = el("section", { class: "card" },
    el("div", { class: "card-head" }, el("h3", { text: "GST Slab Summary" }), el("span", { class: "sub-cell", text: `B2B: ${rep.b2b_count} · B2C: ${rep.b2c_count}` })),
    !rep.slabs.length ? el("div", { class: "empty-state", style: "padding:26px" }, el("p", { style: "margin:0", text: "No finalized invoices in this period." }))
      : el("div", { class: "table-wrap" }, el("table", {},
          el("thead", {}, el("tr", {}, el("th", { text: "Slab" }), el("th", { class: "right", text: "Taxable" }), el("th", { class: "right", text: "CGST" }), el("th", { class: "right", text: "SGST" }), el("th", { class: "right", text: "IGST" }), el("th", { class: "right", text: "Total GST" }))),
          el("tbody", {}, rep.slabs.map((s) => el("tr", {}, el("td", { class: "num primary-cell", text: `${bpsToInput(s.gst_rate_bps)}%` }), el("td", { class: "right num", text: formatMoney(s.taxable_cents, cur) }), el("td", { class: "right num", text: formatMoney(s.cgst_cents, cur) }), el("td", { class: "right num", text: formatMoney(s.sgst_cents, cur) }), el("td", { class: "right num", text: formatMoney(s.igst_cents, cur) }), el("td", { class: "right num primary-cell", text: formatMoney(s.tax_cents, cur) }))))
        ))
  );

  const topCard = el("section", { class: "card" },
    el("div", { class: "card-head" }, el("h3", { text: "Top Selling Items" })),
    !rep.top_items.length ? el("div", { class: "empty-state", style: "padding:26px" }, el("p", { style: "margin:0", text: "No sales yet." }))
      : el("div", { class: "table-wrap" }, el("table", {},
          el("thead", {}, el("tr", {}, el("th", { text: "Item" }), el("th", { class: "right", text: "Qty" }), el("th", { class: "right", text: "Sales" }))),
          el("tbody", {}, rep.top_items.map((t) => el("tr", {}, el("td", {}, el("div", { class: "primary-cell", text: t.description }), t.hsn_code ? el("div", { class: "sub-cell", text: `HSN ${t.hsn_code}` }) : null), el("td", { class: "right num", text: String(t.quantity) }), el("td", { class: "right num primary-cell", text: formatMoney(t.revenue_cents, cur) }))))
        ))
  );

  const agingCard = el("section", { class: "card" },
    el("div", { class: "card-head" }, el("h3", { text: "Customer Pending Dues" })),
    !rep.customer_aging.length ? el("div", { class: "empty-state", style: "padding:26px" }, el("p", { style: "margin:0", text: "All invoices are settled!" }))
      : el("div", { class: "table-wrap" }, el("table", {},
          el("thead", {}, el("tr", {}, el("th", { text: "Customer" }), el("th", { class: "right", text: "Bills" }), el("th", { class: "right", text: "Overdue" }), el("th", { class: "right", text: "Due" }), el("th", { class: "right", text: "Action" }))),
          el("tbody", {}, rep.customer_aging.map((a) => el("tr", {},
            el("td", { class: "clickable", onClick: () => openCustomerLedgerModal(a.customer_id, a.customer_name) }, el("div", { class: "primary-cell", text: a.customer_name }), a.phone ? el("div", { class: "sub-cell", text: a.phone }) : null),
            el("td", { class: "right num", text: String(a.invoice_count) }),
            el("td", { class: "right num", style: a.overdue_cents > 0 ? "color:var(--danger);font-weight:600" : "color:var(--text-muted)", text: formatMoney(a.overdue_cents, cur) }),
            el("td", { class: "right num primary-cell", text: formatMoney(a.due_cents, cur) }),
            el("td", { class: "right" }, el("div", { class: "actions-group", style: "justify-content:flex-end" },
              el("button", { class: "btn btn-sm btn-ghost", text: "Ledger", onClick: () => openCustomerLedgerModal(a.customer_id, a.customer_name) }),
              waLink(reminderURL(a.customer_name, a.phone, a.due_cents, cur), { class: "btn btn-sm btn-wa", title: "Send WhatsApp reminder" }, icon("share", "icon-sm"), "Remind")
            ))
          )))
        ))
  );

  appEl.replaceChildren(
    el("div", { class: "kpi-grid-3" },
      el("div", { class: "kpi-card" }, el("div", { class: "kpi-label", text: "Net Sales" }), el("div", { class: "kpi-value num", text: formatMoney(rep.net_sales_cents, cur) }), el("div", { class: "kpi-meta", text: `${rep.invoice_count} bills · Credits ${formatMoney(rep.credit_notes_cents, cur)}` })),
      el("div", { class: "kpi-card" }, el("div", { class: "kpi-label", text: "Output GST" }), el("div", { class: "kpi-value num", text: formatMoney(rep.output_gst_cents, cur) }), el("div", { class: "kpi-meta", text: `CGST ${formatMoney(rep.output_cgst_cents, cur)} · SGST ${formatMoney(rep.output_sgst_cents, cur)}` })),
      el("div", { class: "kpi-card" }, el("div", { class: "kpi-label", text: "Expenses" }), el("div", { class: "kpi-value num", text: formatMoney(rep.expenses_cents, cur) }), el("div", { class: "kpi-meta", text: `${rep.expense_count} bills` })),
      el("div", { class: "kpi-card" }, el("div", { class: "kpi-label", text: "Input GST Credit (ITC)" }), el("div", { class: "kpi-value paid num", text: formatMoney(rep.input_gst_cents, cur) }), el("div", { class: "kpi-meta", text: "From supplier bills" })),
      el("div", { class: "kpi-card" }, el("div", { class: "kpi-label", text: "Net GST Payable" }), el("div", { class: `kpi-value num ${rep.net_gst_payable_cents > 0 ? "overdue" : "paid"}`, text: formatMoney(rep.net_gst_payable_cents, cur) }), el("div", { class: "kpi-meta", text: "Output − Credits − ITC" })),
      el("div", { class: "kpi-card" }, el("div", { class: "kpi-label", text: "Est. Profit (Excl. GST)" }), el("div", { class: `kpi-value num ${rep.estimated_profit_cents >= 0 ? "paid" : "overdue"}`, text: formatMoney(rep.estimated_profit_cents, cur) }), el("div", { class: "kpi-meta", text: "Taxable sales − expenses" }))
    ),
    slabCard,
    el("div", { class: "report-grid-2" }, topCard, agingCard)
  );
}

// ---------- Invoice / Quote Editor (Per-Tab Persistent State!) ----------

function renderInvoiceForm(defaultNewStatus = "draft", activeTab = null) {
  const existing = state.editingInvoice;
  const st = state.settings;
  const tab = activeTab || state.invoiceTabs.find((t) => t.id === state.activeTabId) || null;
  const savedDraft = tab?.draft || null;
  const issueDefault = savedDraft?.issue_date || (existing ? existing.issue_date : todayISO());
  const dueDefault = savedDraft?.due_date || (existing ? existing.due_date : addDaysISO(issueDefault, st.default_payment_terms_days));

  let priceMode = savedDraft?.price_mode || (existing ? (existing.price_mode || "exclusive") : (st.default_price_mode || "exclusive"));
  let taxType = savedDraft?.tax_type || (existing ? (existing.tax_type || "cgst_sgst") : (st.default_tax_type || "cgst_sgst"));
  let roundOff = savedDraft?.round_off !== undefined ? Boolean(savedDraft.round_off) : (existing ? existing.round_off_cents !== 0 : Boolean(st.round_off_default));

  const errBox = el("div", { class: "form-error hidden" });
  const topTotalVal = el("strong", { class: "num", text: formatMoney(0, existing ? existing.currency : st.default_currency) });

  const taxTypeSel = createSelect({
    value: taxType,
    style: "width:210px",
    options: TAX_TYPES.map(([val, label]) => ({ value: val, label })),
    onChange: (e) => { taxType = e.target.value; syncTaxUI(); renderItems(); persistDraft(); },
  });
  const posSel = stateSelectEl(savedDraft?.place_of_supply ?? (existing?.place_of_supply || st.state_code || ""), () => {
    if (st.state_code && posSel.value && taxType !== "none") {
      taxType = st.state_code === posSel.value ? "cgst_sgst" : "igst";
      taxTypeSel.value = taxType; syncTaxUI(); recalc();
    }
    persistDraft();
  });

  const customerSelect = createSelect({
    value: existing ? String(existing.customer_id) : "",
    placeholder: "Choose customer…",
    searchable: true,
    options: [],
    onChange: () => {
      const cust = state.customers.find((c) => c.id === Number(customerSelect.value));
      if (cust) {
        const sc = cust.state_code || (cust.tax_id && state.states[cust.tax_id.slice(0, 2)] ? cust.tax_id.slice(0, 2) : "");
        if (sc) { posSel.value = sc; if (st.state_code && taxType !== "none") { taxType = st.state_code === sc ? "cgst_sgst" : "igst"; taxTypeSel.value = taxType; syncTaxUI(); recalc(); } }
      }
      persistDraft();
    },
  });
  const populateCustomers = (selectedId) => {
    customerSelect.setOptions([
      { value: "", label: "Choose customer…" },
      ...state.customers.map((c) => ({ value: String(c.id), label: c.company ? `${c.name} (${c.company})` : c.name })),
    ], selectedId ? String(selectedId) : "");
  };
  populateCustomers(savedDraft?.customer_id ?? (existing ? existing.customer_id : ""));

  const numberIn = el("input", { class: "input num", value: savedDraft?.invoice_number ?? (existing ? existing.invoice_number : ""), placeholder: existing ? "" : (defaultNewStatus === "quote" ? `Auto (QT-${issueDefault.slice(0, 4)}-${String(st.next_quote_number || 1).padStart(4, "0")})` : `Auto (${st.invoice_prefix}-${issueDefault.slice(0, 4)}-${String(st.next_invoice_number).padStart(4, "0")})`), onInput: persistDraft });
  const currencySel = currencySelectEl(savedDraft?.currency || (existing ? existing.currency : st.default_currency), () => { recalc(); persistDraft(); });
  const issueIn = createDatePicker({ value: issueDefault, onChange: persistDraft });
  const dueIn = createDatePicker({ value: dueDefault, onChange: persistDraft });

  const modeExclBtn = el("button", { type: "button", class: "seg-btn", text: "Before GST", title: "GST is added on top of the price", onClick: () => { priceMode = "exclusive"; syncTaxUI(); recalc(); persistDraft(); } });
  const modeInclBtn = el("button", { type: "button", class: "seg-btn", text: "After GST", title: "GST is included inside the price", onClick: () => { priceMode = "inclusive"; syncTaxUI(); recalc(); persistDraft(); } });
  const roundChk = el("input", { type: "checkbox", checked: roundOff, onChange: () => { roundOff = roundChk.checked; recalc(); persistDraft(); } });
  const discountLabel = el("span", { class: "sub-cell", text: "Discount" });
  const discountIn = el("input", { class: "input totals-inline-input num", value: savedDraft?.discount ?? (existing ? centsToInput(existing.discount_cents) : "0.00"), onInput: () => { recalc(); persistDraft(); } });
  const notesIn = el("textarea", { class: "textarea", placeholder: "Bank/UPI details or thank-you note", onInput: persistDraft }, savedDraft?.notes ?? (existing ? existing.notes : st.default_notes));

  // Payment received at invoice creation (new invoices only)
  const canTakeInitPayment = !existing && defaultNewStatus !== "quote";
  let payMode = (canTakeInitPayment && savedDraft?.pay_mode) ? savedDraft.pay_mode : "unpaid"; // unpaid | full | partial
  let lastComputedTotal = 0;
  const payUnpaidBtn = el("button", { type: "button", class: "seg-btn", text: "Unpaid", onClick: () => { payMode = "unpaid"; syncPayUI(); persistDraft(); } });
  const payFullBtn = el("button", { type: "button", class: "seg-btn", text: "Full Paid", onClick: () => { payMode = "full"; syncPayUI(); persistDraft(); } });
  const payPartialBtn = el("button", { type: "button", class: "seg-btn", text: "Partial", onClick: () => { payMode = "partial"; if (!payAmountIn.value.trim() && lastComputedTotal > 0) payAmountIn.value = centsToInput(Math.round(lastComputedTotal / 2)); syncPayUI(); persistDraft(); } });
  const payAmountIn = el("input", { class: "input num", placeholder: "0.00", value: (canTakeInitPayment && savedDraft?.pay_amount) ? savedDraft.pay_amount : "", onInput: () => { recalcPayPreview(); persistDraft(); } });
  const payDateIn = createDatePicker({ value: (canTakeInitPayment && savedDraft?.pay_date) ? savedDraft.pay_date : issueDefault, onChange: persistDraft });
  const payMethodSel = createSelect({
    value: (canTakeInitPayment && savedDraft?.pay_method) ? savedDraft.pay_method : "upi",
    searchable: false,
    options: PAYMENT_METHODS.map(([val, label]) => ({ value: val, label })),
    onChange: persistDraft,
  });
  const payRefIn = el("input", { class: "input", placeholder: "UTR / Ref / cheque # (optional)", value: (canTakeInitPayment && savedDraft?.pay_ref) ? savedDraft.pay_ref : "", onInput: persistDraft });
  const payNoteIn = el("input", { class: "input", placeholder: "Optional note", value: (canTakeInitPayment && savedDraft?.pay_note) ? savedDraft.pay_note : "", onInput: persistDraft });
  const payFieldsWrap = el("div", { class: "editor-pay-fields hidden" },
    el("div", { class: "field" }, el("label", { text: "Amount Received" }), payAmountIn),
    el("div", { class: "field" }, el("label", { text: "Payment Method" }), payMethodSel),
    el("div", { class: "field" }, el("label", { text: "Payment Date" }), payDateIn),
    el("div", { class: "field" }, el("label", { text: "Reference / UTR" }), payRefIn),
    el("div", { class: "field full" }, el("label", { text: "Payment Note" }), payNoteIn)
  );
  const payPreviewWrap = el("div", { class: "hidden", style: "display:flex;flex-direction:column;gap:6px;margin-top:2px" });
  const primarySaveBtn = el("button", { class: "btn btn-primary", onClick: () => submitInvoice(payMode === "unpaid" ? "sent" : "sent") });

  function getInitPaymentCents() {
    if (!canTakeInitPayment || payMode === "unpaid") return 0;
    if (payMode === "full") return Math.max(0, lastComputedTotal);
    try { return Math.max(0, parseMoneyToCents(payAmountIn.value)); } catch { return 0; }
  }

  function recalcPayPreview() {
    if (!canTakeInitPayment) return;
    const cur = currentCurrency();
    if (payMode === "full") payAmountIn.value = lastComputedTotal > 0 ? centsToInput(lastComputedTotal) : "0.00";
    const paid = getInitPaymentCents();
    if (payMode === "unpaid" || paid <= 0) {
      payPreviewWrap.classList.add("hidden");
      payPreviewWrap.replaceChildren();
    } else {
      const bal = Math.max(0, lastComputedTotal - paid);
      payPreviewWrap.classList.remove("hidden");
      payPreviewWrap.replaceChildren(
        el("div", { class: "totals-row paid-preview" }, el("span", { text: "Paid Now" }), el("span", { class: "num", text: `−${formatMoney(paid, cur)}` })),
        el("div", { class: "totals-row bal-preview" }, el("span", { text: bal === 0 ? "Balance (Settled)" : "Balance Due" }), el("span", { class: "num", text: formatMoney(bal, cur) }))
      );
    }
  }

  function syncPayUI() {
    if (!canTakeInitPayment) return;
    payUnpaidBtn.classList.toggle("active", payMode === "unpaid");
    payFullBtn.classList.toggle("active", payMode === "full");
    payPartialBtn.classList.toggle("active", payMode === "partial");
    payFieldsWrap.classList.toggle("hidden", payMode === "unpaid");
    payAmountIn.disabled = payMode === "full";
    if (payMode === "full") {
      primarySaveBtn.className = "btn btn-success";
      primarySaveBtn.replaceChildren(icon("check", "icon-sm"), "Save & Mark Paid");
    } else if (payMode === "partial") {
      primarySaveBtn.className = "btn btn-primary";
      primarySaveBtn.replaceChildren(icon("wallet", "icon-sm"), "Save with Payment");
    } else {
      primarySaveBtn.className = "btn btn-primary";
      primarySaveBtn.replaceChildren(icon("send", "icon-sm"), "Save & Mark Sent");
    }
    recalcPayPreview();
  }

  let itemsState = savedDraft?.items?.length
    ? savedDraft.items.map((it) => ({ ...it }))
    : (existing && existing.items?.length
      ? existing.items.map((it) => ({ item_id: it.item_id || null, description: it.description, hsn_code: it.hsn_code || "", quantity: String(it.quantity), price: centsToInput(it.unit_price_cents), gst_rate: bpsToInput(it.gst_rate_bps) }))
      : [{ item_id: null, description: "", hsn_code: "", quantity: "1", price: "", gst_rate: bpsToInput(st.default_tax_rate_bps) }]);

  function updateTabLabel() {
    if (!tab) return;
    if (existing) {
      tab.title = `Edit ${existing.invoice_number}`;
    } else {
      const cust = state.customers.find((c) => c.id === Number(customerSelect.value));
      const base = defaultNewStatus === "quote" ? "New Quote" : "New Invoice";
      tab.title = cust ? `${base} · ${cust.name}` : base;
    }
    renderInvoiceTabs();
  }

  function persistDraft() {
    if (!tab) return;
    const hasContent = existing
      ? true
      : Boolean(customerSelect.value || numberIn.value.trim() || payMode !== "unpaid" || itemsState.some((it) => it.description.trim() || it.price.trim()));
    if (!hasContent) {
      tab.dirty = false;
      tab.draft = null;
    } else {
      tab.dirty = true;
      tab.draft = {
        savedAt: new Date().toISOString(),
        customer_id: customerSelect.value, invoice_number: numberIn.value, issue_date: issueIn.value, due_date: dueIn.value,
        place_of_supply: posSel.value, currency: currencySel.value, price_mode: priceMode, tax_type: taxType,
        discount: discountIn.value, round_off: roundOff, notes: notesIn.value, items: itemsState,
        pay_mode: canTakeInitPayment ? payMode : "unpaid",
        pay_amount: canTakeInitPayment ? payAmountIn.value : "",
        pay_method: canTakeInitPayment ? payMethodSel.value : "upi",
        pay_date: canTakeInitPayment ? payDateIn.value : issueDefault,
        pay_ref: canTakeInitPayment ? payRefIn.value : "",
        pay_note: canTakeInitPayment ? payNoteIn.value : "",
      };
    }
    updateTabLabel();
    saveTabs();
  }

  const itemsBody = el("tbody");
  const rateHeaderEl = el("th", { class: "right" });
  const subtotalEl = el("span", { class: "num" });
  const taxableRowEl = el("div", { class: "totals-row hidden" });
  const taxableEl = el("span", { class: "num" });
  taxableRowEl.append(el("span", { class: "sub-cell", text: "Taxable Value" }), taxableEl);
  const taxRowsWrap = el("div", { style: "display:flex;flex-direction:column;gap:8px" });
  const roundRowEl = el("div", { class: "totals-row hidden" });
  const roundValEl = el("span", { class: "num" });
  roundRowEl.append(el("span", { class: "sub-cell", text: "Round Off" }), roundValEl);
  const totalEl = el("span", { class: "num" });

  function currentCurrency() { const c = currencySel.value.trim().toUpperCase(); return c.length === 3 ? c : st.default_currency; }
  function syncTaxUI() {
    modeExclBtn.classList.toggle("active", priceMode === "exclusive"); modeInclBtn.classList.toggle("active", priceMode === "inclusive");
    rateHeaderEl.textContent = priceMode === "inclusive" ? "Price (After GST)" : "Price (Before GST)";
    discountLabel.textContent = priceMode === "inclusive" ? "Discount (on Final)" : "Discount (on Base)";
  }

  function recalc() {
    const cur = currentCurrency();
    let rawSubtotal = 0, grossBeforeDiscount = 0; const lineObjs = []; const rows = itemsBody.querySelectorAll("tr");
    itemsState.forEach((it, idx) => {
      const q = Number(it.quantity), qHund = Number.isFinite(q) && q > 0 ? Math.round(q * 100) : 0;
      let p = 0; try { p = parseMoneyToCents(it.price); } catch {}
      let bps = 0; if (taxType !== "none") { try { bps = parsePercentToBPS(it.gst_rate); } catch {} }
      const br = computeGSTBreakdown(roundDiv(qHund * p, 100), bps, priceMode);
      rawSubtotal += br.base; grossBeforeDiscount += br.total; lineObjs.push({ base: br.base, tax: br.tax, total: br.total, bps });
      const tr = rows[idx];
      if (tr) {
        const subCell = tr.querySelector(".line-breakdown"), totCell = tr.querySelector(".line-total");
        if (subCell) subCell.textContent = taxType === "none" ? "" : `Base ${formatMoney(br.base, cur)} + GST ${formatMoney(br.tax, cur)}`;
        if (totCell) totCell.textContent = formatMoney(br.total, cur);
      }
    });
    let discount = 0; try { discount = parseMoneyToCents(discountIn.value); } catch {}
    let taxable = rawSubtotal, totalTax = lineObjs.reduce((a, b) => a + b.tax, 0), totalFinal = lineObjs.reduce((a, b) => a + b.total, 0);
    if (discount > 0 && lineObjs.length > 0) {
      if (priceMode === "inclusive" && discount <= grossBeforeDiscount) {
        let rem = discount; taxable = 0; totalTax = 0; totalFinal = 0;
        lineObjs.forEach((l, i) => { const share = i === lineObjs.length - 1 ? rem : (grossBeforeDiscount > 0 ? Math.min(rem, l.total, roundDiv(l.total * discount, grossBeforeDiscount)) : 0); rem -= share; const br = computeGSTBreakdown(l.total - share, l.bps, "inclusive"); taxable += br.base; totalTax += br.tax; totalFinal += br.total; });
      } else if (priceMode === "exclusive" && discount <= rawSubtotal) {
        let rem = discount; taxable = 0; totalTax = 0; totalFinal = 0;
        lineObjs.forEach((l, i) => { const share = i === lineObjs.length - 1 ? rem : (rawSubtotal > 0 ? Math.min(rem, l.base, roundDiv(l.base * discount, rawSubtotal)) : 0); rem -= share; const br = computeGSTBreakdown(l.base - share, l.bps, "exclusive"); taxable += br.base; totalTax += br.tax; totalFinal += br.total; });
      }
    }
    let rOff = 0;
    if (roundOff) { const rounded = roundDiv(totalFinal, 100) * 100; rOff = rounded - totalFinal; totalFinal = rounded; }
    subtotalEl.textContent = formatMoney(rawSubtotal, cur);
    taxableRowEl.classList.toggle("hidden", !(discount > 0)); taxableEl.textContent = formatMoney(taxable, cur);
    roundRowEl.classList.toggle("hidden", !roundOff || rOff === 0);
    roundValEl.textContent = `${rOff >= 0 ? "+" : "−"}${formatMoney(Math.abs(rOff), cur)}`;
    if (taxType === "cgst_sgst") {
      const cgst = Math.floor(totalTax / 2);
      taxRowsWrap.replaceChildren(el("div", { class: "totals-row" }, el("span", { class: "sub-cell", text: "CGST" }), el("span", { class: "num", text: formatMoney(cgst, cur) })), el("div", { class: "totals-row" }, el("span", { class: "sub-cell", text: "SGST" }), el("span", { class: "num", text: formatMoney(totalTax - cgst, cur) })));
    } else if (taxType === "igst") taxRowsWrap.replaceChildren(el("div", { class: "totals-row" }, el("span", { class: "sub-cell", text: "IGST" }), el("span", { class: "num", text: formatMoney(totalTax, cur) })));
    else taxRowsWrap.replaceChildren();
    lastComputedTotal = totalFinal;
    const finalFmt = formatMoney(totalFinal, cur); totalEl.textContent = finalFmt; topTotalVal.textContent = finalFmt;
    recalcPayPreview();
  }

  function renderItems() {
    closeItemAutocomplete();
    itemsBody.replaceChildren(...itemsState.map((it, idx) => {
      const pickItem = (item) => {
        it.item_id = item.id;
        it.description = item.description ? `${item.name} — ${item.description}` : item.name;
        it.hsn_code = item.hsn_code || "";
        it.price = centsToInput(priceMode === "inclusive" ? item.final_price_cents : item.base_price_cents);
        it.gst_rate = bpsToInput(item.gst_rate_bps);
        renderItems();
        persistDraft();
      };
      const nameIn = el("input", {
        class: "input",
        autocomplete: "off",
        placeholder: state.items.length ? "Search saved items or type new item…" : "Type item name…",
        value: it.description,
        onFocus: (e) => {
          openItemAutocomplete(e.target, () => state.items, () => priceMode, currentCurrency, pickItem);
        },
        onInput: (e) => {
          it.description = e.target.value;
          it.item_id = null;
          if (activeItemMenu && activeItemMenu.input === e.target) activeItemMenu.render();
          else openItemAutocomplete(e.target, () => state.items, () => priceMode, currentCurrency, pickItem);
          persistDraft();
        },
        onKeyDown: (e) => {
          if (!activeItemMenu || activeItemMenu.input !== e.target) return;
          if (e.key === "ArrowDown") { e.preventDefault(); activeItemMenu.move(1); }
          else if (e.key === "ArrowUp") { e.preventDefault(); activeItemMenu.move(-1); }
          else if (e.key === "Enter" && activeItemMenu.pick()) { e.preventDefault(); }
          else if (e.key === "Escape") { e.preventDefault(); closeItemAutocomplete(); }
        },
        onBlur: () => {
          setTimeout(() => { if (activeItemMenu && activeItemMenu.input === nameIn) closeItemAutocomplete(); }, 120);
        },
      });
      return el("tr", {},
        el("td", {},
          el("div", { class: "item-ac-wrap" }, nameIn),
          el("input", { class: "input num", style: "margin-top:6px;height:28px;font-size:12px;max-width:150px", placeholder: "HSN/SAC", value: it.hsn_code, onInput: (e) => { it.hsn_code = e.target.value; persistDraft(); } })
        ),
        el("td", { style: "width:90px" }, el("input", { class: "input num right", type: "number", min: "0.01", step: "0.01", value: it.quantity, onInput: (e) => { it.quantity = e.target.value; recalc(); persistDraft(); } })),
        el("td", { style: "width:140px" }, el("input", { class: "input num right", placeholder: "0.00", value: it.price, onInput: (e) => { it.price = e.target.value; recalc(); persistDraft(); } })),
        el("td", { style: "width:96px" }, gstRateSelectEl(it.gst_rate, taxType === "none", (e) => { it.gst_rate = e.target.value; recalc(); persistDraft(); })),
        el("td", { class: "right", style: "width:180px;padding-top:16px" }, el("div", { class: "num line-total", style: "font-weight:700;font-size:14.5px" }), el("div", { class: "line-breakdown num" })),
        el("td", { style: "width:38px;padding-top:12px", class: "right" }, itemsState.length > 1 ? el("button", { class: "btn btn-ghost btn-sm", text: "✕", onClick: () => { itemsState.splice(idx, 1); renderItems(); persistDraft(); } }) : null)
      );
    }));
    recalc();
  }

  let submitting = false;
  async function submitInvoice(targetStatus) {
    if (submitting) return; submitting = true; errBox.classList.add("hidden");
    try {
      const custId = Number(customerSelect.value);
      if (!custId) throw new Error("Please select a customer.");
      const items = itemsState.map((it, idx) => {
        if (!it.description.trim()) throw new Error(`Row ${idx + 1} needs a name.`);
        const qty = Number(it.quantity); if (!Number.isFinite(qty) || qty <= 0) throw new Error(`Row ${idx + 1} needs a positive quantity.`);
        return { item_id: it.item_id || null, description: it.description.trim(), hsn_code: it.hsn_code.trim(), quantity: qty, unit_price_cents: parseMoneyToCents(it.price), gst_rate_bps: taxType === "none" ? 0 : parsePercentToBPS(it.gst_rate) };
      });
      const payload = {
        invoice_number: numberIn.value.trim(), customer_id: custId, currency: currencySel.value.trim().toUpperCase(),
        price_mode: priceMode, tax_type: taxType, place_of_supply: posSel.value,
        issue_date: issueIn.value, due_date: dueIn.value, discount_cents: parseMoneyToCents(discountIn.value),
        tax_rate_bps: 0, round_off: roundOff, notes: notesIn.value, items,
      };
      if (!existing) {
        payload.status = targetStatus;
        if (canTakeInitPayment && targetStatus !== "quote" && payMode !== "unpaid") {
          const paidCents = payMode === "full" ? Math.max(0, lastComputedTotal) : parseMoneyToCents(payAmountIn.value);
          if (paidCents <= 0) throw new Error("Enter a payment amount greater than zero, or choose Unpaid.");
          if (paidCents > lastComputedTotal) throw new Error("Payment amount cannot exceed the invoice total.");
          payload.initial_payment = {
            amount_cents: paidCents,
            paid_at: payDateIn.value || issueIn.value,
            method: payMethodSel.value,
            reference: payRefIn.value.trim(),
            note: payNoteIn.value.trim(),
          };
        }
      }
      const saved = existing ? await api(`/api/invoices/${existing.id}`, { method: "PUT", body: JSON.stringify(payload) }) : await api("/api/invoices", { method: "POST", body: JSON.stringify(payload) });
      if (tab) {
        tab.kind = "view";
        tab.invoiceId = saved.id;
        tab.title = saved.invoice_number;
        tab.dirty = false;
        tab.draft = null;
        state.invoiceTabs = state.invoiceTabs.filter((t) => t.id === tab.id || t.invoiceId !== saved.id);
        state.activeTabId = tab.id;
        saveTabs();
      }
      const createdMsg = targetStatus === "quote"
        ? "Quote created"
        : saved.status === "paid"
          ? "Invoice created & marked paid"
          : payload.initial_payment
            ? "Invoice created with payment"
            : "Invoice created";
      toast(existing ? "Saved changes" : createdMsg, "success");
      navigate(`#/invoices/${saved.id}`);
    } catch (e) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); errBox.classList.remove("hidden"); }
    finally { submitting = false; }
  }

  setHeader(
    existing ? `Edit ${existing.invoice_number}` : (defaultNewStatus === "quote" ? "New Estimate / Quote" : "New GST Invoice"),
    existing ? "Changes recalculate totals automatically · saved in this tab" : "Saved automatically in this tab — open another tab with +",
    el("button", { class: "btn btn-ghost", onClick: () => navigate(existing ? `#/invoices/${existing.id}` : "#/invoices") }, icon("arrowLeft", "icon-sm"), "Back"),
    tab?.dirty ? el("button", { class: "btn btn-ghost", text: "Discard", onClick: () => {
      if (!confirm("Discard unsaved changes in this tab?")) return;
      tab.dirty = false; tab.draft = null; saveTabs();
      if (existing) navigate(`#/invoices/${existing.id}`);
      else { renderInvoiceForm(defaultNewStatus, tab); renderInvoiceTabs(); }
    }}) : null,
    el("span", { class: "editor-total-pill" }, "Total:", topTotalVal),
    existing
      ? el("button", { class: "btn btn-primary", onClick: () => submitInvoice() }, icon("check", "icon-sm"), "Save Changes")
      : [
          el("button", { class: "btn", text: "Save Quote", onClick: () => submitInvoice("quote") }),
          el("button", { class: "btn", text: "Save Draft", onClick: () => submitInvoice("draft") }),
          primarySaveBtn,
        ]
  );

  setChildren(appEl,
    el("div", { class: "card card-pad" },
      errBox,
      el("div", { class: "section-block" },
        el("h3", { class: "section-title", text: "Bill To & Dates" }),
        el("div", { class: "form-grid" },
          el("div", { class: "field" }, el("label", { text: "Customer *" }), el("div", { class: "field-row" }, customerSelect, el("button", { class: "btn", type: "button", onClick: () => openCustomerModal(null, (saved) => { state.customers.push(saved); populateCustomers(saved.id); persistDraft(); }) }, icon("plus", "icon-sm"), "New"))),
          el("div", { class: "field" }, el("label", { text: "Document Number" }), numberIn)
        ),
        el("div", { class: "form-grid-3", style: "margin-top:14px" },
          el("div", { class: "field" }, el("label", { text: "Issue Date" }), issueIn),
          el("div", { class: "field" }, el("label", { text: "Due Date" }), dueIn),
          el("div", { class: "field" }, el("label", { text: "Place of Supply" }), posSel)
        )
      ),
      el("div", { class: "section-block" },
        el("h3", { class: "section-title", text: "GST Pricing" }),
        el("div", { class: "pricing-mode-bar" },
          el("div", { class: "field" }, el("label", { text: "Price Mode" }), el("div", { class: "seg-group" }, modeExclBtn, modeInclBtn)),
          el("div", { class: "field-row" }, el("div", { class: "field" }, el("label", { text: "Tax Type" }), taxTypeSel), el("div", { class: "field", style: "width:104px" }, el("label", { text: "Currency" }), currencySel))
        )
      ),
      el("div", { class: "section-block" },
        el("div", { class: "items-sec-head" },
          el("h3", { class: "section-title", text: "Items" }),
          el("button", { class: "btn btn-sm", type: "button", onClick: () => openBulkImportModal("invoice", (imported) => {
            const converted = imported.map((it) => { const br = computeGSTBreakdown(it.price_cents, it.gst_rate_bps, it.price_mode); return { item_id: null, description: it.description, hsn_code: it.hsn_code || "", quantity: String(it.quantity), price: centsToInput(priceMode === "inclusive" ? br.total : br.base), gst_rate: bpsToInput(it.gst_rate_bps) }; });
            if (itemsState.length === 1 && !itemsState[0].description.trim() && !itemsState[0].price.trim()) itemsState.splice(0, 1, ...converted); else itemsState.push(...converted);
            renderItems(); persistDraft();
          }) }, icon("upload", "icon-sm"), "Import Excel / PDF")
        ),
        el("div", { class: "table-wrap" }, el("table", { class: "editor-items-table" },
          el("thead", {}, el("tr", {}, el("th", { text: "Item" }), el("th", { class: "right", text: "Qty" }), rateHeaderEl, el("th", { class: "right", text: "GST %" }), el("th", { class: "right", text: "Line Total" }), el("th", {}))),
          itemsBody
        )),
        el("button", { class: "btn btn-sm", style: "margin-top:12px", onClick: () => { itemsState.push({ item_id: null, description: "", hsn_code: "", quantity: "1", price: "", gst_rate: bpsToInput(st.default_tax_rate_bps) }); renderItems(); } }, icon("plus", "icon-sm"), "Add row")
      ),
      el("div", { class: "editor-footer" },
        el("div", { class: "editor-left-stack" },
          canTakeInitPayment ? el("div", { class: "editor-pay-box" },
            el("div", { class: "editor-pay-head" },
              el("label", { text: "Payment Status" }),
              el("div", { class: "seg-group" }, payUnpaidBtn, payFullBtn, payPartialBtn)
            ),
            payFieldsWrap
          ) : null,
          el("div", { class: "field" }, el("label", { text: "Notes / Payment Info" }), notesIn)
        ),
        el("div", { class: "totals-box" },
          el("div", { class: "totals-row" }, el("span", { class: "sub-cell", text: "Subtotal (Before GST)" }), subtotalEl),
          el("div", { class: "totals-row" }, discountLabel, discountIn),
          taxableRowEl, taxRowsWrap, roundRowEl,
          el("label", { class: "roundoff-toggle", title: "Round off to nearest ₹1" }, roundChk, "Round off"),
          el("div", { class: "totals-row grand" }, el("span", { text: "Grand Total" }), totalEl),
          payPreviewWrap
        )
      )
    )
  );
  syncTaxUI(); syncPayUI(); renderItems();
}

// ---------- Invoice Detail & A4 PDF Print View ----------

function buildTaxSlabSummary(inv) {
  if (inv.tax_type === "none" || !inv.items?.length) return null;
  const groups = new Map();
  for (const it of inv.items) {
    const rate = Number(it.gst_rate_bps) || 0;
    const prev = groups.get(rate) || { rate, taxable: 0, tax: 0 };
    prev.taxable += Number(it.taxable_cents) || 0; prev.tax += Number(it.tax_cents) || 0;
    groups.set(rate, prev);
  }
  const rows = [...groups.values()].sort((a, b) => a.rate - b.rate);
  if (!rows.some((r) => r.tax > 0)) return null;
  const isSplit = inv.tax_type === "cgst_sgst";
  return el("div", { class: "hsn-summary" }, el("table", {},
    el("thead", {}, el("tr", {}, el("th", { text: "GST Slab" }), el("th", { class: "right", text: "Taxable" }), isSplit ? [el("th", { class: "right", text: "CGST" }), el("th", { class: "right", text: "SGST" })] : el("th", { class: "right", text: "IGST" }), el("th", { class: "right", text: "Total Tax" }))),
    el("tbody", {}, rows.map((r) => {
      const cgst = Math.floor(r.tax / 2);
      return el("tr", {}, el("td", { class: "num", text: `${bpsToInput(r.rate)}%` }), el("td", { class: "right num", text: formatMoney(r.taxable, inv.currency) }), isSplit ? [el("td", { class: "right num", text: formatMoney(cgst, inv.currency) }), el("td", { class: "right num", text: formatMoney(r.tax - cgst, inv.currency) })] : el("td", { class: "right num", text: formatMoney(r.tax, inv.currency) }), el("td", { class: "right num", style: "font-weight:600", text: formatMoney(r.tax, inv.currency) }));
    }))
  ));
}

function shareURLs(inv, st) {
  const cust = inv.customer || {};
  const label = inv.status === "quote" ? "Estimate" : "Invoice";
  const amt = inv.status === "paid" ? formatMoney(inv.total_cents, inv.currency) : formatMoney(inv.balance_due_cents, inv.currency);
  const lines = [`Hello ${cust.name || ""},`, `Here is ${label} ${inv.invoice_number} from ${st.business_name}.`, `Amount: ${amt}`, `Due date: ${formatDate(inv.due_date)}`];
  if (st.upi_id && inv.status !== "paid" && inv.status !== "quote") lines.push(`UPI ID: ${st.upi_id}`);
  lines.push("Thank you!");
  const text = lines.join("\n");
  const digits = String(cust.phone || "").replace(/\D/g, "");
  const waNum = digits.length === 10 ? "91" + digits : digits;
  return {
    wa: waNum ? `https://wa.me/${waNum}?text=${encodeURIComponent(text)}` : `https://wa.me/?text=${encodeURIComponent(text)}`,
    mail: `mailto:${encodeURIComponent(cust.email || "")}?subject=${encodeURIComponent(`${label} ${inv.invoice_number} from ${st.business_name}`)}&body=${encodeURIComponent(text)}`,
  };
}

function renderInvoiceDetail() {
  const inv = state.activeInvoice;
  const st = state.settings;
  const cust = inv.customer || {};
  const share = shareURLs(inv, st);

  const statusAction = async (status, msg) => {
    try { state.activeInvoice = await api(`/api/invoices/${inv.id}/status`, { method: "POST", body: JSON.stringify({ status }) }); toast(msg, "success"); renderInvoiceDetail(); }
    catch (e) { toast(e.message, "error"); }
  };

  const moreEntries = [
    { icon: "mail", label: "Send Email (PDF)", onClick: () => openEmailInvoiceModal(inv, share.mail) },
    { icon: "mail", label: "Open in Mail App", href: share.mail },
    { icon: "sheet", label: "Customer Ledger", onClick: () => openCustomerLedgerModal(inv.customer_id, inv.customer_name) },
    { icon: "copy", label: "Duplicate", onClick: async () => { try { const copy = await api(`/api/invoices/${inv.id}/duplicate`, { method: "POST" }); toast(`Created ${copy.invoice_number}`, "success"); navigate(`#/invoices/${copy.id}`); } catch (e) { toast(e.message, "error"); } } },
  ];
  if (inv.status !== "quote" && inv.status !== "void") moreEntries.push({ icon: "refund", label: "Issue Credit Note", onClick: () => openCreditNoteModal(inv) });
  if ((inv.status === "sent" || inv.status === "draft") && inv.amount_paid_cents === 0) moreEntries.push({ icon: "alert", label: "Void Invoice", onClick: () => statusAction("void", "Invoice voided") });
  if (inv.status === "void") moreEntries.push({ icon: "edit", label: "Reopen as Draft", onClick: () => statusAction("draft", "Reopened as draft") });
  moreEntries.push({ icon: "trash", label: "Delete", onClick: async () => { if (!confirm(`Permanently delete ${inv.invoice_number}?`)) return; try { await api(`/api/invoices/${inv.id}`, { method: "DELETE" }); removeTabByInvoiceId(inv.id); toast("Deleted", "success"); navigate(inv.status === "quote" ? "#/quotes" : "#/invoices"); } catch (e) { toast(e.message, "error"); } } });

  const actions = [
    el("button", { class: "btn btn-ghost", onClick: () => navigate(inv.status === "quote" ? "#/quotes" : "#/invoices") }, icon("arrowLeft", "icon-sm"), "Back"),
    el("a", { class: "btn", href: `/api/invoices/${inv.id}/pdf`, download: `${inv.invoice_number}.pdf`, title: "Download PDF file directly" }, icon("download", "icon-sm"), "PDF"),
    el("button", { class: "btn btn-primary", onClick: () => window.print() }, icon("printer", "icon-sm"), "Print"),
    el("button", { class: "btn", onClick: () => openEmailInvoiceModal(inv, share.mail), title: "Send invoice PDF by email" }, icon("mail", "icon-sm"), "Email"),
    el("a", {
      class: "btn btn-wa",
      href: share.wa,
      target: "_blank",
      rel: "noopener",
      title: "Save PDF to Downloads and open WhatsApp in browser",
      onClick: async (e) => {
        e.preventDefault();
        try {
          const saved = await api(`/api/invoices/${inv.id}/save-pdf`, { method: "POST" });
          toast(`Saved ${saved.filename} to Downloads — attach it in WhatsApp`, "success");
        } catch (err) {
          toast(`PDF save skipped (${err.message}); opening WhatsApp`, "info");
        }
        openExternalURL(share.wa);
      },
    }, icon("share", "icon-sm"), "WhatsApp"),
    el("button", { class: "btn", onClick: () => navigate(`#/invoices/${inv.id}/edit`) }, icon("edit", "icon-sm"), "Edit"),
  ];
  if (inv.status === "quote") actions.push(el("button", { class: "btn btn-success", onClick: async () => { if (!confirm(`Convert quote ${inv.invoice_number} to a Tax Invoice?`)) return; try { state.activeInvoice = await api(`/api/invoices/${inv.id}/convert`, { method: "POST" }); upsertInvoiceTab(state.activeInvoice, "view"); renderInvoiceTabs(); toast(`Converted to ${state.activeInvoice.invoice_number}`, "success"); renderInvoiceDetail(); } catch (e) { toast(e.message, "error"); } } }, icon("check", "icon-sm"), "Convert"));
  if (inv.status === "draft") actions.push(el("button", { class: "btn", onClick: () => statusAction("sent", "Marked sent") }, icon("send", "icon-sm"), "Mark Sent"));
  if (inv.status === "draft" || inv.status === "sent") {
    actions.push(el("button", { class: "btn", onClick: () => openPaymentModal(inv) }, icon("wallet", "icon-sm"), "Payment"));
    actions.push(el("button", { class: "btn btn-success", onClick: () => statusAction("paid", "Marked paid") }, icon("check", "icon-sm"), "Mark Paid"));
  }
  actions.push(makeDropdown("More", "more", moreEntries));

  setHeader(inv.invoice_number, `${inv.customer_name} · ${formatMoney(inv.total_cents, inv.currency)}`, ...actions);

  const gstRows = [];
  if (inv.tax_type === "cgst_sgst" && inv.tax_cents > 0) {
    gstRows.push(el("div", { class: "t-row" }, el("span", { text: inv.tax_rate_bps > 0 ? `CGST (${bpsToInput(inv.tax_rate_bps / 2)}%)` : "CGST" }), el("span", { class: "num", text: formatMoney(inv.cgst_cents, inv.currency) })), el("div", { class: "t-row" }, el("span", { text: inv.tax_rate_bps > 0 ? `SGST (${bpsToInput(inv.tax_rate_bps / 2)}%)` : "SGST" }), el("span", { class: "num", text: formatMoney(inv.sgst_cents, inv.currency) })));
  } else if (inv.tax_type === "igst" && inv.tax_cents > 0) {
    gstRows.push(el("div", { class: "t-row" }, el("span", { text: inv.tax_rate_bps > 0 ? `IGST (${bpsToInput(inv.tax_rate_bps)}%)` : "IGST" }), el("span", { class: "num", text: formatMoney(inv.igst_cents, inv.currency) })));
  }
  const showQR = st.upi_id && inv.currency === "INR" && inv.balance_due_cents > 0 && inv.status !== "void" && inv.status !== "paid" && inv.status !== "quote";
  const amountStateClass = inv.status === "paid" ? "is-paid" : inv.is_overdue ? "is-overdue" : "";
  const docLabel = inv.status === "quote" ? "Estimate / Quote" : inv.tax_type === "none" ? "Invoice" : "Tax Invoice";
  const statusTag = inv.status === "paid"
    ? el("span", { class: "sheet-status is-paid", text: "PAID" })
    : inv.is_overdue
      ? el("span", { class: "sheet-status is-overdue", text: "OVERDUE" })
      : inv.status === "void"
        ? el("span", { class: "sheet-status is-void", text: "VOID" })
        : inv.status === "quote"
          ? el("span", { class: "sheet-status is-quote", text: "QUOTE" })
          : null;

  const sheet = el("article", { class: "invoice-sheet" },
    el("div", { class: "sheet-accent-bar" }),
    el("div", { class: "sheet-inner" },
      el("div", { class: "sheet-top" },
        el("div", { class: "sheet-brand" },
          st.has_logo
            ? el("img", { class: "sheet-logo-img", src: assetURL(`/api/settings/asset/logo?v=${state.assetRev}`), alt: st.business_name })
            : el("div", { class: "sheet-monogram", text: monogram(st.business_name) }),
          el("div", { class: "sheet-business" },
            el("h2", { text: st.business_name }),
            el("div", { class: "sheet-contact" },
              st.business_address ? el("div", { class: "pre-line", text: st.business_address }) : null,
              [st.business_phone, st.business_email].filter(Boolean).length ? el("div", { text: [st.business_phone, st.business_email].filter(Boolean).join("  ·  ") }) : null
            ),
            st.tax_id ? el("div", { class: "sheet-gstin", text: `GSTIN  ${st.tax_id}` }) : null
          )
        ),
        el("div", { class: "sheet-meta" },
          el("div", { class: "sheet-doc-type" }, docLabel, statusTag),
          el("div", { class: "sheet-inv-num num", text: inv.invoice_number })
        )
      ),
      el("div", { class: "sheet-info-band" },
        el("div", { class: "sheet-bill-col" },
          el("div", { class: "sheet-label", text: "Bill To" }),
          el("div", { class: "sheet-cust-name", text: cust.name || inv.customer_name }),
          cust.company ? el("div", { class: "sheet-cust-company", text: cust.company }) : null,
          el("div", { class: "sheet-contact", style: "margin-top:3px" },
            cust.address ? el("div", { class: "pre-line", text: cust.address }) : null,
            [cust.phone, cust.email].filter(Boolean).length ? el("div", { text: [cust.phone, cust.email].filter(Boolean).join("  ·  ") }) : null
          ),
          cust.tax_id ? el("div", { class: "sheet-gstin", text: `GSTIN  ${cust.tax_id}` }) : null
        ),
        el("div", { class: "sheet-dates-col" },
          el("div", { class: "sheet-label", text: "Details" }),
          el("div", { class: "sheet-meta-grid" },
            el("span", { text: "Issue Date" }), el("span", { text: formatDate(inv.issue_date) }),
            el("span", { text: inv.status === "quote" ? "Valid Until" : "Due Date" }), el("span", { text: formatDate(inv.due_date) }),
            inv.place_of_supply ? [el("span", { text: "Place of Supply" }), el("span", { text: stateLabel(inv.place_of_supply) })] : null,
            inv.tax_type !== "none" ? [el("span", { text: "Tax Mode" }), el("span", { text: inv.price_mode === "inclusive" ? "GST Inclusive" : "GST Exclusive" })] : null
          )
        ),
        el("div", { class: `sheet-amount-col ${amountStateClass}` },
          el("div", { class: "sheet-label", text: inv.status === "paid" ? "Amount Paid" : inv.status === "quote" ? "Estimated Total" : inv.status === "void" ? "Voided" : inv.amount_paid_cents > 0 || inv.credited_cents > 0 ? "Balance Due" : "Amount Due" }),
          el("div", { class: "sheet-amount-val num", text: formatMoney(inv.status === "paid" || inv.status === "quote" ? inv.total_cents : inv.balance_due_cents, inv.currency) }),
          el("div", { class: "sheet-amount-sub", text: inv.status === "paid" ? "Settled in full" : `Due ${formatDate(inv.due_date)}` })
        )
      ),
      el("div", { class: "sheet-table" }, el("table", {},
        el("thead", {}, el("tr", {},
          el("th", { style: "width:28px", class: "center", text: "#" }),
          el("th", { text: "Description" }),
          el("th", { style: "width:76px", text: "HSN/SAC" }),
          el("th", { style: "width:54px", class: "right", text: "Qty" }),
          el("th", { style: "width:92px", class: "right", text: inv.price_mode === "inclusive" ? "Rate (Incl.)" : "Rate" }),
          el("th", { style: "width:92px", class: "right", text: "Taxable" }),
          el("th", { style: "width:82px", class: "right", text: "GST" }),
          el("th", { style: "width:98px", class: "right", text: "Amount" })
        )),
        el("tbody", {}, (inv.items || []).map((it, idx) => el("tr", {},
          el("td", { class: "center num sheet-muted", text: String(idx + 1) }),
          el("td", { class: "sheet-item-desc", text: it.description }),
          el("td", { class: "num sheet-muted", text: it.hsn_code || "—" }),
          el("td", { class: "right num", text: String(it.quantity) }),
          el("td", { class: "right num", text: formatMoney(it.unit_price_cents, inv.currency) }),
          el("td", { class: "right num", text: formatMoney(it.taxable_cents, inv.currency) }),
          el("td", { class: "right num sheet-gst-cell" },
            it.gst_rate_bps > 0
              ? [el("div", { text: formatMoney(it.tax_cents, inv.currency) }), el("div", { class: "sheet-rate-sub", text: `${bpsToInput(it.gst_rate_bps)}%` })]
              : "—"
          ),
          el("td", { class: "right num sheet-line-amt", text: formatMoney(it.line_total_cents, inv.currency) })
        )))
      )),
      el("div", { class: "sheet-bottom" },
        el("div", { class: "sheet-left-col" },
          el("div", { class: "sheet-words" },
            el("div", { class: "sheet-label", style: "margin-bottom:3px", text: "Amount in Words" }),
            el("div", { class: "sheet-words-val", text: amountInWords(inv.total_cents, inv.currency) })
          ),
          buildTaxSlabSummary(inv),
          showQR ? el("div", { class: "sheet-pay-block" },
            el("img", { src: assetURL(`/api/invoices/${inv.id}/upi-qr.png?v=${inv.balance_due_cents}`), alt: "UPI QR" }),
            el("div", { class: "sheet-pay-info" },
              el("div", { class: "sheet-label", style: "margin-bottom:3px", text: "Pay via UPI" }),
              el("div", { class: "sheet-upi-id num", text: st.upi_id }),
              el("div", { class: "sheet-contact num", text: `Amount: ${formatMoney(inv.balance_due_cents, inv.currency)}` }),
              st.bank_details ? el("div", { class: "pre-line sheet-bank-inline", text: st.bank_details }) : null
            )
          ) : (st.bank_details ? el("div", { class: "sheet-notes-block" },
            el("div", { class: "sheet-label", style: "margin-bottom:3px", text: "Bank Details" }),
            el("div", { class: "pre-line sheet-contact", text: st.bank_details })
          ) : null),
          inv.notes ? el("div", { class: "sheet-notes-block" },
            el("div", { class: "sheet-label", style: "margin-bottom:3px", text: "Notes" }),
            el("div", { class: "pre-line sheet-contact", text: inv.notes })
          ) : null
        ),
        el("div", { class: "sheet-totals" },
          el("div", { class: "sheet-totals-rows" },
            el("div", { class: "t-row" }, el("span", { text: "Subtotal" }), el("span", { class: "num", text: formatMoney(inv.subtotal_cents, inv.currency) })),
            inv.discount_cents > 0 ? [
              el("div", { class: "t-row" }, el("span", { text: "Discount" }), el("span", { class: "num", text: `−${formatMoney(inv.discount_cents, inv.currency)}` })),
              el("div", { class: "t-row t-substrong" }, el("span", { text: "Taxable Value" }), el("span", { class: "num", text: formatMoney(inv.taxable_cents, inv.currency) })),
            ] : null,
            gstRows,
            inv.round_off_cents !== 0 ? el("div", { class: "t-row" }, el("span", { text: "Round Off" }), el("span", { class: "num", text: `${inv.round_off_cents > 0 ? "+" : "−"}${formatMoney(Math.abs(inv.round_off_cents), inv.currency)}` })) : null
          ),
          el("div", { class: "sheet-grand-row" },
            el("span", { text: "Grand Total" }),
            el("span", { class: "num", text: formatMoney(inv.total_cents, inv.currency) })
          ),
          inv.amount_paid_cents > 0 || inv.credited_cents > 0 ? el("div", { class: "sheet-paid-rows" },
            inv.amount_paid_cents > 0 ? el("div", { class: "t-row" }, el("span", { text: "Amount Paid" }), el("span", { class: "num is-paid", text: `−${formatMoney(inv.amount_paid_cents, inv.currency)}` })) : null,
            inv.credited_cents > 0 ? el("div", { class: "t-row" }, el("span", { text: "Credit Notes" }), el("span", { class: "num", text: `−${formatMoney(inv.credited_cents, inv.currency)}` })) : null,
            el("div", { class: "t-row bal-row" }, el("span", { text: "Balance Due" }), el("span", { class: "num", text: formatMoney(inv.balance_due_cents, inv.currency) }))
          ) : null
        )
      ),
      el("div", { class: "sheet-sign-row" },
        el("div", { class: "sheet-footer-note" },
          el("div", { text: `Thank you for your business — ${st.business_name}.` }),
          el("div", { text: "This is a computer-generated invoice and does not require a physical stamp." })
        ),
        el("div", { class: "sheet-sign" },
          st.has_signature ? el("img", { class: "sheet-sig-img", src: assetURL(`/api/settings/asset/signature?v=${state.assetRev}`), alt: "Signature" }) : el("div", { class: "sheet-sign-line" }),
          el("div", { class: "sheet-sign-label", text: `For ${st.business_name}` }),
          el("div", { class: "sheet-sign-sub", text: "Authorised Signatory" })
        )
      )
    )
  );

  const settled = inv.amount_paid_cents + inv.credited_cents;
  const pctPaid = inv.total_cents > 0 ? Math.min(100, Math.round((settled / inv.total_cents) * 100)) : 0;
  const paymentsCard = inv.status === "quote" ? null : el("section", { class: "card payments-card no-print" },
    el("div", { class: "card-head" }, el("h3", { text: `Payments (${(inv.payments || []).length})` }), inv.status !== "void" && inv.balance_due_cents > 0 ? el("button", { class: "btn btn-sm btn-primary", onClick: () => openPaymentModal(inv) }, icon("plus", "icon-sm"), "Record Payment") : null),
    inv.total_cents > 0 && inv.status !== "void" ? el("div", { class: "progress-wrap" }, el("div", { class: "progress-meta" }, el("span", { text: `${pctPaid}% settled` }), el("span", { class: "num", style: "font-weight:600", text: `Remaining: ${formatMoney(inv.balance_due_cents, inv.currency)}` })), el("div", { class: "progress-track" }, el("div", { class: "progress-fill", style: `width:${pctPaid}%` }))) : null,
    (inv.payments || []).length === 0 ? el("div", { class: "empty-state", style: "padding:22px" }, el("p", { style: "margin:0", text: "No payments recorded yet." }))
      : el("div", { class: "table-wrap" }, el("table", {}, el("thead", {}, el("tr", {}, el("th", { text: "Date" }), el("th", { text: "Method" }), el("th", { text: "Reference / Note" }), el("th", { class: "right", text: "Amount" }), el("th", {}))),
          el("tbody", {}, inv.payments.map((p) => el("tr", {},
            el("td", { text: formatDate(p.paid_at) }),
            el("td", { text: methodLabel(p.method) }),
            el("td", { text: [p.reference, p.note].filter(Boolean).join(" · ") || "—" }),
            el("td", { class: "right num primary-cell", text: formatMoney(p.amount_cents, inv.currency) }),
            el("td", { class: "right", style: "width:165px" }, el("div", { class: "actions-group", style: "justify-content:flex-end" },
              el("button", { class: "btn btn-sm", type: "button", onClick: () => openPaymentReceiptModal(inv, p) }, icon("printer", "icon-sm"), "Receipt"),
              el("button", { class: "btn btn-sm btn-ghost", text: "Remove", onClick: async () => { if (!confirm("Remove this payment?")) return; try { state.activeInvoice = await api(`/api/invoices/${inv.id}/payments/${p.id}`, { method: "DELETE" }); toast("Payment removed", "success"); renderInvoiceDetail(); } catch (e) { toast(e.message, "error"); } } })
            ))
          )))
        ))
  );

  const creditCard = (inv.credit_notes || []).length === 0 ? null : el("section", { class: "card payments-card no-print" },
    el("div", { class: "card-head" }, el("h3", { text: `Credit Notes (${inv.credit_notes.length})` })),
    el("div", { class: "table-wrap" }, el("table", {}, el("thead", {}, el("tr", {}, el("th", { text: "Credit Note #" }), el("th", { text: "Date" }), el("th", { text: "Reason" }), el("th", { class: "right", text: "Amount" }), el("th", {}))),
      el("tbody", {}, inv.credit_notes.map((cn) => el("tr", {}, el("td", { class: "num primary-cell", text: cn.credit_note_number }), el("td", { text: formatDate(cn.issue_date) }), el("td", { text: cn.reason || "—" }), el("td", { class: "right num primary-cell", text: formatMoney(cn.total_cents, inv.currency) }), el("td", { class: "right", style: "width:80px" }, el("button", { class: "btn btn-sm btn-ghost", text: "Remove", onClick: async () => { if (!confirm(`Remove ${cn.credit_note_number}?`)) return; try { state.activeInvoice = await api(`/api/invoices/${inv.id}/credit-notes/${cn.id}`, { method: "DELETE" }); toast("Credit note removed", "success"); renderInvoiceDetail(); } catch (e) { toast(e.message, "error"); } } }))))))
    )
  );

  const emailLogsCard = (inv.email_logs || []).length === 0 ? null : el("section", { class: "card payments-card no-print" },
    el("div", { class: "card-head" }, el("h3", { text: `Email History (${inv.email_logs.length})` })),
    el("div", { class: "table-wrap" }, el("table", {},
      el("thead", {}, el("tr", {}, el("th", { text: "Sent At" }), el("th", { text: "Recipient" }), el("th", { text: "Status" }), el("th", { text: "Details" }))),
      el("tbody", {}, inv.email_logs.map((l) => el("tr", {},
        el("td", { class: "sub-cell num", text: new Date(l.sent_at).toLocaleString("en-IN") }),
        el("td", { text: l.recipient }),
        el("td", {}, el("span", { class: `badge badge-dot ${l.status === "sent" ? "badge-paid" : "badge-overdue"}`, text: l.status })),
        el("td", { class: "sub-cell", text: l.error || l.subject })
      )))
    ))
  );

  appEl.replaceChildren(el("div", { class: "detail-wrap" }, sheet, paymentsCard, creditCard, emailLogsCard));
}

function openEmailInvoiceModal(inv, mailtoFallback) {
  const st = state.settings || {};
  const cust = inv.customer || {};
  const errBox = el("div", { class: "form-error hidden" });
  const docLabel = inv.status === "quote" ? "Estimate / Quote" : inv.tax_type === "none" ? "Invoice" : "Tax Invoice";
  const toIn = el("input", { class: "input", type: "email", value: cust.email || inv.customer_email || "", placeholder: "customer@example.com" });
  const subjIn = el("input", { class: "input", value: `${docLabel} ${inv.invoice_number} from ${st.business_name || "Sun Qwin Enterprises"}` });
  const msgIn = el("textarea", { class: "textarea", style: "min-height:110px" }, `Please find attached ${docLabel} ${inv.invoice_number} from ${st.business_name || "Sun Qwin Enterprises"}.`);

  const notReadyBanner = !st.smtp_enabled
    ? el("div", { class: "warn-banner" },
        el("span", { text: "Automated email is not enabled yet. Set up Gmail/Zoho SMTP once in Settings." }),
        el("div", { class: "actions-group" },
          el("a", { class: "btn btn-sm", href: mailtoFallback }, "Open Mail App"),
          el("button", { type: "button", class: "btn btn-sm btn-primary", text: "Go to Email Settings", onClick: () => {
            closeModal();
            state.settingsTab = "email";
            savePrefs({ settingsTab: "email" });
            navigate("#/settings/email");
          }})
        )
      )
    : null;

  const sendBtn = el("button", { class: "btn btn-primary", disabled: !st.smtp_enabled, onClick: async () => {
    errBox.classList.add("hidden");
    const to = toIn.value.trim();
    if (!to) {
      setChildren(errBox, icon("alert", "icon"), el("span", { text: "Enter a recipient email address." }));
      errBox.classList.remove("hidden");
      return;
    }
    sendBtn.disabled = true;
    sendBtn.textContent = "Generating PDF & Sending…";
    try {
      state.activeInvoice = await api(`/api/invoices/${inv.id}/email`, {
        method: "POST",
        body: JSON.stringify({ to, subject: subjIn.value.trim(), message: msgIn.value.trim() }),
      });
      closeModal();
      toast(`Email sent to ${to} with PDF attached`, "success");
      renderInvoiceDetail();
    } catch (e) {
      setChildren(errBox, icon("alert", "icon"), el("span", { text: e.message }));
      errBox.classList.remove("hidden");
      sendBtn.disabled = false;
      setChildren(sendBtn, icon("send", "icon-sm"), "Send Email with PDF");
    }
  }}, icon("send", "icon-sm"), "Send Email with PDF");

  openModal(`Email ${inv.invoice_number}`, el("div", {},
    notReadyBanner,
    errBox,
    el("div", { style: "margin-bottom:14px" }, el("span", { class: "chip" }, icon("sheet", "icon-sm"), `Attached: ${inv.invoice_number}.pdf`)),
    el("div", { class: "form-grid" },
      el("div", { class: "field full" }, el("label", { text: "Recipient Email *" }), toIn),
      el("div", { class: "field full" }, el("label", { text: "Subject" }), subjIn),
      el("div", { class: "field full" }, el("label", { text: "Message" }), msgIn)
    )
  ), [
    el("button", { class: "btn", type: "button", text: "Cancel", onClick: closeModal }),
    sendBtn,
  ]);
  setTimeout(() => toIn.focus(), 20);
}

function openPaymentModal(inv) {
  const errBox = el("div", { class: "form-error hidden" });
  const amountIn = el("input", { class: "input num", value: centsToInput(inv.balance_due_cents) });
  const dateIn = createDatePicker({ value: todayISO() });
  const methodSel = createSelect({
    value: "upi",
    searchable: false,
    options: PAYMENT_METHODS.map(([val, label]) => ({ value: val, label })),
  });
  const refIn = el("input", { class: "input", placeholder: "UTR / Ref / cheque #" });
  const noteIn = el("input", { class: "input", placeholder: "Optional note" });
  const saveBtn = el("button", { class: "btn btn-primary", text: "Record Payment", onClick: async () => {
    errBox.classList.add("hidden"); saveBtn.disabled = true;
    try { state.activeInvoice = await api(`/api/invoices/${inv.id}/payments`, { method: "POST", body: JSON.stringify({ amount_cents: parseMoneyToCents(amountIn.value), paid_at: dateIn.value, method: methodSel.value, reference: refIn.value.trim(), note: noteIn.value.trim() }) }); closeModal(); toast("Payment recorded", "success"); renderInvoiceDetail(); }
    catch (e) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); errBox.classList.remove("hidden"); } finally { saveBtn.disabled = false; }
  }});
  openModal(`Record Payment — ${inv.invoice_number}`, el("div", {}, errBox, el("p", { class: "sub-cell", style: "margin:0 0 14px", text: `Remaining: ${formatMoney(inv.balance_due_cents, inv.currency)}` }), el("div", { class: "form-grid" }, el("div", { class: "field" }, el("label", { text: `Amount (${inv.currency})` }), amountIn), el("div", { class: "field" }, el("label", { text: "Date" }), dateIn), el("div", { class: "field" }, el("label", { text: "Method" }), methodSel), el("div", { class: "field" }, el("label", { text: "Reference" }), refIn), el("div", { class: "field full" }, el("label", { text: "Note" }), noteIn))), [el("button", { class: "btn", text: "Cancel", onClick: closeModal }), saveBtn]);
  setTimeout(() => amountIn.select(), 20);
}

function openCreditNoteModal(inv) {
  const errBox = el("div", { class: "form-error hidden" });
  const maxCents = Math.max(0, inv.total_cents - inv.credited_cents);
  const amountIn = el("input", { class: "input num", value: centsToInput(maxCents) });
  const dateIn = createDatePicker({ value: todayISO() });
  const gstIn = el("input", { class: "input num", value: bpsToInput(inv.tax_rate_bps || 1800) });
  const reasonIn = el("input", { class: "input", placeholder: "Returned items / adjustment" });
  const saveBtn = el("button", { class: "btn btn-primary", text: "Issue Credit Note", onClick: async () => {
    errBox.classList.add("hidden"); saveBtn.disabled = true;
    try { state.activeInvoice = await api(`/api/invoices/${inv.id}/credit-notes`, { method: "POST", body: JSON.stringify({ issue_date: dateIn.value, reason: reasonIn.value.trim(), total_cents: parseMoneyToCents(amountIn.value), tax_rate_bps: parsePercentToBPS(gstIn.value) }) }); closeModal(); toast("Credit note issued", "success"); renderInvoiceDetail(); }
    catch (e) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); errBox.classList.remove("hidden"); } finally { saveBtn.disabled = false; }
  }});
  openModal(`Issue Credit Note — ${inv.invoice_number}`, el("div", {}, errBox, el("p", { class: "sub-cell", style: "margin:0 0 14px", text: `Maximum: ${formatMoney(maxCents, inv.currency)}` }), el("div", { class: "form-grid" }, el("div", { class: "field" }, el("label", { text: "Amount (incl. GST)" }), amountIn), el("div", { class: "field" }, el("label", { text: "GST %" }), gstIn), el("div", { class: "field" }, el("label", { text: "Date" }), dateIn), el("div", { class: "field" }, el("label", { text: "Reason" }), reasonIn))), [el("button", { class: "btn", text: "Cancel", onClick: closeModal }), saveBtn]);
}

// ---------- Settings (Clean Tabbed Sections) ----------

function renderSettings(backupData, ghStatus = { remote: "" }) {
  const st = state.settings;
  const tab = state.settingsTab || "profile";
  const errBox = el("div", { class: "form-error hidden" });

  // Build inputs once so switching tabs doesn't lose unsaved edits? Even cleaner: each tab edits & saves directly!
  const nameIn = el("input", { class: "input", value: st.business_name });
  const emailIn = el("input", { class: "input", type: "email", value: st.business_email });
  const phoneIn = el("input", { class: "input", value: st.business_phone, placeholder: "+91 98000 00000" });
  const stateSel = stateSelectEl(st.state_code || "");
  const taxIdIn = el("input", { class: "input", value: st.tax_id, placeholder: "29ABCDE1234F1Z5", onInput: (e) => { const v = e.target.value.trim(); if (v.length >= 2 && state.states[v.slice(0, 2)]) stateSel.value = v.slice(0, 2); } });
  const addrIn = el("textarea", { class: "textarea" }, st.business_address);
  const upiIn = el("input", { class: "input", value: st.upi_id || "", placeholder: "yourshop@upi" });
  const upiNameIn = el("input", { class: "input", value: st.upi_payee_name || "", placeholder: st.business_name });
  const bankIn = el("textarea", { class: "textarea", placeholder: "Bank Name, A/C No, IFSC, Branch" }, st.bank_details || "");
  const roundDefChk = el("input", { type: "checkbox", checked: Boolean(st.round_off_default) });
  const curSel = currencySelectEl(st.default_currency);
  const taxRateIn = el("input", { class: "input num", value: bpsToInput(st.default_tax_rate_bps) });
  const taxTypeSel = createSelect({
    value: st.default_tax_type || "cgst_sgst",
    searchable: false,
    options: TAX_TYPES.map(([val, label]) => ({ value: val, label })),
  });
  const priceModeSel = createSelect({
    value: st.default_price_mode || "exclusive",
    searchable: false,
    options: [
      { value: "exclusive", label: "Before GST (Exclusive)" },
      { value: "inclusive", label: "After GST (Inclusive)" },
    ],
  });
  const prefixIn = el("input", { class: "input", maxlength: 12, value: st.invoice_prefix });
  const nextNumIn = el("input", { class: "input num", type: "number", min: "1", value: String(st.next_invoice_number) });
  const termsIn = el("input", { class: "input num", type: "number", min: "0", max: "365", value: String(st.default_payment_terms_days) });
  const notesIn = el("textarea", { class: "textarea" }, st.default_notes);

  // SMTP / Automated Email settings
  const smtpEnabledChk = el("input", { type: "checkbox", checked: Boolean(st.smtp_enabled) });
  const smtpAutoChk = el("input", { type: "checkbox", checked: Boolean(st.smtp_auto_send) });
  const smtpHostIn = el("input", { class: "input", value: st.smtp_host || "", placeholder: "smtp.gmail.com" });
  const smtpPortIn = el("input", { class: "input num", type: "number", min: "1", max: "65535", value: String(st.smtp_port || 587) });
  const smtpUserIn = el("input", { class: "input", value: st.smtp_username || "", placeholder: "yourshop@gmail.com" });
  const smtpPassIn = el("input", { class: "input", type: "password", autocomplete: "new-password", placeholder: st.smtp_password_set ? "Saved (leave blank to keep)" : "16-character App Password" });
  const smtpClearPassChk = el("input", { type: "checkbox", checked: false });
  const smtpFromNameIn = el("input", { class: "input", value: st.smtp_from_name || "", placeholder: st.business_name });
  const smtpFromEmailIn = el("input", { class: "input", type: "email", value: st.smtp_from_email || "", placeholder: st.smtp_username || "yourshop@gmail.com" });
  const testToIn = el("input", { class: "input", type: "email", value: st.business_email || st.smtp_username || "", placeholder: "you@example.com" });
  const testBtn = el("button", { type: "button", class: "btn", onClick: async () => {
    errBox.classList.add("hidden");
    const to = testToIn.value.trim();
    if (!to) {
      setChildren(errBox, icon("alert", "icon"), el("span", { text: "Enter an email address to send the test message to." }));
      errBox.classList.remove("hidden");
      return;
    }
    testBtn.disabled = true;
    testBtn.textContent = "Sending…";
    try {
      await api("/api/settings/email/test", {
        method: "POST",
        body: JSON.stringify({
          to,
          smtp_host: smtpHostIn.value.trim(),
          smtp_port: Number(smtpPortIn.value) || 587,
          smtp_username: smtpUserIn.value.trim(),
          smtp_password: smtpPassIn.value.trim(),
          smtp_from_name: smtpFromNameIn.value.trim(),
          smtp_from_email: smtpFromEmailIn.value.trim(),
        }),
      });
      toast(`Test email sent to ${to}`, "success");
    } catch (e) {
      setChildren(errBox, icon("alert", "icon"), el("span", { text: e.message }));
      errBox.classList.remove("hidden");
    } finally {
      testBtn.disabled = false;
      setChildren(testBtn, icon("send", "icon-sm"), "Send Test");
    }
  }}, icon("send", "icon-sm"), "Send Test");

  const saveAll = async (btn) => {
    errBox.classList.add("hidden"); btn.disabled = true;
    try {
      state.settings = await api("/api/settings", {
        method: "PUT",
        body: JSON.stringify({
          business_name: nameIn.value.trim(), business_email: emailIn.value.trim(), business_phone: phoneIn.value.trim(),
          tax_id: taxIdIn.value.trim(), state_code: stateSel.value, business_address: addrIn.value.trim(),
          upi_id: upiIn.value.trim(), upi_payee_name: upiNameIn.value.trim(), bank_details: bankIn.value.trim(),
          round_off_default: roundDefChk.checked, default_currency: curSel.value.trim().toUpperCase(),
          default_tax_rate_bps: parsePercentToBPS(taxRateIn.value), default_tax_type: taxTypeSel.value,
          default_price_mode: priceModeSel.value, invoice_prefix: prefixIn.value.trim().toUpperCase(),
          next_invoice_number: Number(nextNumIn.value), next_quote_number: st.next_quote_number || 1,
          next_credit_note_number: st.next_credit_note_number || 1, default_payment_terms_days: Number(termsIn.value), default_notes: notesIn.value.trim(),
          smtp_enabled: smtpEnabledChk.checked,
          smtp_host: smtpHostIn.value.trim(),
          smtp_port: Number(smtpPortIn.value) || 587,
          smtp_username: smtpUserIn.value.trim(),
          smtp_password: smtpPassIn.value.trim(),
          clear_smtp_password: smtpClearPassChk.checked,
          smtp_from_name: smtpFromNameIn.value.trim(),
          smtp_from_email: smtpFromEmailIn.value.trim(),
          smtp_auto_send: smtpAutoChk.checked,
        }),
      });
      renderSidebar();
      toast("Settings saved", "success");
      if (state.settingsTab === "email") renderSettings(backupData, ghStatus);
    } catch (e) { errBox.replaceChildren(icon("alert", "icon"), el("span", { text: e.message })); errBox.classList.remove("hidden"); }
    finally { btn.disabled = false; }
  };

  const saveBtn = el("button", { class: "btn btn-primary", onClick: () => saveAll(saveBtn) }, icon("check", "icon-sm"), "Save Settings");
  setHeader("Settings", "Business identity, UPI QR, branding, defaults, and backups", saveBtn);

  function assetBox(kind, label, hasAsset) {
    const fileIn = el("input", { type: "file", accept: "image/png,image/jpeg,image/webp", class: "hidden" });
    fileIn.addEventListener("change", async () => {
      const f = fileIn.files?.[0]; if (!f) return;
      const fd = new FormData(); fd.append("file", f);
      try {
        const res = await fetch(`/api/settings/asset/${kind}`, { method: "POST", body: fd });
        const d = await res.json().catch(() => ({})); if (!res.ok) throw new Error(d.error || "Upload failed");
        state.assetRev = Date.now(); toast(`${label} uploaded`, "success"); await openSettingsView();
      } catch (e) { toast(e.message, "error"); }
    });
    return el("div", { class: "asset-box" },
      el("div", { style: "display:flex;align-items:center;gap:12px" },
        hasAsset ? el("img", { class: "asset-thumb", src: `/api/settings/asset/${kind}?v=${state.assetRev}`, alt: label }) : el("div", { class: "asset-thumb", style: "display:flex;align-items:center;justify-content:center;color:var(--text-soft);font-size:11px", text: "None" }),
        el("div", {}, el("div", { class: "primary-cell", text: label }), el("div", { class: "sub-cell", text: "PNG / JPG / WebP" }))
      ),
      el("div", { class: "actions-group" }, fileIn, el("button", { type: "button", class: "btn btn-sm", onClick: () => fileIn.click() }, "Upload"),
        hasAsset ? el("button", { type: "button", class: "btn btn-sm btn-ghost", onClick: async () => { await api(`/api/settings/asset/${kind}`, { method: "DELETE" }); toast(`${label} removed`, "success"); await openSettingsView(); } }, "Remove") : null)
    );
  }

  const restoreIn = el("input", { type: "file", accept: ".json", class: "hidden" });
  restoreIn.addEventListener("change", async () => {
    const f = restoreIn.files?.[0]; if (!f) return;
    if (!confirm(`Restore from "${f.name}"? This replaces current invoices, items, customers, and expenses.`)) { restoreIn.value = ""; return; }
    const fd = new FormData(); fd.append("file", f);
    try { const res = await fetch("/api/backup/restore", { method: "POST", body: fd }); const d = await res.json().catch(() => ({})); if (!res.ok) throw new Error(d.error || "Restore failed"); toast(`Restored ${d.counts.invoices} invoices`, "success"); await openSettingsView(); } catch (e) { toast(e.message, "error"); }
    restoreIn.value = "";
  });

  const backupFiles = backupData?.files || [];
  const backupListEl = !backupFiles.length
    ? el("div", { class: "sub-cell", style: "margin-top:12px", text: "No local snapshots saved yet." })
    : el("div", { class: "table-wrap", style: "margin-top:14px;border:1px solid var(--border);border-radius:10px" }, el("table", {},
        el("thead", {}, el("tr", {}, el("th", { text: "Snapshot File" }), el("th", { text: "Size" }), el("th", { class: "right", text: "Actions" }))),
        el("tbody", {}, backupFiles.slice(0, 10).map((f) => el("tr", {},
          el("td", { class: "num", text: f.name }), el("td", { class: "sub-cell num", text: formatBytes(f.size_bytes) }),
          el("td", { class: "right" }, el("div", { class: "actions-group", style: "justify-content:flex-end" },
            el("a", { class: "btn btn-sm", href: `/api/backup/files/${encodeURIComponent(f.name)}`, download: f.name }, "Download"),
            el("button", { type: "button", class: "btn btn-sm", onClick: async () => { if (!confirm(`Restore from ${f.name}?`)) return; try { const r = await api(`/api/backup/restore/${encodeURIComponent(f.name)}`, { method: "POST" }); toast(`Restored ${r.counts.invoices} invoices`, "success"); await openSettingsView(); } catch (e) { toast(e.message, "error"); } } }, "Restore"),
            el("button", { type: "button", class: "btn btn-sm btn-ghost", onClick: async () => { try { await api(`/api/backup/files/${encodeURIComponent(f.name)}`, { method: "DELETE" }); await openSettingsView(); } catch (e) { toast(e.message, "error"); } } }, "Delete")
          ))
        )))
      ));

  const sections = [
    ["profile", "invoices", "Business Profile"],
    ["branding", "edit", "Logo & Signature"],
    ["payments", "wallet", "UPI QR & Bank"],
    ["email", "mail", "Email (SMTP)"],
    ["defaults", "calc", "GST & Defaults"],
    ["security", "lock", "Security & PIN"],
    ["backup", "save", "Backup & Restore"],
  ];

  const panels = {
    profile: el("div", {},
      el("h3", { class: "section-title", text: "Business Profile" }),
      el("div", { class: "form-grid" },
        el("div", { class: "field" }, el("label", { text: "Business Name *" }), nameIn),
        el("div", { class: "field" }, el("label", { text: "GSTIN (auto-fills state)" }), taxIdIn),
        el("div", { class: "field" }, el("label", { text: "State" }), stateSel),
        el("div", { class: "field" }, el("label", { text: "Phone" }), phoneIn),
        el("div", { class: "field" }, el("label", { text: "Email" }), emailIn),
        el("div", { class: "field full" }, el("label", { text: "Address" }), addrIn)
      )
    ),
    branding: el("div", {},
      el("h3", { class: "section-title", text: "Logo & Signature on PDFs" }),
      el("div", { class: "asset-row" }, assetBox("logo", "Shop Logo", st.has_logo), assetBox("signature", "Authorised Signature", st.has_signature))
    ),
    payments: el("div", {},
      el("h3", { class: "section-title", text: "UPI QR Code & Bank Details" }),
      el("div", { class: "form-grid" },
        el("div", { class: "field" }, el("label", { text: "UPI ID (adds QR code to unpaid PDFs)" }), upiIn),
        el("div", { class: "field" }, el("label", { text: "UPI Payee Name" }), upiNameIn),
        el("div", { class: "field full" }, el("label", { text: "Bank Account / IFSC Details" }), bankIn)
      )
    ),
    email: el("div", {},
      el("h3", { class: "section-title", text: "Automated Email & PDF Sending (SMTP)" }),
      el("div", { class: "actions-group", style: "margin-bottom:14px" },
        el("span", { class: "field-hint", text: "Quick fill:" }),
        el("button", { type: "button", class: "btn btn-sm", text: "Gmail", onClick: () => { smtpHostIn.value = "smtp.gmail.com"; smtpPortIn.value = "587"; } }),
        el("button", { type: "button", class: "btn btn-sm", text: "Zoho Mail", onClick: () => { smtpHostIn.value = "smtp.zoho.in"; smtpPortIn.value = "587"; } }),
        el("button", { type: "button", class: "btn btn-sm", text: "Brevo", onClick: () => { smtpHostIn.value = "smtp-relay.brevo.com"; smtpPortIn.value = "587"; } })
      ),
      el("div", { style: "display:flex;flex-wrap:wrap;gap:18px;margin-bottom:16px" },
        el("label", { class: "roundoff-toggle" }, smtpEnabledChk, "Email PDFs"),
        el("label", { class: "roundoff-toggle", title: "Send PDF automatically when marked Sent or Paid" }, smtpAutoChk, "Auto-send")
      ),
      el("div", { class: "form-grid" },
        el("div", { class: "field" }, el("label", { text: "SMTP Host" }), smtpHostIn),
        el("div", { class: "field" }, el("label", { text: "Port (587 STARTTLS or 465 SSL)" }), smtpPortIn),
        el("div", { class: "field" }, el("label", { text: "Email / Username" }), smtpUserIn),
        el("div", { class: "field" },
          el("label", { text: st.smtp_password_set ? "Password / App Password (saved)" : "Password / App Password" }),
          smtpPassIn,
          st.smtp_password_set ? el("label", { class: "roundoff-toggle", style: "font-size:12px;margin-top:4px" }, smtpClearPassChk, "Clear password") : null
        ),
        el("div", { class: "field" }, el("label", { text: "Sender Name" }), smtpFromNameIn),
        el("div", { class: "field" }, el("label", { text: "Sender Email (optional)" }), smtpFromEmailIn)
      ),
      el("p", { class: "field-hint", style: "margin:12px 0 0", text: "Tip for Gmail: turn on 2-Step Verification in Google Account Security, create an App Password, and paste the 16 characters above. Click Save Settings after editing." }),
      el("div", { class: "section-block", style: "margin-top:18px;padding-top:18px" },
        el("h3", { class: "section-title", text: "Test Email Setup" }),
        el("div", { class: "field-row" }, testToIn, testBtn)
      )
    ),
    defaults: el("div", {},
      el("h3", { class: "section-title", text: "GST & Invoice Defaults" }),
      el("div", { class: "form-grid-3" },
        el("div", { class: "field" }, el("label", { text: "Currency" }), curSel),
        el("div", { class: "field" }, el("label", { text: "Default GST %" }), taxRateIn),
        el("div", { class: "field" }, el("label", { text: "Default Tax Type" }), taxTypeSel),
        el("div", { class: "field" }, el("label", { text: "Price Entry Mode" }), priceModeSel),
        el("div", { class: "field" }, el("label", { text: "Payment Terms (days)" }), termsIn),
        el("div", { class: "field" }, el("label", { text: "Invoice Prefix" }), prefixIn),
        el("div", { class: "field" }, el("label", { text: "Next Invoice #" }), nextNumIn)
      ),
      el("label", { class: "roundoff-toggle", style: "margin-top:14px" }, roundDefChk, "Default round off"),
      el("div", { class: "field", style: "margin-top:14px" }, el("label", { text: "Default Notes" }), notesIn)
    ),
    security: (() => {
      const secErr = el("div", { class: "form-error hidden" });
      const pinIn = el("input", { class: "input num", type: "password", maxlength: "4", placeholder: "4-digit PIN (e.g. 4862)" });
      const passUserSel = createSelect({ value: "admin", searchable: false, options: [{ value: "admin", label: "Admin (admin)" }, { value: "rabi", label: "Rabi (rabi)" }] });
      const newPassIn = el("input", { class: "input", type: "password", placeholder: "New password (min 4 chars)" });
      return el("div", {},
        secErr,
        el("h3", { class: "section-title", text: "4-Digit PIN Lock" }),
        el("div", { class: "field-row", style: "margin-bottom:20px" },
          pinIn,
          el("button", { type: "button", class: "btn btn-primary", text: "Update PIN", onClick: async () => {
            secErr.classList.add("hidden");
            try { await api("/api/auth/pin", { method: "POST", body: JSON.stringify({ pin: pinIn.value.trim() }) }); pinIn.value = ""; toast("PIN updated", "success"); }
            catch (e) { setChildren(secErr, icon("alert", "icon"), el("span", { text: e.message })); secErr.classList.remove("hidden"); }
          }})
        ),
        el("h3", { class: "section-title", text: "Change User Password" }),
        el("div", { class: "form-grid", style: "margin-bottom:12px" },
          el("div", { class: "field" }, el("label", { text: "Account" }), passUserSel),
          el("div", { class: "field" }, el("label", { text: "New Password" }), newPassIn)
        ),
        el("button", { type: "button", class: "btn", text: "Update Password", onClick: async () => {
          secErr.classList.add("hidden");
          try { await api("/api/auth/password", { method: "POST", body: JSON.stringify({ username: passUserSel.value, password: newPassIn.value }) }); newPassIn.value = ""; toast("Password updated", "success"); }
          catch (e) { setChildren(secErr, icon("alert", "icon"), el("span", { text: e.message })); secErr.classList.remove("hidden"); }
        }})
      );
    })(),
    backup: (() => {
      const ghErr = el("div", { class: "form-error hidden", style: "margin-top:12px" });
      const ghRepoIn = el("input", { class: "input", value: ghStatus?.remote || "", placeholder: "https://github.com/username/billing-app.git" });
      const ghPushBtn = el("button", { type: "button", class: "btn btn-primary", onClick: async () => {
        ghErr.classList.add("hidden");
        ghPushBtn.disabled = true;
        ghPushBtn.textContent = "Pushing…";
        try {
          const res = await api("/api/backup/github/push", { method: "POST", body: JSON.stringify({ repo_url: ghRepoIn.value.trim() }) });
          toast(res.output?.includes("No changes") ? "GitHub is already up to date" : "Backed up to GitHub", "success");
        } catch (e) {
          setChildren(ghErr, icon("alert", "icon"), el("span", { text: e.message }));
          ghErr.classList.remove("hidden");
        } finally {
          ghPushBtn.disabled = false;
          setChildren(ghPushBtn, icon("upload", "icon-sm"), "Backup to GitHub");
        }
      }}, icon("upload", "icon-sm"), "Backup to GitHub");

      const ghRestoreBtn = el("button", { type: "button", class: "btn", onClick: async () => {
        if (!confirm("Pull the latest backup from GitHub and restore your database? Current local data will be replaced with the GitHub backup.")) return;
        ghErr.classList.add("hidden");
        ghRestoreBtn.disabled = true;
        ghRestoreBtn.textContent = "Restoring…";
        try {
          await api("/api/backup/github/restore", { method: "POST", body: JSON.stringify({ repo_url: ghRepoIn.value.trim() }) });
          toast("Database restored from GitHub", "success");
          await loadCore();
          await openSettingsView();
        } catch (e) {
          setChildren(ghErr, icon("alert", "icon"), el("span", { text: e.message }));
          ghErr.classList.remove("hidden");
        } finally {
          ghRestoreBtn.disabled = false;
          setChildren(ghRestoreBtn, icon("download", "icon-sm"), "Restore from GitHub");
        }
      }}, icon("download", "icon-sm"), "Restore from GitHub");

      return el("div", {},
        el("h3", { class: "section-title", text: "Local Backup & Restore" }),
        el("p", { class: "field-hint", style: "margin:0 0 14px", text: `Saved folder: ${backupData?.dir || "./backups"}` }),
        el("div", { class: "actions-group" },
          restoreIn,
          el("a", { class: "btn btn-primary", href: "/api/backup/download", download: `billing-backup-${todayISO()}.json` }, icon("download", "icon-sm"), "Download Backup"),
          el("button", { type: "button", class: "btn", onClick: async () => { try { const info = await api("/api/backup/save", { method: "POST" }); toast(`Saved ${info.name}`, "success"); await openSettingsView(); } catch (e) { toast(e.message, "error"); } } }, icon("save", "icon-sm"), "Save Snapshot Now"),
          el("button", { type: "button", class: "btn", onClick: () => restoreIn.click() }, icon("upload", "icon-sm"), "Restore from File")
        ),
        backupListEl,
        el("div", { class: "section-block", style: "margin-top:22px;padding-top:18px" },
          el("h3", { class: "section-title", text: "GitHub Cloud Backup & Recovery" }),
          el("div", { class: "field", style: "margin-bottom:12px" }, el("label", { text: "GitHub Repository URL" }), ghRepoIn),
          el("div", { class: "actions-group" }, ghPushBtn, ghRestoreBtn),
          ghErr
        )
      );
    })(),
  };

  appEl.replaceChildren(
    el("div", { class: "settings-layout" },
      el("div", { class: "settings-tabs" }, sections.map(([key, ic, label]) =>
        el("button", { type: "button", class: `sb-link ${tab === key ? "active" : ""}`, onClick: () => { state.settingsTab = key; savePrefs({ settingsTab: key }); navigate(`#/settings/${key}`, true); renderSettings(backupData, ghStatus); } }, icon(ic, "icon-sm"), el("span", { class: "sb-label", text: label }))
      )),
      el("div", { class: "card card-pad" }, errBox, panels[tab] || panels.profile)
    )
  );
}

// ---------- Boot ----------

document.getElementById("brand-home").addEventListener("click", () => {
  navigate("#/home");
});

document.getElementById("sb-collapse-btn").addEventListener("click", toggleSidebarCollapse);
document.getElementById("sb-settings-btn").addEventListener("click", () => { navigate(`#/settings/${state.settingsTab || "profile"}`); });
document.getElementById("sb-lock-btn").addEventListener("click", async () => {
  try {
    const info = await api("/api/auth/lock", { method: "POST" });
    state.auth = { checked: true, authenticated: true, locked: true, user: info.user || state.auth.user };
    renderAuthGate();
  } catch (e) { toast(e.message, "error"); }
});
document.getElementById("sb-logout-btn").addEventListener("click", async () => {
  await api("/api/auth/logout", { method: "POST" }).catch(() => {});
  state.auth = { checked: true, authenticated: false, locked: false, user: null };
  renderAuthGate();
});

// Auto-lock on inactivity (10 min), sleep/wake, or window close; auto-signout check on midnight/focus
if (!RENDER_TOKEN) {
  const IDLE_LOCK_MS = 10 * 60 * 1000;
  let lastActivityAt = Date.now();
  let lastHeartbeatAt = Date.now();

  const lockNow = async () => {
    if (!state.auth.authenticated || state.auth.locked) return;
    try {
      const info = await api("/api/auth/lock", { method: "POST" });
      state.auth = { checked: true, authenticated: true, locked: true, user: info.user || state.auth.user };
      renderAuthGate();
    } catch {
      await ensureAuth().catch(() => {});
    }
  };

  const bumpActivity = () => {
    if (state.auth.authenticated && !state.auth.locked) lastActivityAt = Date.now();
  };
  for (const ev of ["mousemove", "mousedown", "keydown", "touchstart", "scroll", "click"]) {
    document.addEventListener(ev, bumpActivity, { passive: true });
  }

  setInterval(() => {
    const now = Date.now();
    const slept = now - lastHeartbeatAt > 60 * 1000;
    lastHeartbeatAt = now;
    if (!state.auth.authenticated || state.auth.locked) return;
    if (slept || now - lastActivityAt >= IDLE_LOCK_MS) {
      lockNow();
    }
  }, 15 * 1000);

  window.addEventListener("pagehide", () => {
    if (state.auth.authenticated && !state.auth.locked && navigator.sendBeacon) {
      navigator.sendBeacon("/api/auth/lock");
    }
  });

  window.addEventListener("focus", () => {
    if (state.auth.authenticated) ensureAuth().catch(() => {});
  });
}

renderSidebar();
handleRoute();
