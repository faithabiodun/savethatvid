document.addEventListener("DOMContentLoaded", () => {
  const urlInput = document.getElementById("url-input");
  const pasteBtn = document.getElementById("paste-btn");
  const pasteLabel = document.getElementById("paste-label");
  const heroTitle = document.getElementById("hero-title");
  const heroSubtitle = document.getElementById("hero-subtitle");
  const tabButtons = document.querySelectorAll(".tab-btn");

  const syncPasteButton = () => {
    if (!urlInput || !pasteLabel) return;
    pasteLabel.textContent = urlInput.value.trim() ? "Clear" : "Paste";
  };

  if (pasteBtn && urlInput) {
    urlInput.addEventListener("input", syncPasteButton);

    pasteBtn.addEventListener("click", async () => {
      if (urlInput.value.trim()) {
        urlInput.value = "";
        syncPasteButton();
        urlInput.focus();
        return;
      }

      if (navigator.clipboard && navigator.clipboard.readText) {
        try {
          const text = await navigator.clipboard.readText();
          if (text) {
            urlInput.value = text.trim();
            syncPasteButton();
          }
        } catch {
          urlInput.focus();
        }
      } else {
        urlInput.focus();
      }
    });
  }

  tabButtons.forEach((btn) => {
    btn.addEventListener("click", () => {
      tabButtons.forEach((b) => {
        b.classList.remove("is-active");
        b.setAttribute("aria-selected", "false");
      });

      btn.classList.add("is-active");
      btn.setAttribute("aria-selected", "true");

      if (heroTitle && btn.dataset.title) {
        heroTitle.textContent = btn.dataset.title;
      }
      if (heroSubtitle && btn.dataset.subtitle) {
        heroSubtitle.textContent = btn.dataset.subtitle;
      }
      if (urlInput && btn.dataset.placeholder) {
        urlInput.placeholder = btn.dataset.placeholder;
      }
    });
  });
});
