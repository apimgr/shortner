// Vanilla JS progressive enhancement, per AI.md PART 16 "JavaScript
// Structure": ONE file, no framework, no build step. Every feature this
// file touches already works without JavaScript (native form POSTs,
// server-rendered success states) — this only improves the experience.
// All behavior hooks use data-js-* attributes, never inline onclick.
(function () {
  "use strict";

  var recoveryKey = "shortner_recovered";

  function setFormBusy(form, busy) {
    Array.from(form.elements).filter(function (element) { return element.type === "submit"; }).forEach(function (button) {
      if (busy) {
        if (button.dataset.idleMarkup === undefined && button.tagName !== "INPUT") {
          button.dataset.idleMarkup = button.innerHTML;
        }
        if (button.dataset.idleValue === undefined && button.tagName === "INPUT") {
          button.dataset.idleValue = button.value;
        }
        var loadingScript = document.querySelector("script[data-loading-label]");
        var loadingText = button.dataset.loadingText || (loadingScript && loadingScript.dataset.loadingLabel) || "Loading...";
        button.dataset.loadingText = loadingText;
        var width = button.getBoundingClientRect().width;
        if (width > 0) button.style.minWidth = Math.ceil(width) + "px";
        button.setAttribute("aria-busy", "true");
        button.setAttribute("aria-disabled", "true");
        if (button.tagName === "INPUT") button.value = loadingText;
        else button.textContent = loadingText;
      } else {
        button.removeAttribute("aria-busy");
        button.removeAttribute("aria-disabled");
        if (button.tagName === "INPUT" && button.dataset.idleValue !== undefined) {
          button.value = button.dataset.idleValue;
          delete button.dataset.idleValue;
        } else if (button.dataset.idleMarkup !== undefined) {
          button.innerHTML = button.dataset.idleMarkup;
          delete button.dataset.idleMarkup;
        }
        button.style.minWidth = "";
      }
    });
    if (busy) form.dataset.submitting = "true";
    else delete form.dataset.submitting;
  }

  document.addEventListener("submit", function (event) {
    var form = event.target;
    if (!(form instanceof HTMLFormElement)) return;
    if (form.method === "dialog") return;
    if (form.dataset.submitting) {
      event.preventDefault();
      event.stopImmediatePropagation();
      return;
    }
    setFormBusy(form, true);
  }, true);

  window.addEventListener("pageshow", function (event) {
    if (event.persisted) {
      document.querySelectorAll("form[data-submitting]").forEach(function (form) {
        setFormBusy(form, false);
      });
    }
  });

  function cacheOfflineStrings() {
    var element = document.getElementById("offline-strings");
    if (!element || !window.caches || typeof window.Response !== "function") return;
    var strings = {
      lang: element.getAttribute("data-lang") || "en",
      dir: element.getAttribute("data-dir") || "ltr",
      title: element.getAttribute("data-title") || "Offline",
      heading: element.getAttribute("data-heading") || "You are offline",
      message: element.getAttribute("data-message") || "This page could not be loaded and no cached copy is available. Check your connection and try again."
    };
    window.caches.open("shortner-offline-strings").then(function (cache) {
      return cache.put("/offline-strings.json", new Response(JSON.stringify(strings), {
        headers: { "Content-Type": "application/json" }
      }));
    }).catch(function () { return null; });
  }

  cacheOfflineStrings();

  function showBootFailure() {
    var main = document.createElement("main");
    var title = document.createElement("h1");
    var message = document.createElement("p");
    main.className = "container";
    title.textContent = "This page could not finish loading";
    message.textContent = "Reload the page or check your connection and try again.";
    main.append(title, message);
    document.body.replaceChildren(main);
  }

  function recoverStuckPage() {
    var alreadyRecovered = false;
    try {
      alreadyRecovered = window.sessionStorage.getItem(recoveryKey) === "1";
      if (!alreadyRecovered) window.sessionStorage.setItem(recoveryKey, "1");
    } catch (_) {
      alreadyRecovered = true;
    }
    if (alreadyRecovered) {
      showBootFailure();
      return;
    }

    var cleanup = [];
    if (navigator.serviceWorker) {
      cleanup.push(navigator.serviceWorker.getRegistrations().then(function (items) {
        return Promise.all(items.map(function (registration) { return registration.unregister(); }));
      }));
    }
    if (window.caches) {
      cleanup.push(window.caches.keys().then(function (keys) {
        return Promise.all(keys.map(function (key) { return window.caches.delete(key); }));
      }));
    }
    var timeout = new Promise(function (resolve) { window.setTimeout(resolve, 3000); });
    Promise.race([Promise.all(cleanup), timeout]).then(function () {
      window.location.reload();
    }, function () {
      window.location.reload();
    });
  }

  var bootTimer = window.setTimeout(recoverStuckPage, 10000);
  function finishInitialRender() { window.clearTimeout(bootTimer); }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", finishInitialRender, { once: true });
  } else {
    finishInitialRender();
  }

  // Translations for the handful of strings this file creates at runtime.
  // The page is already fully rendered in the active language by the
  // server; this catalog only covers text that does not exist in the
  // markup. It is fetched from /locales/{lang}.json (AI.md PART 30) and
  // every lookup carries the English fallback baked in below, so the UI
  // stays correct before the fetch resolves and if it never does.
  var strings = {};

  function t(key, fallback) {
    var value = strings[key];
    return typeof value === "string" && value !== "" ? value : fallback;
  }

  function flattenLocale(tree, prefix, out) {
    Object.keys(tree).forEach(function (key) {
      var value = tree[key];
      var path = prefix ? prefix + "." + key : key;
      if (value && typeof value === "object") {
        flattenLocale(value, path, out);
      } else if (typeof value === "string") {
        out[path] = value;
      }
    });
  }

  function loadLocale() {
    var lang = document.documentElement.getAttribute("lang");
    if (!lang || !window.fetch) {
      return;
    }
    window
      .fetch("/locales/" + encodeURIComponent(lang) + ".json", { credentials: "same-origin" })
      .then(function (response) {
        return response.ok ? response.json() : null;
      })
      .then(function (tree) {
        if (tree) {
          flattenLocale(tree, "", strings);
        }
      })
      .catch(function () {
        /* the English fallbacks already in the code stay in effect */
        return null;
      });
  }

  function registerServiceWorker() {
    var installButton = document.querySelector("[data-install-action]");
    var updateBanner = null;
    var offlineIndicator = document.getElementById("offline-indicator");
    var installPrompt = null;
    var updateAccepted = false;
    var reloading = false;
    function reloadOnce() {
      if (reloading) return;
      reloading = true;
      window.location.reload();
    }
    function isInstalledApp() {
      return window.matchMedia("(display-mode: standalone)").matches || window.navigator.standalone === true;
    }
    function createUpdateBanner() {
      var dock = document.getElementById("banner-dock");
      if (!dock) return null;
      var existing = dock.querySelector("[data-update-banner]");
      if (existing) return existing;
      var labels = dock.dataset;
      var banner = document.createElement("div");
      banner.className = "site-banner site-banner-info";
      banner.setAttribute("data-update-banner", "");
      banner.setAttribute("role", "status");
      banner.setAttribute("aria-live", "polite");
      var label = document.createElement("p");
      label.textContent = labels.updateAvailable;
      var updateButton = document.createElement("button");
      updateButton.type = "button";
      updateButton.className = "btn btn-primary btn-sm";
      updateButton.setAttribute("data-js-action", "update-app");
      updateButton.textContent = labels.updateNow;
      updateButton.addEventListener("click", updateApp);
      var laterButton = document.createElement("button");
      laterButton.type = "button";
      laterButton.className = "btn btn-secondary btn-sm";
      laterButton.setAttribute("data-js-action", "dismiss-update");
      laterButton.textContent = labels.updateLater;
      laterButton.addEventListener("click", function () { banner.hidden = true; });
      banner.append(label, updateButton, laterButton);
      dock.appendChild(banner);
      return banner;
    }
    function showWaitingUpdate(registration) {
      if (!registration.waiting || !navigator.serviceWorker.controller) return;
      if (!isInstalledApp()) {
        registration.waiting.postMessage({ type: "SKIP_WAITING" });
        return;
      }
      updateBanner = createUpdateBanner();
      if (updateBanner) updateBanner.hidden = false;
    }
    function updateApp() {
      updateAccepted = true;
      if (updateBanner) updateBanner.hidden = true;
      navigator.serviceWorker.ready.then(function (registration) {
        if (registration.waiting) {
          registration.waiting.postMessage({ type: "SKIP_WAITING" });
          window.setTimeout(reloadOnce, 5000);
        } else {
          reloadOnce();
        }
      }, reloadOnce);
    }
    function updateOnlineState() {
      if (offlineIndicator) offlineIndicator.hidden = navigator.onLine;
    }
    updateOnlineState();
    window.addEventListener("online", updateOnlineState);
    window.addEventListener("offline", updateOnlineState);
    if (installButton) {
      window.addEventListener("beforeinstallprompt", function (event) {
        event.preventDefault();
        installPrompt = event;
        installButton.hidden = false;
      });
      window.addEventListener("appinstalled", function () {
        installPrompt = null;
        installButton.hidden = true;
      });
      installButton.addEventListener("click", function () {
        if (!installPrompt) return;
        installPrompt.prompt();
        installPrompt.userChoice.then(function () {
          installPrompt = null;
          installButton.hidden = true;
        });
      });
    }
    if (window.location.protocol !== "https:" || !("serviceWorker" in navigator)) return;
    navigator.serviceWorker.addEventListener("controllerchange", function () {
      if (updateAccepted) reloadOnce();
    });
    window.addEventListener("load", function () {
      navigator.serviceWorker.register("/sw.js", { scope: "/" }).then(function (registration) {
        var variantTag = document.querySelector('meta[name="offline-variant"]');
        if (navigator.onLine && variantTag) {
          var variant = variantTag.getAttribute("content") || "";
          if (/^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$/.test(variant)) {
            navigator.serviceWorker.ready.then(function (readyRegistration) {
              var worker = navigator.serviceWorker.controller || readyRegistration.active;
              if (worker) worker.postMessage({ type: "OFFLINE_VARIANT", variant: variant });
            }).catch(function () { return null; });
          }
        }
        window.setInterval(function () {
          registration.update().catch(function () { return null; });
        }, 60 * 60 * 1000);
        showWaitingUpdate(registration);
        registration.addEventListener("updatefound", function () {
          var worker = registration.installing;
          if (!worker) return;
          worker.addEventListener("statechange", function () {
            if (worker.state === "installed" && navigator.serviceWorker.controller) {
              showWaitingUpdate(registration);
            }
          });
        });
      }).catch(function () {
        return null;
      });
    });
  }

  function enhanceAnnouncementDismissal() {
    document.querySelectorAll(".site-banner-dismiss").forEach(function (form) {
      form.addEventListener("submit", function (event) {
        event.preventDefault();
        var id = new FormData(form).get("id");
        if (!id) return;
        var cookie = document.cookie.match(/(?:^|;\s*)dismissed_announcements=([^;]*)/);
        var ids = cookie ? decodeURIComponent(cookie[1]).split(",").filter(Boolean) : [];
        if (ids.indexOf(id) === -1) ids.push(id);
        var secure = window.location.protocol === "https:" ? "; Secure" : "";
        document.cookie = "dismissed_announcements=" + encodeURIComponent(ids.join(",")) +
          "; path=/; max-age=31536000; samesite=lax" + secure;
        var banner = form.closest(".site-banner");
        var item = form.closest("[data-announcement-id]");
        if (item) item.remove();
        if (banner && !banner.querySelector(".site-banner-text")) banner.remove();
      });
    });
  }

  // Announces a message to assistive technology through the polite live
  // region rendered by every page layout. Screen readers read the new
  // text without moving focus; sighted users are unaffected.
  function announce(message) {
    var region = document.getElementById("live-region");
    if (!region) {
      return;
    }
    region.textContent = "";
    window.setTimeout(function () {
      region.textContent = message;
    }, 50);
  }

  var toastCounter = 0;
  var toastQueue = [];
  var activeToasts = new Map();
  var maxVisibleToasts = 5;

  function toastDuration(kind) {
    if (kind === "error") return 0;
    var container = document.getElementById("toast-container");
    var configured = Number(container && container.getAttribute(kind === "warning" ? "data-toast-warning-duration" : "data-toast-duration"));
    var fallback = kind === "warning" ? 5 : 3;
    return Number.isFinite(configured) && configured >= 0 ? configured * 1000 : fallback * 1000;
  }

  function renderToast(item) {
    var container = document.getElementById("toast-container");
    if (!container) return;
    var toast = document.createElement("div");
    toast.className = "toast toast-" + item.kind;
    toast.setAttribute("role", item.kind === "error" || item.kind === "warning" ? "alert" : "status");
    toast.setAttribute("aria-live", "polite");
    toast.setAttribute("data-toast-id", item.id);
    var icon = document.createElement("span");
    icon.className = "toast-icon";
    icon.setAttribute("aria-hidden", "true");
    icon.textContent = { success: "✓", error: "×", warning: "⚠", info: "ℹ" }[item.kind] || "ℹ";
    var text = document.createElement("span");
    text.className = "toast-message";
    text.textContent = item.message;
    var close = document.createElement("button");
    close.className = "toast-close";
    close.type = "button";
    close.setAttribute("aria-label", container.getAttribute("data-dismiss-label") || t("a11y.dismiss", "Dismiss"));
    close.textContent = "×";
    toast.appendChild(icon);
    toast.appendChild(text);
    toast.appendChild(close);
    var progress = document.createElement("div");
    progress.className = "toast-progress";
    toast.appendChild(progress);
    container.insertBefore(toast, container.firstChild);
    item.element = toast;
    item.remaining = item.duration;
    item.startedAt = Date.now();
    activeToasts.set(item.id, item);
    if (item.duration > 0) {
      item.timer = window.setTimeout(function () { dismissToast(item.id); }, item.duration);
    } else {
      progress.hidden = true;
    }
    toast.addEventListener("mouseenter", function () {
      if (!item.timer) return;
      window.clearTimeout(item.timer);
      item.timer = null;
      item.remaining = Math.max(0, item.remaining - (Date.now() - item.startedAt));
      progress.style.animationPlayState = "paused";
    });
    toast.addEventListener("mouseleave", function () {
      if (item.duration <= 0 || item.timer) return;
      item.startedAt = Date.now();
      progress.style.animationPlayState = "running";
      item.timer = window.setTimeout(function () { dismissToast(item.id); }, item.remaining);
    });
    toast.addEventListener("click", function (event) {
      event.preventDefault();
      dismissToast(item.id);
    });
  }

  function showToast(message, kind) {
    var container = document.getElementById("toast-container");
    if (!container) return null;
    var type = ["success", "error", "warning", "info"].indexOf(kind) >= 0 ? kind : "info";
    var item = { id: "toast-" + (++toastCounter), message: String(message), kind: type,
      duration: toastDuration(type) };
    if (activeToasts.size >= maxVisibleToasts) toastQueue.push(item);
    else renderToast(item);
    return item.id;
  }

  function dismissToast(id) {
    var item = activeToasts.get(id);
    if (!item) {
      var queued = toastQueue.findIndex(function (candidate) { return candidate.id === id; });
      if (queued >= 0) toastQueue.splice(queued, 1);
      return;
    }
    if (item.timer) window.clearTimeout(item.timer);
    item.element.remove();
    activeToasts.delete(id);
    if (toastQueue.length > 0) renderToast(toastQueue.shift());
  }

  function dismissAllToasts() {
    activeToasts.forEach(function (item) {
      if (item.timer) window.clearTimeout(item.timer);
      item.element.remove();
    });
    activeToasts.clear();
    toastQueue = [];
  }

  window.showToast = showToast;
  window.dismissToast = dismissToast;
  window.dismissAllToasts = dismissAllToasts;

  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape") {
      var container = document.getElementById("toast-container");
      var topToast = container && container.firstElementChild;
      if (topToast) dismissToast(topToast.getAttribute("data-toast-id"));
    }
  });

  function copyToClipboard(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(text);
    }
    var input = document.createElement("textarea");
    input.value = text;
    input.setAttribute("readonly", "");
    input.style.position = "absolute";
    input.style.left = "-9999px";
    document.body.appendChild(input);
    input.select();
    try {
      document.execCommand("copy");
    } catch (err) {
      /* best-effort fallback only */
    }
    document.body.removeChild(input);
    return Promise.resolve();
  }

  function enhanceVisibleTokenCopy() {
    if (!navigator.clipboard || typeof navigator.clipboard.writeText !== "function") return;
    document.querySelectorAll("[data-js-copy-visible-token][hidden]").forEach(function (button) {
      button.hidden = false;
    });
  }

  var THEME_ICONS = { dark: "☽", light: "☀", auto: "🔄" };

  function currentThemeClass(root) {
    if (root.classList.contains("theme-light")) {
      return "light";
    }
    if (root.classList.contains("theme-auto")) {
      return "auto";
    }
    return "dark";
  }

  function applyTheme(theme) {
    var root = document.documentElement;
    root.classList.remove("theme-dark", "theme-light", "theme-auto");
    root.classList.add("theme-" + theme);

    updateThemeToggle(theme);
  }

  function nextTheme(theme) {
    var order = ["dark", "light", "auto"];
    return order[(order.indexOf(theme) + 1) % order.length];
  }

  function updateThemeToggle(theme) {
    var form = document.querySelector(".theme-toggle-form");
    if (!form) return;
    var target = nextTheme(theme);
    var input = form.querySelector('input[name="theme"]');
    var button = form.querySelector(".theme-button");
    var label = form.getAttribute("data-theme-label-" + target) || target;
    if (input) input.value = target;
    if (button) {
      button.setAttribute("data-theme", theme);
      button.setAttribute("aria-label", label);
      button.setAttribute("title", label);
      var text = button.querySelector(".visually-hidden");
      if (text) text.textContent = label;
      var icon = button.querySelector("[data-theme-icon]");
      if (icon) icon.textContent = THEME_ICONS[theme] || THEME_ICONS.dark;
    }
  }

  document.querySelectorAll(".theme-toggle-form").forEach(function (form) {
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var target = nextTheme(currentThemeClass(document.documentElement));
      var data = new FormData(form);
      data.set("theme", target);
      fetch(form.action, {
        method: form.method || "POST",
        body: data,
        credentials: "same-origin"
      }).then(function (response) {
        if (!response.ok) throw new Error("Theme update failed");
        applyTheme(target);
      }).catch(function () {
        HTMLFormElement.prototype.submit.call(form);
      }).finally(function () {
        setFormBusy(form, false);
      });
    });
    updateThemeToggle(currentThemeClass(document.documentElement));
  });

  function openDialog(id) {
    var dialog = document.getElementById(id);
    if (dialog && typeof dialog.showModal === "function") {
      dialog.showModal();
    }
  }

  function closeDialog(dialog) {
    if (dialog && typeof dialog.close === "function") {
      dialog.close();
    }
  }

  function enhanceNavigation() {
    var toggle = document.getElementById("nav-toggle");
    var panel = document.getElementById("nav-panel");
    var nav = document.getElementById("navigation");
    if (!toggle || !panel) return;
    panel.inert = !toggle.checked;
    function updateCollapsedState() {
      if (!nav) return;
      var wide = window.matchMedia("(min-width: 768px)").matches;
      document.documentElement.classList.toggle("nav-collapsed", wide && nav.scrollWidth > nav.clientWidth);
    }
    updateCollapsedState();
    window.addEventListener("resize", updateCollapsedState);
    if (window.ResizeObserver && nav) {
      new ResizeObserver(updateCollapsedState).observe(nav);
    }
    toggle.addEventListener("change", function () {
      panel.inert = !toggle.checked;
      if (toggle.checked) {
        var firstLink = panel.querySelector("a");
        if (firstLink) firstLink.focus();
      }
    });
    document.addEventListener("keydown", function (event) {
      if (event.key !== "Escape" || !toggle.checked) return;
      toggle.checked = false;
      panel.inert = true;
      toggle.focus();
      toggle.dispatchEvent(new Event("change", { bubbles: true }));
    });
  }

  enhanceNavigation();

  document.querySelectorAll("[data-js-cookie-preferences]").forEach(function (link) {
    link.addEventListener("click", function (event) {
      var dialog = document.getElementById("cookie-preferences-modal");
      if (!dialog || typeof dialog.showModal !== "function") return;
      event.preventDefault();
      dialog.showModal();
    });
  });

  document.addEventListener("click", function (event) {
    var el = event.target.closest("[data-js-action]");
    if (!el) {
      return;
    }
    var action = el.getAttribute("data-js-action");

    switch (action) {
      // The checkbox and labels keep navigation usable without JavaScript;
      // enhanceNavigation adds keyboard focus and inert behavior when present.
      case "close-dialog":
        closeDialog(el.closest("dialog"));
        break;
      default:
        break;
    }

    if (el.hasAttribute("data-js-copy") || el.hasAttribute("data-js-copy-visible-token")) {
      var visibleToken = el.hasAttribute("data-js-copy-visible-token");
      var tokenCode = visibleToken ? el.parentElement.querySelector(".copy-value") : null;
      var value = visibleToken && tokenCode ? tokenCode.textContent.trim() : el.getAttribute("data-copy");
      copyToClipboard(value).then(function () {
        var copied = t("a11y.copied_to_clipboard", "Copied to clipboard");
        var copyText = el.querySelector(".copy-text");
        var originalText = copyText ? copyText.textContent : "";
        el.classList.add("is-copied");
        if (copyText) copyText.textContent = copied;
        window.setTimeout(function () {
          el.classList.remove("is-copied");
          if (copyText) copyText.textContent = originalText;
        }, 2000);
        showToast(copied, "success");
        announce(copied);
      }, function () {
        var failed = t("a11y.copy_failed", "Could not copy — please copy manually");
        showToast(failed, "error");
        announce(failed);
      });
    }
  });

  enhanceAnnouncementDismissal();

  // The cookie-consent banner is rendered server-side only when the request
  // carries no cookie_consent cookie (AI.md PART 16 "Server-side behavior":
  // no display:none, no reveal script), so there is nothing for JS to show
  // or hide here — its forms POST to /server/consent and work without JS.
  document.addEventListener("DOMContentLoaded", function () {
    loadLocale();
    registerServiceWorker();
    enhanceVisibleTokenCopy();

    // After a successful link creation (server-rendered success card),
    // offer a one-click copy of the new short URL.
    var successTitle = document.getElementById("home-success-title");
    var successCopy = successTitle ? successTitle.closest(".section-card").querySelector("[data-js-copy]") : null;
    if (successCopy) {
      successCopy.focus({ preventScroll: true });
    }

  });
})();
