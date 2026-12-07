document.addEventListener("DOMContentLoaded", () => {
  const pasteBtn = document.getElementById("paste-btn");
  const urlInput = document.getElementById("url-input");

  if (pasteBtn && urlInput && navigator.clipboard) {
    pasteBtn.addEventListener("click", async () => {
      try {
        const text = await navigator.clipboard.readText();
        if (text) {
          urlInput.value = text.trim();
          urlInput.focus();
        }
      } catch {
        urlInput.focus();
      }
    });
  }
});
