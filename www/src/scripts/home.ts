// Homepage behavior: language menu, download chooser, copy button, sticky
// header state and scroll reveals. Every feature degrades to static content.
const language = document.querySelector<HTMLDetailsElement>('#site-language');
language?.addEventListener('keydown', event => {
  if (event.key === 'Escape' && language.open) {
    event.preventDefault();
    language.open = false;
    language.querySelector('summary')?.focus();
  }
});
document.addEventListener('click', event => {
  if (language && event.target instanceof Node && !language.contains(event.target)) language.open = false;
});
const root = document.documentElement;
const menu = document.querySelector<HTMLButtonElement>('#menu')!;
const navPanel = document.querySelector<HTMLElement>('#navigation')!;
const theme = document.querySelector<HTMLButtonElement>('#theme')!;
function syncTheme() {
  const dark = root.dataset.theme === 'dark';
  theme.setAttribute('aria-pressed', String(dark));
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark ? '#141313' : '#ffffff');
}
syncTheme();
theme.addEventListener('click', () => {
  root.dataset.theme = root.dataset.theme === 'dark' ? 'light' : 'dark';
  syncTheme();
  try { localStorage.setItem('ccbox-theme', root.dataset.theme); } catch {}
});

function setMenu(open: boolean) {
  menu.setAttribute('aria-expanded', String(open));
  navPanel.classList.toggle('open', open);
}
menu.addEventListener('click', () => setMenu(!navPanel.classList.contains('open')));
document.addEventListener('click', event => {
  const target = event.target;
  if (target instanceof Element && !menu.contains(target) && (!navPanel.contains(target) || target.closest('a'))) setMenu(false);
});
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && !event.defaultPrevented && navPanel.classList.contains('open')) {
    setMenu(false);
    menu.focus();
  }
});

// Leave every shortcut equally prominent on mobile and unknown systems.
function desktopPlatform() {
  const agent = navigator.userAgent;
  if (/Android|Mobile|CrOS/i.test(agent)) return;
  if (/Windows NT/i.test(agent)) return 'Windows';
  if (/Macintosh/i.test(agent) && navigator.maxTouchPoints < 2) return 'macOS';
  if (/Linux/i.test(agent)) return 'Linux';
}
const preferred = desktopPlatform();
if (preferred) {
  const actions = document.querySelector<HTMLElement>('.actions')!;
  for (const link of actions.querySelectorAll<HTMLAnchorElement>('[data-download-open]')) {
    if (link.dataset.downloadOpen === preferred) actions.prepend(link);
    else link.classList.add('outline');
  }
}

const downloads = document.querySelector<HTMLDialogElement>('.download-dialog')!;
const ua = navigator.userAgent;
const system = /Android|iPhone|iPad/.test(ua) ? '' : /Windows/.test(ua) ? 'Windows' : /Macintosh/.test(ua) ? 'macOS' : /Linux/.test(ua) ? 'Linux' : '';
for (const tag of downloads.querySelectorAll<HTMLElement>('.platform-recommend')) {
  const platform = tag.closest<HTMLElement>('[data-platform]')?.dataset.platform;
  // A Mac UA cannot reliably distinguish the two chip families.
  tag.hidden = !system || !(platform === system || (system === 'macOS' && platform === 'macOS Intel'));
}
for (const button of downloads.querySelectorAll<HTMLButtonElement>('[data-copy-hash]')) {
  const original = button.textContent;
  button.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(button.dataset.copyHash!);
      button.textContent = button.dataset.copied!;
      setTimeout(() => { button.textContent = original; }, 1800);
    } catch { window.prompt('SHA-256', button.dataset.copyHash); }
  });
}
const otherPlatforms = downloads.querySelector<HTMLButtonElement>('[data-all-platforms]')!;
const cards = [...downloads.querySelectorAll<HTMLElement>('[data-platform]')];
function showPlatforms(platform = '') {
  // Both Mac architectures stay visible until the user chooses the installer.
  for (const card of cards) card.hidden = !card.dataset.platform!.startsWith(platform);
  downloads.classList.toggle('single-platform', cards.filter(card => !card.hidden).length === 1);
  downloads.querySelector<HTMLElement>('.mobile-platforms')!.hidden = !!platform;
  downloads.querySelector<HTMLElement>('[data-chooser-title]')!.hidden = !!platform;
  downloads.querySelector<HTMLElement>('[data-download-title]')!.hidden = !platform;
  downloads.querySelector<HTMLElement>('[data-mac-hint]')!.hidden = !!platform && platform !== 'macOS';
  otherPlatforms.hidden = !platform;
  downloads.scrollTop = 0;
}
otherPlatforms.addEventListener('click', () => {
  showPlatforms();
  downloads.querySelector<HTMLElement>('#platform-title')!.focus();
});
function choosePlatform(platform = '') {
  showPlatforms(platform);
  downloads.showModal();
}
document.querySelectorAll<HTMLAnchorElement>('[data-download-open]').forEach(link => {
  link.addEventListener('click', event => {
    event.preventDefault();
    choosePlatform(link.dataset.downloadOpen);
  });
});
let openedFromHash = false;
const openDownloadHash = () => {
  if (location.hash !== '#download' || downloads.open) return;
  openedFromHash = true;
  choosePlatform();
};
window.addEventListener('hashchange', openDownloadHash);
openDownloadHash();
downloads.addEventListener('close', () => {
  // A delayed close from a platform button must not clear a new deep link.
  if (downloads.open || !openedFromHash) return;
  openedFromHash = false;
  if (location.hash === '#download') history.replaceState(null, '', location.pathname + location.search);
});

const tour = document.querySelector<HTMLDialogElement>('.tour')!;
const slides = [...tour.querySelectorAll('figure')];
let current = 0;
function showSlide(index: number) {
  current = (index + slides.length) % slides.length;
  slides.forEach((slide, i) => { slide.hidden = i !== current; });
}
document.querySelectorAll('[data-tour]').forEach(link => link.addEventListener('click', event => {
  event.preventDefault();
  showSlide(0);
  tour.showModal();
}));
tour.querySelectorAll<HTMLButtonElement>('[data-slide]').forEach(button => {
  button.addEventListener('click', () => showSlide(current + Number(button.dataset.slide)));
});
tour.addEventListener('keydown', event => {
  if (event.key === 'ArrowLeft') showSlide(current - 1);
  if (event.key === 'ArrowRight') showSlide(current + 1);
});
for (const dialog of [tour, downloads]) {
  dialog.addEventListener('click', event => {
    if (event.target !== dialog) return;
    const bounds = dialog.getBoundingClientRect();
    if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) dialog.close();
  });
}
document.querySelectorAll<HTMLButtonElement>('[data-copy-target]').forEach(button => {
  const source = document.getElementById(button.dataset.copyTarget!);
  const label = button.querySelector('span')!;
  const original = label.textContent;
  if (!source || !navigator.clipboard) return;
  button.hidden = false;
  button.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(source.textContent!.trim());
      label.textContent = button.dataset.copied!;
      button.classList.add('is-copied');
      setTimeout(() => { label.textContent = original; button.classList.remove('is-copied'); }, 1800);
    } catch {
      const range = document.createRange();
      range.selectNodeContents(source);
      const selection = window.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(range);
    }
  });
});

const header = document.querySelector<HTMLElement>('.site-header');
const onScroll = () => header?.classList.toggle('is-scrolled', window.scrollY > 8);
window.addEventListener('scroll', onScroll, { passive: true });
onScroll();

// Keep floating links away from the mobile download buttons and package details.
if ('IntersectionObserver' in window) {
  const visibility = new IntersectionObserver(entries => {
    for (const entry of entries) entry.target.classList.toggle('in-view', entry.isIntersecting);
  });
  document.querySelectorAll('.actions, #download').forEach(section => visibility.observe(section));
}
const reveals = document.querySelectorAll<HTMLElement>('[data-reveal]');
if ('IntersectionObserver' in window && !matchMedia('(prefers-reduced-motion: reduce)').matches) {
  const observer = new IntersectionObserver(entries => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;
      entry.target.classList.add('is-visible');
      observer.unobserve(entry.target);
    }
  }, { rootMargin: '0px 0px -8% 0px' });
  reveals.forEach(element => observer.observe(element));
} else {
  reveals.forEach(element => element.classList.add('is-visible'));
}
