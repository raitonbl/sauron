(function () {
  var storageKey = "devlab-theme-color-mode";
  var announcementStorageKey = "devlab-announcement-dismissed";
  var root = document.documentElement;
  var script = document.currentScript;
  var defaultMode = (script && script.dataset.defaultMode) || "system";

  function isValidMode(mode) {
    return mode === "light" || mode === "dark" || mode === "system";
  }

  function getSystemTheme() {
    return window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches
      ? "dark"
      : "light";
  }

  function resolveTheme(mode) {
    return mode === "system" ? getSystemTheme() : mode;
  }

  function getStoredMode() {
    try {
      return localStorage.getItem(storageKey);
    } catch (_) {
      return null;
    }
  }

  if (!isValidMode(defaultMode)) {
    defaultMode = "system";
  }

  var storedMode = getStoredMode();
  var mode = isValidMode(storedMode) ? storedMode : defaultMode;

  root.dataset.themeDefault = defaultMode;
  root.dataset.themeMode = mode;
  root.dataset.theme = resolveTheme(mode);

  if (root.dataset.announcementKey) {
    try {
      if (localStorage.getItem(announcementStorageKey) === root.dataset.announcementKey) {
        root.dataset.announcementDismissed = "true";
      }
    } catch (_) {
      // Keep the announcement visible when persistent storage is unavailable.
    }
  }

  if (root.dataset.readerWidthDefault) {
    try {
      var storedReaderWidth = localStorage.getItem("devlab-reader-width");
      if (storedReaderWidth === "default" || storedReaderWidth === "wide") {
        root.dataset.readerWidth = storedReaderWidth;
      }
    } catch (_) {
      // Keep the configured default width when storage is unavailable.
    }
  }

  // Restore previously opened branches as the parser inserts them. The
  // active branch already has its initial open state in the generated HTML.
  if (script && script.dataset.restoreDocsNav !== undefined) {
    var docsState;
    try {
      docsState = JSON.parse(localStorage.getItem("devlab-docs-nav-state-v1"));
    } catch (_) {
      // Native disclosures still work when storage is unavailable.
    }

    if (docsState && Object.values(docsState).includes(true)) {
      var selector = "[data-docs-nav-disclosure]";
      var restoreOpen = function (disclosure) {
        var group = disclosure.parentElement;
        if (group && docsState[group.dataset.docsNavGroup] === true) {
          disclosure.open = true;
        }
      };
      var observer = new MutationObserver(function (records) {
        records.forEach(function (record) {
          record.addedNodes.forEach(function (node) {
            if (node.nodeType !== 1) return;
            if (node.matches(selector)) restoreOpen(node);
            node.querySelectorAll(selector).forEach(restoreOpen);
          });
        });
      });

      observer.observe(root, { childList: true, subtree: true });
      document.addEventListener("DOMContentLoaded", function () {
        observer.disconnect();
      }, { once: true });
    }
  }
})();
