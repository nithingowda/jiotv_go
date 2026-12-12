(() => {
  const apps = document.getElementById('ott-panel');
  const live = document.getElementById('live-panel');
  if (apps && live) {
    const showSection = () => {
      const browsingApps = location.hash === '#ott';
      apps.hidden = !browsingApps;
      live.hidden = browsingApps;
      for (const panel of [apps, live]) {
        const link = document.querySelector('nav a[href="#' + panel.id.split('-')[0] + '"]');
        link.classList.toggle('btn-primary', !panel.hidden);
        if (panel.hidden) link.removeAttribute('aria-current');
        else link.setAttribute('aria-current', 'page');
      }
    };
    window.addEventListener('hashchange', showSection);
    showSection();
  }

  const input = document.querySelector('[data-ott-search]');
  if (!input) return;
  const entries = Array.from(document.querySelectorAll('[data-ott-entry]'));
  const empty = document.querySelector('[data-ott-empty]');
  const liveOnly = document.querySelector('[data-live-only]');
  const filter = () => {
    const query = input.value.trim().toLowerCase();
    for (const entry of entries) {
      const name = entry.querySelector('strong, h2').textContent.toLowerCase();
      entry.hidden = !name.includes(query) ||
        (liveOnly?.checked === true && !entry.hasAttribute('data-live-channel'));
    }
    if (liveOnly) {
      empty.textContent = liveOnly.checked
        ? 'No matching live channels in this catalogue.'
        : 'No matching titles.';
    }
    empty.hidden = entries.some(entry => !entry.hidden);
  };
  input.addEventListener('input', filter);
  liveOnly?.addEventListener('change', filter);
  filter();
})();
