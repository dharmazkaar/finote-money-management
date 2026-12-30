(() => {
  "use strict";

  const BAL_STORAGE_KEY = "finote_hide_bal";
  let toastTimer = null;
  let doneTimer = null;

  function getCSRFToken() {
    const meta = document.querySelector('meta[name="csrf-token"]');
    return meta ? meta.getAttribute("content") || "" : "";
  }

  /* ===== Balance Visibility Toggle ===== */
  function applyBalanceVisibility(hidden) {
    document.documentElement.classList.toggle("hidden-bal", hidden);
    document.querySelectorAll("[data-toggle-bal], [data-toggle-balance]").forEach((btn) => {
      btn.setAttribute("aria-pressed", hidden ? "true" : "false");
      const openIco = btn.querySelector(".eye-open");
      const closedIco = btn.querySelector(".eye-closed");
      if (openIco) openIco.hidden = hidden;
      if (closedIco) closedIco.hidden = !hidden;
    });
  }

  function initBalanceVisibility() {
    try {
      const hidden = localStorage.getItem(BAL_STORAGE_KEY) === "1";
      applyBalanceVisibility(hidden);
    } catch (_) {
      applyBalanceVisibility(false);
    }
  }

  function toggleBalance() {
    const next = !document.documentElement.classList.contains("hidden-bal");
    applyBalanceVisibility(next);
    try {
      localStorage.setItem(BAL_STORAGE_KEY, next ? "1" : "0");
    } catch (_) {
      // Ignore storage errors in private mode.
    }
  }

  /* ===== Bottom Sheet Helpers ===== */
  function openSheet() {
    const sheet = document.getElementById("sheet");
    const scrim = document.getElementById("scrim");
    if (!sheet || !scrim) return;
    scrim.classList.add("open");
    scrim.setAttribute("aria-hidden", "false");
    sheet.classList.add("open");
    sheet.setAttribute("aria-hidden", "false");
    document.body.style.overflow = "hidden";
  }

  function closeSheet() {
    const sheet = document.getElementById("sheet");
    const scrim = document.getElementById("scrim");
    if (!sheet || !scrim) return;
    sheet.classList.remove("open");
    sheet.setAttribute("aria-hidden", "true");
    scrim.classList.remove("open");
    scrim.setAttribute("aria-hidden", "true");
    document.body.style.overflow = "";
  }

  /* ===== Toast ===== */
  function showToast(message, kind) {
    const el = document.getElementById("toast");
    if (!el || !message) return;
    el.textContent = message;
    el.classList.toggle("error", kind === "error");
    el.classList.add("open");
    el.setAttribute("aria-hidden", "false");

    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      el.classList.remove("open");
      el.setAttribute("aria-hidden", "true");
    }, 2800);
  }

  /* ===== Celebration Overlay (#done) ===== */
  function spawnConfetti() {
    const host = document.getElementById("done-confetti");
    if (!host) return;
    host.innerHTML = "";
    const colors = ["#E85D9E", "#F48BB8", "#C9367B", "#269B68", "#F5B700", "#8B5CF6"];
    for (let i = 0; i < 28; i++) {
      const piece = document.createElement("span");
      piece.className = "confetti-piece";
      piece.style.left = `${Math.random() * 100}%`;
      piece.style.background = colors[i % colors.length];
      piece.style.animationDelay = `${Math.random() * 0.28}s`;
      piece.style.animationDuration = `${0.9 + Math.random() * 0.55}s`;
      host.appendChild(piece);
    }
  }

  function showDone(detail) {
    const done = document.getElementById("done");
    if (!done) return;
    const titleEl = document.getElementById("done-title");
    const subEl = document.getElementById("done-sub");
    const confettiEl = document.getElementById("done-confetti");

    const title = (detail && detail.title) || "Tersimpan!";
    const sub = (detail && detail.subtitle) || "Transaksi berhasil dicatat";
    if (titleEl) titleEl.textContent = title;
    if (subEl) subEl.textContent = sub;
    if (confettiEl) confettiEl.innerHTML = "";

    if (detail && detail.type === "income") {
      spawnConfetti();
    }

    done.classList.add("open");
    done.setAttribute("aria-hidden", "false");

    if (doneTimer) clearTimeout(doneTimer);
    doneTimer = setTimeout(() => {
      done.classList.remove("open");
      done.setAttribute("aria-hidden", "true");
      if (detail && detail.redirect) {
        window.location.href = detail.redirect;
      } else {
        window.location.reload();
      }
    }, 1150);
  }

  /* ===== Live Rupiah Formatting & Quick Chips ===== */
  function formatRupiahDigits(digits) {
    if (!digits) return "";
    const clean = digits.replace(/^0+(?=\d)/, "");
    return clean.replace(/\B(?=(\d{3})+(?!\d))/g, ".");
  }

  function resizeAmountInput(input) {
    const len = Math.max((input.value || input.placeholder || "0").length, 1);
    input.style.width = `${Math.min(len + 1.4, 15)}ch`;
  }

  function syncAmountInput(input, rawNumber) {
    const n = Math.max(0, Math.floor(Number(rawNumber) || 0));
    const digits = n > 0 ? String(n) : "";
    input.value = formatRupiahDigits(digits);
    resizeAmountInput(input);

    const hiddenId = input.dataset.target || "amount-raw";
    const hidden = document.getElementById(hiddenId);
    if (hidden) {
      hidden.value = String(n);
    }
  }

  function initAmountInputs(root) {
    const scope = root || document;
    scope.querySelectorAll(".amount, .amount-input, [data-rupiah-input]").forEach((input) => {
      if (input.dataset.rupiahBound === "1") {
        resizeAmountInput(input);
        return;
      }
      input.dataset.rupiahBound = "1";
      if (input.getAttribute("inputmode") !== "none") {
        input.setAttribute("inputmode", "decimal");
      }

      const digits = (input.value || "").replace(/\D/g, "");
      if (digits) {
        syncAmountInput(input, parseInt(digits, 10));
      } else {
        resizeAmountInput(input);
      }

      input.addEventListener("input", () => {
        const rawDigits = input.value.replace(/\D/g, "");
        const val = rawDigits ? parseInt(rawDigits, 10) : 0;
        syncAmountInput(input, val);
      });
    });
  }

  /* ===== Segmented Control Slider Animation ===== */
  function initSegmentedControls(root) {
    const scope = root || document;
    scope.querySelectorAll(".seg").forEach((seg) => {
      const items = Array.from(seg.querySelectorAll("button, a, .seg-btn"));
      if (!items.length) return;
      seg.style.setProperty("--n", String(items.length));
      const activeIdx = Math.max(
        0,
        items.findIndex(
          (el) =>
            el.classList.contains("active") ||
            el.classList.contains("is-active") ||
            el.getAttribute("aria-selected") === "true"
        )
      );
      seg.style.setProperty("--k", String(activeIdx));
    });
  }

  /* ===== Online / Offline Status Banner ===== */
  function syncOnlineBanner() {
    const el = document.getElementById("offline");
    if (!el) return;
    el.hidden = navigator.onLine;
  }

  /* ===== Service Worker Registration ===== */
  function registerServiceWorker() {
    if (!("serviceWorker" in navigator)) return;
    navigator.serviceWorker.register("/static/sw.js", { scope: "/" }).catch(() => {
      navigator.serviceWorker.register("/static/sw.js").catch(() => {});
    });
  }

  /* ===== Global Event Delegation ===== */
  document.addEventListener("click", (ev) => {
    const balBtn = ev.target.closest("[data-toggle-bal], [data-toggle-balance]");
    if (balBtn) {
      ev.preventDefault();
      toggleBalance();
      return;
    }

    if (ev.target.id === "scrim" || ev.target.closest("[data-close-sheet]")) {
      ev.preventDefault();
      closeSheet();
      return;
    }

    const kpBtn = ev.target.closest("[data-kp]");
    if (kpBtn) {
      ev.preventDefault();
      const key = kpBtn.getAttribute("data-kp");
      const form = kpBtn.closest("form");
      const input = form && form.querySelector("#tx-amount");
      const exprEl = form && form.querySelector("#calc-expr");
      if (!input) return;

      let state = form._calcState || { acc: null, op: null, fresh: false };
      form._calcState = state;

      const curVal = parseInt((input.value || "").replace(/\D/g, "") || "0", 10);
      const bump = () => {
        const box = input.closest(".amount-box");
        if (box) {
          box.classList.remove("bump");
          void box.offsetWidth;
          box.classList.add("bump");
        }
      };
      const renderExpr = () => {
        if (!exprEl) return;
        if (state.acc !== null && state.op) {
          exprEl.textContent = `${formatRupiahDigits(String(state.acc))} ${state.op}`;
        } else {
          exprEl.textContent = "";
        }
      };
      const evalPending = () => {
        if (state.acc === null || !state.op) return curVal;
        const res = state.op === "+" ? state.acc + curVal : Math.max(0, state.acc - curVal);
        state.acc = null;
        state.op = null;
        state.fresh = true;
        return res;
      };

      if (key === "C") {
        state.acc = null;
        state.op = null;
        state.fresh = false;
        syncAmountInput(input, 0);
        renderExpr();
        bump();
        return;
      }

      if (key === "DEL") {
        const raw = state.fresh ? "" : (input.value || "").replace(/\D/g, "").slice(0, -1);
        state.fresh = false;
        syncAmountInput(input, raw ? parseInt(raw, 10) : 0);
        return;
      }

      if (key === "+" || key === "-") {
        const base = state.acc !== null && state.op && !state.fresh ? evalPending() : curVal;
        state.acc = base;
        state.op = key;
        state.fresh = true;
        syncAmountInput(input, base);
        renderExpr();
        return;
      }

      if (key === "=") {
        const res = evalPending();
        syncAmountInput(input, res);
        renderExpr();
        bump();
        return;
      }

      // Digits or "000"
      const baseDigits = state.fresh ? "" : (input.value || "").replace(/\D/g, "");
      state.fresh = false;
      const nextDigits = (baseDigits + key).slice(0, 12);
      syncAmountInput(input, nextDigits ? parseInt(nextDigits, 10) : 0);
      bump();
      return;
    }

    const chip = ev.target.closest("[data-chip-add], [data-add-amount]");
    if (chip) {
      ev.preventDefault();
      const delta = parseInt(
        chip.getAttribute("data-chip-add") || chip.getAttribute("data-add-amount") || "0",
        10
      );
      const container = chip.closest("form, .sheet-content, body") || document;
      const amountInput = container.querySelector(".amount, .amount-input, [data-rupiah-input]");
      if (amountInput && delta > 0) {
        const current = parseInt((amountInput.value || "").replace(/\D/g, "") || "0", 10);
        syncAmountInput(amountInput, current + delta);
        const box = amountInput.closest(".amount-box, .amount-wrap");
        if (box) {
          box.classList.remove("bump");
          void box.offsetWidth;
          box.classList.add("bump");
        }
        amountInput.focus();
      }
      return;
    }

    const txTypeBtn = ev.target.closest("[data-tx-type]");
    if (txTypeBtn) {
      const nextType = txTypeBtn.getAttribute("data-tx-type");
      const form = txTypeBtn.closest("form");
      if (form && nextType) {
        const typeInput = form.querySelector("#tx-type-input");
        if (typeInput) typeInput.value = nextType;

        const expSec = form.querySelector("#cat-sec-expense");
        const incSec = form.querySelector("#cat-sec-income");
        const destSec = form.querySelector("#dest-account-sec");
        const srcLabel = form.querySelector("#acc-src-label");

        if (expSec) {
          expSec.hidden = nextType !== "expense";
          expSec.querySelectorAll("input").forEach((i) => (i.disabled = nextType !== "expense"));
        }
        if (incSec) {
          incSec.hidden = nextType !== "income";
          incSec.querySelectorAll("input").forEach((i) => (i.disabled = nextType !== "income"));
        }
        if (destSec) {
          destSec.hidden = nextType !== "transfer";
          destSec.querySelectorAll("input").forEach((i) => (i.disabled = nextType !== "transfer"));
        }
        if (srcLabel) {
          srcLabel.textContent = nextType === "transfer" ? "Dari rekening" : "Rekening";
        }
      }
    }

    const segItem = ev.target.closest(".seg button, .seg a, .seg .seg-btn");
    if (segItem) {
      const seg = segItem.closest(".seg");
      if (seg) {
        const items = Array.from(seg.querySelectorAll("button, a, .seg-btn"));
        const idx = items.indexOf(segItem);
        if (idx >= 0) {
          items.forEach((el, i) => {
            el.classList.toggle("active", i === idx);
            el.classList.toggle("is-active", i === idx);
            if (el.hasAttribute("aria-selected")) {
              el.setAttribute("aria-selected", i === idx ? "true" : "false");
            }
          });
          seg.style.setProperty("--k", String(idx));
        }
      }
    }
  });

  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape") {
      closeSheet();
    }
  });

  /* ===== HTMX Hooks ===== */
  document.addEventListener("htmx:configRequest", (ev) => {
    const token = getCSRFToken();
    if (token) {
      ev.detail.headers["X-CSRF-Token"] = token;
    }
  });

  document.addEventListener("htmx:afterSwap", (ev) => {
    const target = ev.detail && ev.detail.target;
    if (!target) return;
    initAmountInputs(target);
    initSegmentedControls(target);

    if (target.id === "sheet-content" && target.innerHTML.trim() !== "") {
      openSheet();
    }
  });

  document.addEventListener("txSaved", (ev) => {
    closeSheet();
    showDone(ev.detail || {});
  });

  document.addEventListener("sheetClosed", (ev) => {
    closeSheet();
    const detail = ev.detail;
    if (typeof detail === "string" && detail) {
      showToast(detail);
    } else if (detail && detail.message) {
      showToast(detail.message, detail.kind);
    }
  });

  document.addEventListener("toast", (ev) => {
    const detail = ev.detail;
    if (typeof detail === "string" && detail) {
      showToast(detail);
    } else if (detail && detail.message) {
      showToast(detail.message, detail.kind);
    }
  });

  window.addEventListener("online", syncOnlineBanner);
  window.addEventListener("offline", syncOnlineBanner);

  /* ===== Hero Balance Smooth Count-Up ===== */
  function animateHeroBalance() {
    if (window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const balEl = document.querySelector(".page-home .hero-bal");
    if (!balEl) return;
    const mainEl = balEl.querySelector(".bal-main");
    const tailEl = balEl.querySelector(".bal-tail");
    if (!mainEl) return;

    const fullText = (mainEl.textContent || "") + (tailEl ? tailEl.textContent || "" : "");
    const target = parseInt(fullText.replace(/\D/g, ""), 10);
    if (!target || target <= 0) return;

    const start = Math.round(target * 0.65);
    const duration = 700;
    const t0 = performance.now();

    function step(now) {
      const p = Math.min(1, (now - t0) / duration);
      const eased = 1 - Math.pow(1 - p, 3);
      const cur = Math.round(start + (target - start) * eased);
      const formatted = formatRupiahDigits(String(cur));
      if (tailEl && formatted.length > 4 && formatted.lastIndexOf(".") === formatted.length - 4) {
        mainEl.textContent = formatted.slice(0, -4);
        tailEl.textContent = formatted.slice(-4);
      } else {
        mainEl.textContent = formatted;
        if (tailEl) tailEl.textContent = "";
      }
      if (p < 1 && balEl.isConnected) {
        requestAnimationFrame(step);
      }
    }
    requestAnimationFrame(step);
  }

  document.addEventListener("DOMContentLoaded", () => {
    initBalanceVisibility();
    initAmountInputs(document);
    initSegmentedControls(document);
    syncOnlineBanner();
    registerServiceWorker();
    animateHeroBalance();
  });

  window.openSheet = openSheet;
  window.closeSheet = closeSheet;
  window.Finote = {
    openSheet,
    closeSheet,
    showToast,
    showDone,
    toggleBalance,
    initAmountInputs,
    initSegmentedControls,
  };
})();
