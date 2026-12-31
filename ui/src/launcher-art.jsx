import React from "react";

function BrowserArt() {
  return <>
    <g transform="translate(10 16)">
      <rect y="3" width="76" height="54" rx="8" fill="#b4aca2" />
      <rect width="76" height="54" rx="8" fill="url(#launch-web)" stroke="#b9afa6" />
      <path d="M1 14h74" stroke="#c6beb5" />
      <circle cx="8" cy="7" r="2" fill="#d47955" />
      <circle cx="14" cy="7" r="2" fill="#c8bdb3" />
      <circle cx="20" cy="7" r="2" fill="#c8bdb3" />
      <rect x="29" y="5" width="39" height="4" rx="2" fill="#ded8d2" />
      <path d="M10 24h26M10 31h18M10 38h22" stroke="#cfc8bf" strokeWidth="3.5" strokeLinecap="round" />
    </g>
    <g transform="translate(71 54)">
      <circle cy="2" r="23" fill="#9b553b" />
      <circle r="23" fill="url(#launch-globe)" />
      <g fill="none" stroke="#ffe7d7" strokeWidth="1.55">
        <ellipse rx="10" ry="22.5" />
        <path d="M-22.5 0h45M-19-12Q0-6 19-12M-19 12Q0 6 19 12" />
      </g>
    </g>
  </>;
}

function DesktopArt() {
  return <g transform="translate(13 10)">
    <path d="M30 53h18l2 14 10 4v3H18v-3l10-4Z" fill="#a59c93" />
    <path d="M30 53h18l2 14H28Z" fill="#c0b7ae" />
    <path d="M18 71l10-4h22l10 4Z" fill="#f0ebe4" />
    <rect y="2" width="78" height="58" rx="7" fill="#aba197" />
    <rect width="78" height="58" rx="7" fill="url(#launch-desktop)" stroke="#b5ada5" />
    <rect x="2.5" y="2.5" width="73" height="46" rx="5" fill="#484440" />
    <rect x="5" y="5" width="68" height="41" rx="3" fill="#fbede0" />
    <g transform="translate(39 25.5)" fill="#cb704e">
      {Array.from({ length: 12 }, (_, i) =>
        <path key={i} transform={`rotate(${30 * i})`} d="M-1.6 1L-2-14.6 1.4-15 1.6 1Z" />)}
    </g>
    <circle cx="39" cy="53" r="1.5" fill="#aca297" />
  </g>;
}

function TerminalArt() {
  return <g transform="translate(11 21)">
    <rect x="7" y="-7" width="76" height="54" rx="8" fill="#e2b398" stroke="#c58e73" />
    <rect y="3" width="76" height="56" rx="8" fill="#282624" />
    <rect width="76" height="56" rx="8" fill="url(#launch-code)" stroke="#736e68" />
    <path d="M1 14h74" stroke="#ffffff" strokeOpacity=".15" />
    <circle cx="9" cy="7" r="2" fill="#efa17c" />
    <circle cx="15" cy="7" r="2" fill="#aea9a3" />
    <circle cx="21" cy="7" r="2" fill="#aea9a3" />
    <path d="M16 25l10 9-10 9" fill="none" stroke="#fff5ec" strokeWidth="4.5" strokeLinejoin="round" strokeLinecap="round" />
    <rect x="33" y="41" width="18" height="4" rx="1" fill="#efa17c" />
  </g>;
}

function CodexArt() {
  return <g transform="translate(11 14)">
    <rect y="4" width="82" height="62" rx="15" fill="#294b60" />
    <rect width="82" height="62" rx="15" fill="#4685aa" />
    <path d="M27 20 15 31l12 11m28-22 12 11-12 11M45 15l-8 32" stroke="#e6f5fc" strokeWidth="5" strokeLinecap="round" strokeLinejoin="round" />
  </g>;
}

function AntigravityArt() {
  return <g transform="translate(11 14)">
    <rect y="4" width="82" height="62" rx="15" fill="#3f4750" />
    <rect width="82" height="62" rx="15" fill="#262e39" />
    <path d="M16 46Q27 46 35 23" stroke="#73bbfd" strokeWidth="7" strokeLinecap="round" />
    <path d="M35 23Q41 5 48 26" stroke="#fdd083" strokeWidth="7" strokeLinecap="round" />
    <path d="M48 26Q55 46 66 46" stroke="#76d1ad" strokeWidth="7" strokeLinecap="round" />
  </g>;
}

const artwork = { web: BrowserArt, desktop: DesktopArt, code: TerminalArt, codex: CodexArt, antigravity: AntigravityArt };

export function LauncherArt({ kind }) {
  const Drawing = artwork[kind];
  const terminal = kind === "code";
  return <svg className="cc-launcher-art" aria-hidden="true" viewBox="0 0 104 94" fill="none">
    <defs>
      <linearGradient id={`launch-${kind}`} x2=".35" y2="1">
        <stop stopColor={terminal ? "#68645f" : "#fffefb"} />
        <stop offset="1" stopColor={terminal ? "#383632" : "#e2dcd4"} />
      </linearGradient>
      {kind === "web" && <radialGradient id="launch-globe" cx=".35" cy=".23" r=".8">
        <stop stopColor="#eaa17c" /><stop offset="1" stopColor="#c36645" />
      </radialGradient>}
    </defs>
    <Drawing />
  </svg>;
}
