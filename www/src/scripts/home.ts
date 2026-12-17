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

const downloads = document.querySelector<HTMLDialogElement>('.download-dialog')!;
const options = downloads.querySelector<HTMLElement>('.platform-options')!;
const cards = [...options.querySelectorAll<HTMLElement>('[data-platform]')];
function choosePlatform(platform = '') {
  cards.forEach(option => {
    option.classList.toggle('preferred', !!platform && option.dataset.platform!.startsWith(platform));
  });
  // Keep keyboard order aligned with the platform selected on the homepage.
  const rank = (card: HTMLElement) => Number(card.classList.contains('preferred'));
  options.append(...[...cards].sort((a, b) => rank(b) - rank(a)));
  downloads.showModal();
  downloads.scrollTop = 0;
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

// Keep floating links away from the mobile download buttons and refund slider.
if ('IntersectionObserver' in window) {
  const visibility = new IntersectionObserver(entries => {
    for (const entry of entries) entry.target.classList.toggle('in-view', entry.isIntersecting);
  });
  document.querySelectorAll('.actions, #insurance').forEach(section => visibility.observe(section));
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
