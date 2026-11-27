(function () {
  "use strict";

  var storageKey = "devlab-reader-width";
  var root = document.documentElement;
  var buttons = document.querySelectorAll("[data-reader-width-toggle]");

  if (!root || buttons.length === 0) {
    return;
  }

  function currentWidth() {
    if (root.dataset.readerWidth === "wide") {
      return "wide";
    }
    if (root.dataset.readerWidthDefault === "wide" && root.dataset.readerWidth !== "default") {
      return "wide";
    }
    return "default";
  }

  function syncButton(button, width) {
    var isWide = width === "wide";
    var wideLabel = button.getAttribute("data-reader-width-wide-label") || "Wide reading width";
    var normalLabel = button.getAttribute("data-reader-width-normal-label") || "Standard reading width";
    var label = isWide ? normalLabel : wideLabel;

    button.setAttribute("aria-pressed", isWide ? "true" : "false");
    button.setAttribute("aria-label", label);
    button.setAttribute("title", label);
  }

  function applyWidth(width) {
    var normalized = width === "wide" ? "wide" : "default";
    root.dataset.readerWidth = normalized;
    for (var i = 0; i < buttons.length; i++) {
      syncButton(buttons[i], normalized);
    }
  }

  applyWidth(currentWidth());

  for (var i = 0; i < buttons.length; i++) {
    var button = buttons[i];
    button.hidden = false;
    button.addEventListener("click", function () {
      var nextWidth = currentWidth() === "wide" ? "default" : "wide";
      applyWidth(nextWidth);
      try {
        localStorage.setItem(storageKey, nextWidth);
      } catch (_) {
        // Keep the active in-memory width when persistent storage is unavailable.
      }
    });
  }
})();
