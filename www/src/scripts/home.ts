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

function setMenu(open: boolean, keyboard = false) {
  menu.setAttribute('aria-expanded', String(open));
  navPanel.classList.toggle('open', open);
  if (open && keyboard) navPanel.querySelector<HTMLAnchorElement>('.primary-links a')?.focus({ preventScroll: true });
}
menu.addEventListener('click', event => setMenu(!navPanel.classList.contains('open'), event.detail === 0));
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
const osOptions = [...downloads.querySelectorAll<HTMLButtonElement>('[data-os]')];
const chips = [...downloads.querySelectorAll<HTMLButtonElement>('[data-chip]')];
const installers = [...downloads.querySelectorAll<HTMLElement>('[data-platform]')];
const editionButtons = [...downloads.querySelectorAll<HTMLButtonElement>('[data-edition]')];
const explanation = downloads.querySelector<HTMLElement>('#setup-preview')!;
const terms = downloads.querySelector<HTMLElement>('.trial-terms')!;
const mac = downloads.querySelector<HTMLElement>('[data-mac]')!;
function selectEdition(value?: string) {
  for (const button of editionButtons) button.setAttribute('aria-pressed',String(button.dataset.edition===value));
  for (const row of explanation.querySelectorAll<HTMLElement>('[data-steps]')) row.hidden=row.dataset.steps!==value;
  explanation.hidden = value === undefined;
}
function selectOS(system:string, chip?:string) {
  mac.hidden = system !== 'macOS';
  for(const button of osOptions) button.setAttribute('aria-pressed',String(button.dataset.os===system));
  if(system==='macOS' && chips.length===1) chip=chips[0].dataset.chip;
  for(const button of chips) button.setAttribute('aria-pressed',String(button.dataset.chip===chip));
  for(const option of installers) option.hidden=option.dataset.platform!==(system==='macOS'?chip:system);
  downloads.querySelector<HTMLElement>('[data-select-chip]')!.hidden=system!=='macOS'||!!chip;
  selectEdition();
}
osOptions.forEach(btn=>btn.onclick=()=>selectOS(btn.dataset.os!));
chips.forEach(btn=>btn.onclick=()=>selectOS('macOS',btn.dataset.chip));
editionButtons.forEach(btn=>btn.onclick=()=>{
  selectEdition(btn.getAttribute('aria-pressed')==='true'?undefined:btn.dataset.edition);
  if (!explanation.hidden) explanation.scrollIntoView({block:'nearest'});
});
function choosePlatform(platform=preferred || 'Windows', trial=false) {
  selectOS(platform);
  terms.hidden = !trial;
  const preview = downloads.querySelector<HTMLElement>('#trial')!;
  if (trial) preview.prepend(terms);
  downloads.showModal();
  downloads.scrollTop = 0;
  downloads.querySelector<HTMLElement>('#platform-title')!.focus({preventScroll:true});
}
document.querySelectorAll<HTMLAnchorElement>('[data-download-open]').forEach(link => {
  link.addEventListener('click', event => {
    event.preventDefault();
    choosePlatform(link.dataset.downloadOpen);
  });
});
let openedFromHash = false;
const openDownloadHash = () => {
  const trial = location.hash === '#trial';
  if ((!trial && location.hash !== '#download') || downloads.open) return;
  openedFromHash = true;
  choosePlatform(undefined, trial);
};
window.addEventListener('hashchange', openDownloadHash);
openDownloadHash();
downloads.addEventListener('close', () => {
  // A delayed close from a platform button must not clear a new deep link.
  if (downloads.open || !openedFromHash) return;
  openedFromHash = false;
  if (location.hash === '#download' || location.hash === '#trial') history.replaceState(null, '', location.pathname + location.search);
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
  showSlide(Number((link as HTMLElement).dataset.tour || currentFrame));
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
const header = document.querySelector<HTMLElement>('.site-header');
const shortcuts = [...navPanel.querySelectorAll<HTMLAnchorElement>('.primary-links a[href^="#"]')]
  .map(link => ({ link, section: document.getElementById(link.hash.slice(1))! }));
function onScroll() {
  const marker = Math.max(90, innerHeight * .25);
  const active = shortcuts.find(({ section }) => {
    const { top, bottom } = section.getBoundingClientRect();
    return top <= marker && bottom > marker;
  });
  header?.classList.toggle('is-scrolled', window.scrollY > 8);
  for (const item of shortcuts) {
    if (item === active) {
      if (!item.link.hasAttribute('aria-current')) item.link.setAttribute('aria-current', 'location');
    }
    else item.link.removeAttribute('aria-current');
  }
}
window.addEventListener('resize', onScroll);
window.addEventListener('scroll', onScroll, { passive: true });
onScroll();

// The animation illustrates the client sequence. No host information is read.
const scan = document.querySelector<HTMLElement>('[data-scan]')!;
const rows = [...scan.querySelectorAll<HTMLElement>('.scan-row')];
const track = scan.querySelector<HTMLElement>('.roll-inner')!;
const replay = scan.querySelector<HTMLButtonElement>('.replay')!;
const reduce = matchMedia('(prefers-reduced-motion: reduce)');
let timer: number|undefined;
function step(n:number) {
  const complete=n===rows.length;
  scan.classList.toggle('ready',complete);
  scan.querySelector<HTMLElement>('[data-phase]')!.textContent = complete?scan.dataset.done!:scan.dataset.busy!;
  scan.querySelector<HTMLElement>('[data-total]')!.textContent=String(n);
  scan.style.setProperty('--progress',100*n/rows.length+'%');
  track.style.transform='translateY(-'+Math.max(0,Math.min(n-3,rows.length-4))*100/rows.length+'%)';
  rows.forEach((row,i)=>{row.classList.toggle('pending',i>=n);row.classList.toggle('active',i===n)});
}
function play() {
  clearInterval(timer);
  if(reduce.matches) {step(rows.length);return;}
  let n=0;
  step(n);
  timer=window.setInterval(()=>{step(++n);if(n===rows.length) clearInterval(timer)},380);
}
step(rows.length);
replay.onclick=play;
if('IntersectionObserver' in window && !reduce.matches) {
  const observer=new IntersectionObserver(entries=>{
    if(entries.some(entry=>entry.isIntersecting)){observer.disconnect();play()}
  },{threshold:.3});
  observer.observe(scan);
}
reduce.addEventListener('change',()=>{clearInterval(timer);step(rows.length)});
const topics=[...document.querySelectorAll<HTMLButtonElement>('[data-topic]')];
const examples=[...document.querySelectorAll<HTMLElement>('[data-example]')];
topics.forEach((topic,i)=>topic.onclick=()=>{
  topics.forEach((t,j)=>{t.setAttribute('aria-expanded',String(j===i));examples[j].hidden=j!==i});
});
const gallery = [...document.querySelectorAll<HTMLButtonElement>('[data-frame]')];
let currentFrame = 0;
gallery.forEach((btn,i)=>btn.onclick=()=>{
  const photo = slides[i].querySelector('img')!;
  const cover = document.querySelector<HTMLAnchorElement>('#preview a')!;
  const img = cover.querySelector('img')!;
  img.src=photo.src;
  img.alt=photo.alt;
  cover.href=photo.src;
  currentFrame=i;
  gallery.forEach((b,j)=>b.setAttribute('aria-pressed',String(i===j)));
});
