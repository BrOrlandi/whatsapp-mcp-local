package panel

import (
	"runtime"
	"strings"
)

// The stylesheet is v1's, unchanged, so the local panel and the hosted one
// look like the same product; extraCSS adds only what v1 has no page for: the
// WhatsApp-style previews and the pairing code.

const darkPalette = `
--bg:#0a1513;--surface:#11211d;--surface-soft:#152b26;--surface-sunken:#0d1b18;--border:#23413a;--border-strong:#2f544b;
--text:#e4f1ec;--text-soft:#cbe0d8;--muted:#a7c0b8;
--tile-ink-bg:var(--surface-soft);--tile-ink:var(--text);
--brand:#2fc9a0;--brand-strong:#4adcb4;--brand-ink:#04211b;--brand-soft:#123029;
--accent:#e8c860;--accent-soft:#2d2610;
--danger:#ffaea7;--danger-bg:#361917;--danger-border:#67312e;
--ok:#6fdcaa;--ok-bg:#0f3526;--ok-border:#1d5a40;
--warn:#f2ce85;--warn-bg:#352a10;--off:#a4b9bf;--off-bg:#1a292d;
--shadow:0 1px 2px rgba(0,0,0,.4),0 8px 24px rgba(0,0,0,.3);
--shadow-lift:0 12px 40px rgba(0,0,0,.5);
`

const darkMarker = "/*dark-palette*/"

var stylesheet = strings.NewReplacer(darkMarker, darkPalette).Replace(baseCSS + extraCSS)

// pageStylesheet is the stylesheet a page carries; app is true for the
// desktop app's own pages.
func pageStylesheet(app bool) string {
	return stylesheet + pageTransition(goos, app)
}

// goos is the system the pages are made for; a variable so the tests can
// render the Linux app's pages on any system.
var goos = runtime.GOOS

// pageTransition cross-fades a language change into the same page in the new
// language, where the browser can (theme.js lets no other navigation do it).
//
// Not in the desktop app on Linux: its window is WebKitGTK, which crashes the
// whole app (SIGSEGV inside libwebkit2gtk, seen on 2.50.4 and 2.52.6) on any
// navigation while a cross-document view transition is on, the language
// change's own included, and on the ones theme.js skips. Every link in the
// panel closed the app. There the new page fades in instead, a plain
// animation on the mark theme.js sets before the first paint after a language
// change. The server version, opened in a browser, keeps the cross-fade.
func pageTransition(goos string, app bool) string {
	if goos == "linux" && app {
		return "@media (prefers-reduced-motion:no-preference){[data-language-fade] body{animation:language-fade .2s ease-out}}@keyframes language-fade{from{opacity:0}}\n"
	}
	return "@media (prefers-reduced-motion:no-preference){@view-transition{navigation:auto}::view-transition-group(root){animation-duration:.2s}}\n"
}

const baseCSS = `*,*::before,*::after{box-sizing:border-box}
:root{
color-scheme:light dark;
--bg:#eef3f1;--surface:#fff;--surface-soft:#f4f9f7;--surface-sunken:#e9f0ed;--border:#dbe6e1;--border-strong:#c3d5cd;
--text:#10241c;--text-soft:#2c443d;--muted:#54695f;
--tile-ink-bg:#000;--tile-ink:#fff;
--brand:#0b6b5d;--brand-strong:#08776a;--brand-ink:#fff;--brand-soft:#e3f3ef;
--accent:#7d5e00;--accent-soft:#f8eec4;
--danger:#96201f;--danger-bg:#fdeceb;--danger-border:#f0c6c3;
--ok:#0b6b45;--ok-bg:#e1f4ea;--ok-border:#b6e0c9;
--warn:#7a5200;--warn-bg:#fbf0d6;--off:#4f646b;--off-bg:#e8eef0;
--radius:14px;--radius-sm:10px;--ring:#12a08c;
--shadow:0 1px 2px rgba(16,36,28,.06),0 8px 24px rgba(16,36,28,.06);
--shadow-lift:0 12px 40px rgba(16,36,28,.18);
}
@media (prefers-color-scheme:dark){:root:not([data-theme=light]){/*dark-palette*/}}
:root[data-theme=light]{color-scheme:light}
:root[data-theme=dark]{color-scheme:dark;/*dark-palette*/}
html{-webkit-text-size-adjust:100%}
body{margin:0;background:var(--bg);color:var(--text);font:16px/1.6 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
h1,h2,h3{line-height:1.25;margin:0;color:var(--text)}
h1{font-size:clamp(1.35rem,1.1rem + 1.2vw,1.7rem)}
.ask{font-weight:600;margin-bottom:.6em;overflow-wrap:anywhere}
.ask__who{font-weight:800;color:var(--brand)}
h2{font-size:1.15rem}
h3{font-size:.95rem;text-transform:uppercase;letter-spacing:.06em;color:var(--muted)}
p{margin:.6em 0}
a{color:var(--brand-strong)}
code{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:.88em;background:var(--surface-sunken);border:1px solid var(--border);padding:1px 5px;border-radius:5px;overflow-wrap:anywhere}
pre{position:relative;overflow:auto;background:#07201b;color:#dffff4;padding:14px 16px;border-radius:var(--radius-sm);font-size:.85rem;line-height:1.55;margin:0}
pre code{background:none;border:0;padding:0;color:inherit;font-size:1em}

/* ---- shell ---- */
.shell{max-width:1000px;margin:0 auto;padding:0 clamp(16px,4vw,24px) 72px}
.masthead{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px;padding:20px 0 14px}
.masthead__tools{display:flex;align-items:center;gap:8px}
.gear{display:inline-grid;place-items:center;width:38px;height:38px;border:1px solid var(--border-strong);border-radius:var(--radius-sm);background:var(--surface);color:var(--muted)}
.gear:hover{background:var(--surface-soft);color:var(--text)}
.gear[aria-current=page]{background:var(--brand-soft);border-color:var(--brand);color:var(--brand)}
.gear .icon{width:20px;height:20px}
.signout{margin:0}
.brand{display:flex;align-items:center;gap:12px;min-width:0;text-decoration:none;color:inherit}
.brand__mark{width:38px;height:38px;flex:none}
.brand__mark svg{width:100%;height:100%;display:block}
.brand__name{font-weight:700;font-size:1rem;color:var(--brand);letter-spacing:-.01em}
/* ---- tools (documentação) ---- */
.tools{display:grid;gap:14px;margin-top:24px}
.tool{border:1px solid var(--border);border-radius:var(--radius);background:var(--surface);box-shadow:var(--shadow);overflow:hidden}
.tool__head{display:flex;flex-wrap:wrap;align-items:baseline;gap:10px;padding:16px 18px 0}
.tool__name{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-weight:700;color:var(--brand);font-size:1rem}
.tool__desc{margin:0;padding:8px 18px 16px;color:var(--text-soft);font-size:.95rem;line-height:1.7;max-width:76ch}
.tool__args{margin:0;padding:14px 18px 16px;list-style:none;display:grid;gap:12px;border-top:1px solid var(--border);background:var(--surface-soft)}
.tool__arg{display:flex;flex-wrap:wrap;gap:8px;align-items:baseline;font-size:.9rem;line-height:1.65}
.tool__argname{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-weight:600;color:var(--text)}
.tool__type{color:var(--muted);font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:.82rem}
.tool__req{font-size:.7rem;text-transform:uppercase;letter-spacing:.06em;font-weight:700;color:var(--warn)}
.tool__argdesc{color:var(--text-soft);flex:1 1 240px;min-width:0}

/* ---- recipes ---- */
.recipes{display:grid;gap:20px;margin-top:24px}
.recipe{border:1px solid var(--border);border-radius:var(--radius);background:var(--surface);box-shadow:var(--shadow);overflow:hidden}
.recipe__head{padding:clamp(18px,3vw,22px) clamp(18px,3vw,24px) 0}
.recipe__title{margin:0 0 10px;font-size:1.18rem;letter-spacing:-.01em}
.recipe__summary{margin:0;color:var(--text-soft);font-size:.97rem;line-height:1.75;max-width:68ch}
.recipe__meta{display:flex;flex-wrap:wrap;gap:8px;padding:16px clamp(18px,3vw,24px) 20px}
.recipe__tool{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:.78rem;line-height:1.5;padding:4px 10px;border-radius:999px;background:var(--surface-soft);border:1px solid var(--border-strong);color:var(--text-soft)}
.recipe__tool--when{font-family:inherit;background:var(--brand-soft);border-color:var(--brand-soft);color:var(--brand-strong);font-weight:600}
.recipe__prompt{padding:0 clamp(18px,3vw,24px) clamp(18px,3vw,22px)}
.recipe__prompt .snippet{margin:0}
.recipe__prompt pre{border:1px solid var(--border)}
.recipe__caveat{margin:0;padding:14px clamp(18px,3vw,24px) 16px;border-top:1px solid var(--border);background:var(--surface-soft);font-size:.9rem;color:var(--text-soft);line-height:1.7}
.recipe__caveat strong{color:var(--warn)}
.nav{display:flex;flex-wrap:wrap;gap:4px;border-bottom:1px solid var(--border);margin-bottom:24px}
.nav a{position:relative;display:inline-flex;align-items:center;gap:7px;padding:10px 14px;text-decoration:none;color:var(--muted);font-weight:600;font-size:.94rem;border-radius:var(--radius-sm) var(--radius-sm) 0 0;border-bottom:2px solid transparent;margin-bottom:-1px}
.nav a:hover{color:var(--text);background:var(--surface-soft)}
.nav a[aria-current=page]{color:var(--brand);border-bottom-color:var(--brand)}
/* The tab bar carries a marker only when something is wrong. A green dot that
   is always green is read as decoration within a day, and then the one day it
   turns amber nobody notices. */
.nav__alert{display:inline-flex;align-items:center;justify-content:center;width:17px;height:17px;flex:none;border-radius:50%;background:var(--danger-bg);color:var(--danger);border:1px solid var(--danger-border);font-size:.68rem;font-weight:800;line-height:1}
.nav__alert--warn{background:var(--warn-bg);color:var(--warn);border-color:var(--warn)}
.nav__spacer{flex:1}
.nav .icon{width:17px;height:17px;flex:none}
/* Six tabs fit one row down to the window's narrowest. */
@media (max-width:820px){.nav{gap:2px}.nav a{padding:10px 9px;gap:6px;font-size:.9rem}}

/* ---- cards ---- */
.card{background:var(--surface);border:1px solid var(--border);border-radius:var(--radius);box-shadow:var(--shadow);margin:0 0 18px;overflow:hidden}
.card__head{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:10px 16px;padding:16px clamp(16px,3vw,22px);border-bottom:1px solid var(--border);background:var(--surface-soft)}
.card__body{padding:clamp(16px,3vw,22px)}
.card__body>:first-child{margin-top:0}
.card__body>:last-child{margin-bottom:0}
.card--accent .card__head{background:var(--brand-soft);border-bottom-color:var(--border-strong)}
.card--accent .card__head h2{color:var(--brand)}
.lead{color:var(--text-soft);margin-top:0;font-size:1.02rem;line-height:1.72;max-width:72ch}

/* ---- steps ---- */
.step{padding:4px 0}
.step+.step{border-top:1px solid var(--border)}
.step__summary{display:flex;align-items:center;gap:12px;padding:14px 0;cursor:pointer;list-style:none}
.step__summary::-webkit-details-marker{display:none}
.step__summary:hover .step__title{color:var(--brand)}
.step[data-locked] .step__summary{cursor:default;opacity:.6}
.step__n{width:30px;height:30px;flex:none;border-radius:50%;background:var(--brand);color:var(--brand-ink);display:grid;place-items:center;font-weight:700;font-size:.9rem}
.step--done .step__n{background:var(--ok);font-size:1rem}
.step[data-locked] .step__n{background:var(--off-bg);color:var(--off)}
.step__title{font-weight:700}
.step--done .step__title{color:var(--muted);font-weight:600}
.step__state{font-size:.72rem;font-weight:700;text-transform:uppercase;letter-spacing:.06em;color:var(--ok)}
.step__state--waiting{color:var(--warn);display:inline-flex;align-items:center;gap:6px}
.step__state--waiting::before{content:"";width:7px;height:7px;border-radius:50%;background:currentColor;animation:pulse 1.6s ease-in-out infinite}
@keyframes pulse{0%,100%{opacity:1}50%{opacity:.25}}
@media (prefers-reduced-motion:reduce){.step__state--waiting::before{animation:none}}
.step__body{padding:0 0 18px 42px}
.step__body>:first-child{margin-top:0}
@media (max-width:520px){.step__body{padding-left:0}}

/* ---- pills, badges ---- */
.pill{display:inline-flex;align-items:center;gap:6px;font-size:.8rem;font-weight:600;padding:4px 10px;border-radius:999px;white-space:nowrap;border:1px solid transparent}
.pill::before{content:"";width:7px;height:7px;border-radius:50%;background:currentColor;flex:none}
.pill--ok{background:var(--ok-bg);color:var(--ok);border-color:var(--ok-border)}
.pill--warn{background:var(--warn-bg);color:var(--warn)}
.pill--off{background:var(--off-bg);color:var(--off)}
.pill--plain::before{display:none}
.pill--accent{background:var(--accent-soft);color:var(--accent)}

/* ---- buttons ---- */
.btn{display:inline-flex;align-items:center;justify-content:center;gap:8px;font:inherit;font-size:.94rem;font-weight:600;text-decoration:none;padding:10px 16px;border:1px solid transparent;border-radius:var(--radius-sm);cursor:pointer;background:var(--brand);color:var(--brand-ink);white-space:nowrap}
.btn:hover{background:var(--brand-strong)}
.btn--wrap{white-space:normal;text-align:center}
.btn--block{width:100%}
.btn--ghost{background:var(--surface);color:var(--brand-strong);border-color:var(--border-strong)}
.btn--ghost:hover{background:var(--surface-soft)}
.btn--quiet{background:transparent;color:var(--muted);border-color:transparent;padding:8px 10px;font-weight:500}
.btn--quiet:hover{background:var(--surface-soft);color:var(--text)}
.btn--danger{background:transparent;color:var(--danger);border-color:var(--danger-border)}
.btn--danger:hover{background:var(--danger-bg)}
.btn--small{padding:6px 11px;font-size:.86rem}
:where(a,button,input,summary):focus-visible{outline:3px solid var(--ring);outline-offset:2px}
.actions{display:flex;flex-wrap:wrap;gap:10px;align-items:center}
.actions--end{justify-content:flex-end}
.btn[disabled]{cursor:progress;opacity:.72}
.btn[disabled]:hover{background:var(--brand)}
.btn[aria-disabled=true]{pointer-events:none;opacity:.45}
.spinner{width:15px;height:15px;flex:none;border:2px solid currentColor;border-right-color:transparent;border-radius:50%;animation:spin .7s linear infinite}
@keyframes spin{to{transform:rotate(360deg)}}
@media (prefers-reduced-motion:reduce){.spinner{animation-duration:2.4s}}
.busy{display:flex;align-items:center;gap:10px;margin:14px 0 0;color:var(--muted);font-size:.88rem;line-height:1.5}
.busy[hidden]{display:none}
.busy--ok{color:var(--ok);font-weight:600;overflow-wrap:anywhere}
.confetti{position:fixed;inset:0;width:100vw;height:100vh;pointer-events:none;z-index:1000}
.waitactions{margin-top:12px}
.waitactions form{margin:0;display:contents}
.waithelp{margin:22px 0 0}
.waithelp[hidden]{display:none}
.waithelp p{margin:0}
.waithelp .actions{margin-top:12px}
.resend__title{font-size:.95rem;margin:16px 0 8px}
.resend__title:first-of-type{margin-top:4px}

/* ---- numbered how-to list ---- */
.guide{list-style:none;counter-reset:guide;margin:0;padding:0;display:grid;gap:9px}
.guide li{position:relative;counter-increment:guide;padding-left:32px;line-height:1.5}
.guide li::before{content:counter(guide);position:absolute;left:0;top:1px;width:22px;height:22px;border-radius:50%;background:var(--brand-soft);color:var(--brand);font-size:.76rem;font-weight:700;display:inline-flex;align-items:center;justify-content:center}

/* ---- forms ---- */
/* A field is the label sitting above one control. The gap that separates one
   field from the next belongs to whatever follows the control, not to the
   label alone — with only a label margin, the next label lands flush against
   the input above it. */
.field{display:block;margin:0 0 7px}
.field__label{display:block;font-weight:600;font-size:.9rem}
.field__hint{display:block;font-weight:400;color:var(--muted);font-size:.84rem;margin-top:3px}
input[type=text],input[type=email],input[type=password]{width:100%;font:inherit;padding:10px 12px;color:var(--text);background:var(--surface-soft);border:1px solid var(--border-strong);border-radius:var(--radius-sm)}
input[type=text]:hover,input[type=email]:hover,input[type=password]:hover{border-color:var(--brand-strong)}
input[type=radio]{accent-color:var(--brand-strong);width:18px;height:18px;flex:none;margin:0}
/* Anything after a control opens a new block. .reveal is that same control
   once password.js has wrapped it with the show/hide button, so both spellings
   carry the rule and the spacing does not depend on the script having run. */
input+.field,.reveal+.field{margin-top:20px}
input+.actions,.reveal+.actions,input+.muted,.reveal+.muted{margin-top:16px}

/* ---- alerts ---- */
.alert{display:block;margin:0 0 18px;padding:12px 14px;border-radius:var(--radius-sm);border:1px solid var(--danger-border);background:var(--danger-bg);color:var(--danger);font-size:.93rem}
.alert--ok{border-color:var(--ok-border);background:var(--ok-bg);color:var(--ok)}
.problems{list-style:none;margin:0 0 16px;padding:0;display:grid;gap:8px}
.problems li{padding:11px 13px;border-radius:var(--radius-sm);border:1px solid var(--danger-border);background:var(--danger-bg);color:var(--danger);font-size:.93rem}

/* ---- lists ---- */
.rows{list-style:none;margin:0;padding:0;border:1px solid var(--border);border-radius:var(--radius-sm);overflow:hidden}
.row{display:flex;flex-wrap:wrap;align-items:center;gap:10px 14px;padding:13px 15px;background:var(--surface)}
.row+.row{border-top:1px solid var(--border)}
.row--on{background:var(--brand-soft)}
.row__main{flex:1 1 220px;min-width:0}
.row__title{font-weight:600;overflow-wrap:anywhere}
.row__meta{display:block;font-weight:400;font-size:.84rem;color:var(--muted)}
.row__action{margin-left:auto}.dialog .row__main{flex-basis:120px}
.setting-line{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}.setting-line .switch{margin:0}a.switch{text-decoration:none}
.rows__subtitle{margin:16px 0 8px;font-size:.84rem;font-weight:600;color:var(--muted)}
.row__label{display:flex;align-items:center;gap:11px;flex:1 1 220px;min-width:0;cursor:pointer}
.row__remove{margin-left:auto;flex:none;display:inline-flex;align-items:center;justify-content:center;width:30px;height:30px;border-radius:8px;text-decoration:none;color:var(--muted);font-size:.95rem;line-height:1;border:1px solid transparent}
.row__remove:hover{background:var(--danger-bg);border-color:var(--danger-border);color:var(--danger)}
.target{display:flex;flex-wrap:wrap;align-items:center;gap:8px 10px;padding:12px 14px;margin-bottom:14px;border:1px solid var(--border);border-radius:var(--radius-sm);background:var(--surface-soft)}
.target__name{font-weight:700;overflow-wrap:anywhere}
.target__meta{color:var(--muted);font-size:.88rem;overflow-wrap:anywhere}
.mono{font-family:ui-monospace,SFMono-Regular,Menlo,monospace}

/* ---- facts ---- */
.facts{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:14px;margin:0}
.fact{padding:12px 14px;border:1px solid var(--border);border-radius:var(--radius-sm);background:var(--surface-soft)}
.fact dt{font-size:.78rem;color:var(--muted);font-weight:600;text-transform:uppercase;letter-spacing:.04em}
.fact dd{margin:3px 0 0;font-weight:600;font-size:1.02rem}
.fact__detail{display:block;font-weight:400;font-size:.82rem;color:var(--muted)}

/* ---- overview ---- */
/* The two sentences the landing page exists to say: this phone line is up, and
   these AI tools are plugged into it. Tone lives on the item, so the badge
   picks it up through currentColor and the prose stays readable. */
.overview{display:grid;grid-template-columns:repeat(auto-fit,minmax(250px,1fr));gap:14px;margin:0 0 20px}
.overview__item{display:flex;align-items:flex-start;gap:13px;padding:16px 18px;border:1px solid var(--border);border-radius:var(--radius);background:var(--surface);box-shadow:var(--shadow);color:var(--muted)}
.overview__item--ok{color:var(--ok);border-color:var(--ok-border);background:var(--ok-bg)}
.overview__item--wait{color:var(--warn);border-color:var(--warn);background:var(--warn-bg)}
.overview__icon{width:32px;height:32px;flex:none;border-radius:50%;display:grid;place-items:center;font-size:1rem;font-weight:800;line-height:1;background:var(--surface);border:1px solid currentColor}
.overview__body{min-width:0}
.overview__title{margin:0;font-weight:700;color:var(--text);font-size:1rem;line-height:1.35}
.overview__detail{margin:4px 0 0;color:var(--text-soft);font-size:.9rem;line-height:1.5;overflow-wrap:anywhere}
.overview__phone{display:block;font-size:1.08rem;font-weight:700;color:var(--text);font-variant-numeric:tabular-nums}

/* ---- connections ---- */
.tool-mark{width:36px;height:36px;flex:none;border-radius:10px;display:grid;place-items:center;background:var(--brand-soft);color:var(--brand);border:1px solid var(--border);font-weight:800;font-size:1rem;text-transform:uppercase}
.row--waiting .tool-mark{background:var(--warn-bg);color:var(--warn)}
.tool-mark--logo,.row--waiting .tool-mark--logo{background:var(--surface-soft);color:var(--text)}
.tool-mark .icon{width:22px;height:22px}
/* A mark drawn in white for a dark tile (the Orca): white on black in both themes. */
.tool-mark--orca,.row--waiting .tool-mark--orca{background:var(--tile-ink-bg);color:var(--tile-ink);border-color:var(--tile-ink-bg)}
/* The primary action is a button, not a banner: stretched across the column
   it read as a section header. It stays the width of its own label. */
.hero{display:flex;justify-content:center;margin:0 0 22px}
.btn--big{padding:11px 18px;font-size:.97rem}

/* ---- picks (one question, whole-row targets) ---- */
.disclose{margin:0}
.disclose summary{cursor:pointer;font-weight:600;font-size:.94rem;color:var(--brand-strong);list-style:none}
.disclose summary::-webkit-details-marker{display:none}
.disclose[open] summary{margin-bottom:16px}
.picks{list-style:none;margin:0 0 18px;padding:0;display:grid;gap:9px}
.pick{display:flex;align-items:flex-start;gap:11px;padding:12px 13px;border:1px solid var(--border-strong);border-radius:var(--radius-sm);background:var(--surface);cursor:pointer}
.pick:hover{background:var(--surface-soft);border-color:var(--brand-strong)}
.pick input{margin-top:3px}
.pick:has(input:checked){border-color:var(--brand);background:var(--brand-soft)}
.pick__text{min-width:0}
.pick__title{display:block;font-weight:700;font-size:.95rem}
.pick__hint{display:block;color:var(--muted);font-size:.85rem;line-height:1.5;margin-top:2px}

/* ---- empty ---- */
.empty{padding:28px 20px;text-align:center;border:1px dashed var(--border-strong);border-radius:var(--radius-sm);background:var(--surface-soft)}
.empty__title{font-weight:600;color:var(--text);margin:0}

/* ---- snippets ---- */
.snippet{margin:0 0 16px}
.snippet__head{display:flex;flex-wrap:wrap;align-items:baseline;justify-content:space-between;gap:8px;margin-bottom:7px}
.snippet__title{font-weight:600;font-size:.92rem}
.snippet__note{font-size:.84rem;color:var(--muted)}
.copy{font:inherit;font-size:.78rem;font-weight:600;padding:4px 10px;border-radius:7px;border:1px solid var(--border-strong);background:var(--surface);color:var(--brand-strong);cursor:pointer;flex:none}
.snippet--loose{position:relative}
.snippet--loose .copy{position:absolute;top:8px;right:8px;z-index:1}
.copy:hover{background:var(--surface-soft)}
.copy--done{color:var(--ok);border-color:var(--ok-border)}
.copy--failed{color:var(--danger);border-color:var(--danger-border)}

/* ---- secret ---- */
.secret{border:2px solid var(--ok);border-radius:var(--radius);background:var(--ok-bg);padding:18px;margin:0 0 20px}
.secret__title{margin:0 0 4px;font-weight:700;color:var(--ok)}
.secret__steps{list-style:none;margin:14px 0 16px;padding:0;display:flex;flex-direction:column;gap:18px}
.secret__step{display:flex;gap:12px;align-items:flex-start}
.secret__step-body{flex:1;min-width:0}
.secret__step-body p{margin:0}
.secret__step-body .step__title{margin:3px 0 4px}
.secret__step-body .actions{margin-top:10px}
.secret__steps+.actions{padding-top:14px;border-top:1px solid var(--ok-border)}
.secret__value{display:block;margin:12px 0 8px;padding:14px;border-radius:var(--radius-sm);background:var(--surface);border:1px solid var(--ok-border);font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:1.05rem;font-weight:600;overflow-wrap:anywhere;user-select:all}

/* ---- dialogs (CSS only) ---- */
.overlay{position:fixed;inset:0;background:rgba(6,20,16,.55);display:none;place-items:center;padding:20px;z-index:50}
.overlay:target{display:grid}
.dialog{background:var(--surface);border:1px solid var(--border-strong);border-radius:var(--radius);box-shadow:var(--shadow-lift);width:min(460px,100%);max-height:90vh;overflow:auto}
.dialog__head{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:16px 20px;border-bottom:1px solid var(--border)}
.dialog__head h2{font-size:1.05rem}
.dialog__body{padding:20px}
.dialog__close{text-decoration:none;color:var(--muted);font-size:1.5rem;line-height:1;padding:0 4px}
.dialog__close:hover{color:var(--text)}
/* Save and Cancel on the right; deleting, when there is something to delete,
   alone on the left, and asked again before it happens. */
.dialog__actions{display:flex;flex-wrap:wrap;align-items:center;justify-content:flex-end;gap:10px}
.dialog__actions>.btn--danger{margin-right:auto}
.confirm{padding:14px;border:1px solid var(--danger-border);border-radius:var(--radius-sm);background:var(--danger-bg)}
.confirm__title{margin:0;font-weight:700;color:var(--danger)}
.confirm__text{margin:4px 0 12px;font-size:.9rem;color:var(--text)}
.confirm .btn--danger{background:var(--surface)}
.confirm .btn--danger:hover{background:var(--danger-bg)}

.prompts{list-style:none;margin:12px 0 0;padding:0;display:grid;gap:8px}
.prompt .snippet{margin:0}
.prompt pre{background:var(--surface-sunken);color:var(--text);border:1px solid var(--border);padding:10px 12px;font-size:.92rem;white-space:pre-wrap}
.prompt pre,.prompt pre code{font-family:inherit}
/* The copy button floats over a headerless snippet, so the text has to keep
   out from under it — otherwise a wrapped line runs beneath the button. */
.prompt pre{padding-right:82px}
.guide+.snippet{margin-top:16px}
/* A block of plain Portuguese is not code: it gets the page's own colours and
   wraps, instead of a terminal's palette and a sideways scrollbar. */
pre.plain{background:var(--surface-sunken);color:var(--text);border:1px solid var(--border);white-space:pre-wrap;font-size:.92rem}
pre.plain,pre.plain code{font-family:inherit}
/* The support address in the logs dialog looks like a stat card (.fact):
   the soft surface, a thin border, the address in the page's dark text as an
   underlined link, and room on the right for the floating "Copiar". */
.snippet--mail{margin:8px 0 0}
.snippet--mail pre{background:var(--surface-soft);border:1px solid var(--border);border-radius:var(--radius-sm);padding:12px 82px 12px 14px}
.snippet--mail a{color:var(--text);font-weight:600;white-space:nowrap}
/* On a phone the address keeps the whole width, and Copiar sits under it. */
@media (max-width:460px){.snippet--mail pre{padding:12px 12px 48px}.snippet--mail .copy{top:auto;bottom:10px}.snippet--mail a{font-size:.8rem}}
.qrcode{display:block;margin:0 auto;width:250px;height:250px;max-width:100%;background:#fff;padding:12px;border-radius:var(--radius-sm);border:1px solid var(--border)}
.sr-only{position:absolute;width:1px;height:1px;margin:-1px;padding:0;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap;border:0}
.muted{color:var(--text-soft);font-size:.9rem;line-height:1.65}
.stack>*+*,.stack>*+.note{margin-top:16px}
@media (max-width:520px){.row{align-items:flex-start}.row form,.row .btn{width:100%}}
/* ---- a webhook's row: an on/off switch, a quiet test, one outlined edit ---- */
/* A grid, so the controls stay put when the row's state line changes: beside
   the title on a wide screen, under it (above the state) on a phone. */
.hook{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:start;row-gap:0}
.hook>.row__main{grid-column:1;grid-row:1}
.hook__state{grid-column:1;grid-row:2;min-width:0}
.hook--off .row__title{color:var(--muted)}
.hook__controls{grid-column:2;grid-row:1/span 2;display:flex;flex-wrap:wrap;align-items:center;gap:6px 8px}
.hook__test .icon{width:15px;height:15px}
@media (max-width:520px){.hook{grid-template-columns:minmax(0,1fr)}.hook__controls{grid-column:1;grid-row:2;gap:4px;margin-top:10px;padding-top:10px;border-top:1px solid var(--border)}.hook__controls .switch{margin:0;padding-right:4px;gap:7px}.row .hook__controls .hook__test{padding-left:6px;padding-right:6px}.hook__state{grid-row:3;margin-top:8px}.row .hook__controls .btn{width:auto}.hook__edit{margin-left:auto}}
.switch{display:inline-flex;align-items:center;gap:9px;margin:0 6px 0 0;padding:5px 8px 5px 4px;border:0;border-radius:999px;background:none;font:inherit;font-size:.86rem;font-weight:600;color:var(--muted);cursor:pointer;white-space:nowrap}
.switch:hover{background:var(--surface-soft)}
.switch__track{position:relative;width:36px;height:20px;flex:none;border-radius:999px;background:var(--border-strong);transition:background .15s}
.switch__track::after{content:"";position:absolute;top:2px;left:2px;width:16px;height:16px;border-radius:50%;background:var(--surface);box-shadow:0 1px 2px rgba(0,0,0,.3);transition:transform .15s}
.switch__label{display:inline-grid}.switch__label>*{grid-area:1/1}
.switch[aria-checked=true] .switch__off,.switch[aria-checked=false] .switch__on{visibility:hidden}
.switch[aria-checked=true]{color:var(--ok)}
.switch[aria-checked=true] .switch__track{background:var(--brand)}
.switch[aria-checked=true] .switch__track::after{transform:translateX(16px)}
.switch[disabled]{cursor:progress;opacity:.6}
@media (prefers-reduced-motion:reduce){.switch__track,.switch__track::after{transition:none}}
/* ---- installation wizard ---- */
/* The first run is one column, one card and one question at a time: the panel
   proper is what comes after it. */
.wizard-shell{max-width:520px;margin:0 auto}
.wizard{list-style:none;display:flex;align-items:center;gap:10px;margin:8px 0 22px;padding:0}
.wizard__step{display:flex;align-items:center;gap:9px;color:var(--muted);font-size:.85rem;font-weight:600;white-space:nowrap}
.wizard__step+.wizard__step{flex:1;min-width:0}
.wizard__step+.wizard__step::before{content:"";flex:1;min-width:14px;height:1px;background:var(--border-strong)}
.wizard__n{width:26px;height:26px;flex:none;border-radius:50%;display:grid;place-items:center;font-size:.8rem;font-weight:700;background:var(--surface-sunken);color:var(--muted);border:1px solid var(--border-strong)}
.wizard__step--now{color:var(--brand)}
.wizard__step--now .wizard__n{background:var(--brand);color:var(--brand-ink);border-color:var(--brand)}
.wizard__step--done{color:var(--ok)}
.wizard__step--done .wizard__n{background:var(--ok-bg);color:var(--ok);border-color:var(--ok-border)}
.wizard__escape{display:flex;justify-content:center;margin-top:10px}
.resend{margin-top:20px;border-top:1px solid var(--border);padding-top:14px}
.resend summary{cursor:pointer;font-size:.9rem;font-weight:600;color:var(--brand-strong);list-style:none}
.resend summary::-webkit-details-marker{display:none}
.resend[open] summary{margin-bottom:12px}
@media (max-width:460px){.wizard__label{display:none}}
/* ---- colophon ---- */
.colophon{margin-top:40px;padding:18px 0 4px;border-top:1px solid var(--border)}
.colophon__line{display:flex;flex-wrap:wrap;align-items:center;justify-content:center;gap:8px;margin:0;font-size:.85rem;color:var(--muted)}
.colophon__link{display:inline-flex;align-items:center;gap:5px;color:var(--muted);text-decoration:none;font-weight:600}
.colophon__link:hover{color:var(--brand-strong);text-decoration:underline}
.colophon__icon{flex:none;display:block}
.colophon__sep{color:var(--border-strong)}
.colophon__support{display:inline-flex;align-items:center;gap:6px;padding:4px 12px;border-radius:999px;background:var(--brand-soft);border:1px solid var(--border);color:var(--brand);font-weight:700;text-decoration:none}
.colophon__support:hover{background:var(--brand);color:var(--brand-ink);border-color:var(--brand)}
/* ---- update banner ---- */
.update{margin:0 0 18px;padding:12px 14px;border-radius:var(--radius-sm);border:1px solid var(--warn);background:var(--warn-bg);color:var(--text)}
.update__line{display:flex;flex-wrap:wrap;align-items:baseline;gap:6px;margin:0 0 8px;font-size:.93rem}
.update__version{font-weight:700;color:var(--warn)}
.update__notes{color:var(--muted);font-weight:600;text-decoration:none}
.update__notes:hover{color:var(--brand-strong);text-decoration:underline}
.update .snippet{margin:0}
.update__note{margin:8px 0 0;font-size:.84rem;color:var(--muted)}
.update--rollback{border-color:var(--danger-border);background:var(--danger-bg)}
.update--rollback .update__version{color:var(--danger)}
.update form{margin:0}
.progress{list-style:none;margin:0;padding:0;display:grid;gap:6px;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:.82rem;color:var(--text-soft);max-height:260px;overflow:auto;background:var(--surface-soft);border:1px solid var(--border);border-radius:var(--radius-sm);padding:10px 12px}
.colophon__version{font-variant-numeric:tabular-nums;color:var(--muted);text-decoration:none}
.colophon__version:hover{color:var(--brand-strong);text-decoration:underline}
/* ---- password reveal ---- */
.reveal{position:relative;display:block}
.reveal input{width:100%;padding-right:44px}
.reveal__toggle{position:absolute;top:50%;right:6px;transform:translateY(-50%);display:inline-flex;align-items:center;justify-content:center;width:32px;height:32px;padding:0;border:0;border-radius:8px;background:none;color:var(--muted);cursor:pointer}
.reveal__toggle:hover{color:var(--text);background:var(--surface-sunken)}
.reveal__toggle:focus-visible{outline:3px solid var(--ring);outline-offset:1px}
`

const extraCSS = `
[hidden]{display:none!important}
/* Aparência shows only where theme.js runs; it marks the page before the
   first paint, so the card never appears late and shoves the rest down. */
[data-theme-switch]{display:none}
[data-themes] [data-theme-switch]{display:block}
.icon{display:block;flex:none}
/* ---- help ---- */
.faq{border:1px solid var(--border);border-radius:var(--radius-sm);overflow:hidden}
.faq__item+.faq__item{border-top:1px solid var(--border)}
.faq__item summary{display:flex;align-items:center;justify-content:space-between;gap:14px;padding:14px 16px;cursor:pointer;font-weight:600;list-style:none;background:var(--surface)}
.faq__item summary::-webkit-details-marker{display:none}
.faq__item summary:hover{background:var(--surface-soft)}
.faq__item summary .icon{width:16px;height:16px;color:var(--muted);transition:transform .15s}
.faq__item[open] summary .icon{transform:rotate(90deg)}
@media (prefers-reduced-motion:reduce){.faq__item summary .icon{transition:none}}
.faq__answer{padding:0 16px 16px;color:var(--text-soft);font-size:.93rem;line-height:1.7;max-width:72ch}
.faq__answer p{margin:0}
/* ---- connect flow ---- */
/* One column, the tool first and then its steps, like the first run. */
.flow{max-width:640px;margin:0 auto}
.flow__back{display:inline-flex;align-items:center;gap:6px;margin:4px 0 14px;color:var(--muted);font-size:.9rem;font-weight:600;text-decoration:none}
.flow__back:hover{color:var(--brand-strong)}
.flow__back .icon{width:16px;height:16px}
.flow__title{display:flex;align-items:center;gap:12px;margin:0 0 20px}
.flow__note{margin-top:18px}
.toolpicks{list-style:none;margin:18px 0 0;padding:0;display:grid;gap:10px}
.toolpick{display:flex;align-items:center;gap:14px;padding:14px 16px;border:1px solid var(--border-strong);border-radius:var(--radius);background:var(--surface);box-shadow:var(--shadow);color:inherit;text-decoration:none}
.toolpick:hover{border-color:var(--brand-strong);background:var(--surface-soft)}
.toolpick__icon{display:grid;place-items:center;width:42px;height:42px;flex:none;border-radius:11px;background:var(--brand-soft);color:var(--brand)}
.toolpick__icon .icon{width:22px;height:22px}
/* A logo keeps its own colours; the tile behind it stays neutral. */
.toolpick__icon:has(.icon--logo){background:var(--surface-soft);border:1px solid var(--border);color:var(--text)}
.toolpick__text{flex:1;min-width:0;display:flex;flex-direction:column}
.toolpick__name{font-weight:700}
.toolpick__hint{color:var(--text-soft);font-size:.88rem;line-height:1.45}
.toolpick__go{color:var(--muted)}
.toolpick:hover .toolpick__go{color:var(--brand-strong)}
.flowsteps{list-style:none;counter-reset:flowstep;margin:0;padding:0;display:grid;gap:22px}
.flowstep{position:relative;counter-increment:flowstep;padding-left:44px;min-width:0}
.flowstep::before{content:counter(flowstep);position:absolute;left:0;top:-2px;width:30px;height:30px;border-radius:50%;background:var(--brand);color:var(--brand-ink);display:grid;place-items:center;font-weight:700;font-size:.9rem}
.flowstep+.flowstep{padding-top:22px;border-top:1px solid var(--border)}
.flowstep+.flowstep::before{top:20px}
.flowstep__title{font-size:1.02rem;margin:2px 0 10px}
.flowstep>.muted:last-child,.flowstep>.busy:last-child{margin-bottom:0}
.flowstep .busy{margin-top:0}
.flowstep .resend{margin-top:16px}
@media (max-width:460px){.flowstep{padding-left:0}.flowstep::before{position:static;margin-bottom:8px}}
.flowsteps--one .flowstep{padding-top:0;border-top:0}
.flowsteps--one .flowstep::before{content:attr(data-step);top:-2px}
.flowstep__count{margin:0 0 4px;color:var(--muted);font-size:.85rem}
.flowstep__nav{margin-top:18px}
/* How a tool comes in (the server's first step): the version of each step for
the way not chosen is hidden, by the style alone, so it works without the
script. */
.entry{margin-top:16px}
.flowsteps:has([data-entry-pick] input[value=key]:checked) [data-entry=login],
.flowsteps:has([data-entry-pick] input[value=login]:checked) [data-entry=key]{display:none}
/* ---- settings sections ---- */
.card__title{display:flex;align-items:center;gap:10px}
.card__title .icon{box-sizing:content-box;width:18px;height:18px;padding:6px;border-radius:8px;background:var(--brand-soft);color:var(--brand)}
.card--accent .card__title .icon{background:var(--surface)}
.card__sub{padding-top:16px;border-top:1px solid var(--border)}
/* Appearance: each theme drawn as a small window, the system one half and half. */
.themes{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px;max-width:540px;margin:0;padding:0;border:0;min-width:0}
.languages{margin:0;padding:0;border:0;min-width:0}
.flag{flex:none;width:20px;height:14px;border-radius:2px;box-shadow:0 0 0 1px rgba(0,0,0,.12)}
.check__flag{display:inline-flex;align-items:center;gap:8px}
/* The first screen's language buttons, each in its own language. */
.langpick{display:flex;flex-wrap:wrap;justify-content:center;gap:8px;margin:0 0 18px}
.langpick__btn{display:inline-flex;align-items:center;gap:8px;font:inherit;font-size:.9rem;font-weight:500;padding:7px 12px;border:1px solid var(--border-strong);border-radius:999px;background:var(--surface);color:var(--text-soft);cursor:pointer}
.langpick__btn:hover{border-color:var(--brand-strong);color:var(--text)}
.langpick__btn[aria-pressed=true]{border-color:var(--brand);box-shadow:0 0 0 1px var(--brand);background:var(--brand-soft);color:var(--text);font-weight:600}
.langpick__btn:disabled{cursor:progress;opacity:.7}
.langpick__note{text-align:center;margin:-8px 0 14px}
/* A short name over a control, shown on hover and on keyboard focus, in the
   tooltips' look: the language's name in the one the panel shows. */
.hint{position:relative}
.hint__body{position:absolute;left:50%;bottom:calc(100% + 8px);transform:translateX(-50%);width:max-content;max-width:240px;padding:6px 10px;border-radius:var(--radius-sm);background:var(--surface);border:1px solid var(--border-strong);box-shadow:var(--shadow-lift);color:var(--text);font-size:.8rem;font-weight:500;line-height:1.4;white-space:nowrap;visibility:hidden;opacity:0;transition:opacity .12s;z-index:20;pointer-events:none}
.hint:hover>.hint__body,.hint:focus-visible>.hint__body,.check:hover .hint__body,.check:focus-within .hint__body{visibility:visible;opacity:1}
.hint__body:empty{display:none}
/* In the list of Configurações the rows are close: beside the name, not over
   the row above. */
.check__flag .hint__body{left:calc(100% + 10px);bottom:auto;top:50%;transform:translateY(-50%)}
.theme-pick{position:relative;display:grid;gap:9px;padding:9px;border:1px solid var(--border-strong);border-radius:var(--radius-sm);background:var(--surface);cursor:pointer}
.theme-pick:hover{border-color:var(--brand-strong)}
.theme-pick input{position:absolute;width:1px;height:1px;opacity:0;pointer-events:none}
.theme-pick:has(input:checked){border-color:var(--brand);box-shadow:0 0 0 1px var(--brand);background:var(--brand-soft)}
.theme-pick:has(input:focus-visible){outline:3px solid var(--ring);outline-offset:2px}
.theme-pick__preview{position:relative;display:block;aspect-ratio:16/10;border-radius:7px;overflow:hidden;border:1px solid var(--border)}
.theme-pick__label{display:flex;align-items:center;justify-content:center;gap:7px;font-weight:600;font-size:.92rem}
.theme-pick:has(input:checked) .theme-pick__label{color:var(--brand)}
.theme-pick__label .icon{width:16px;height:16px}
.mini{position:absolute;inset:0;display:flex;flex-direction:column;gap:5px;padding:9px 10px;background:var(--mini-bg)}
.mini--light{--mini-bg:#eef3f1;--mini-surface:#fff;--mini-line:#dbe6e1;--mini-brand:#0b6b5d}
.mini--dark{--mini-bg:#0a1513;--mini-surface:#11211d;--mini-line:#23413a;--mini-brand:#2fc9a0}
.mini--half{clip-path:polygon(100% 0,100% 100%,0 100%)}
.mini i{display:block;border-radius:3px;background:var(--mini-surface);border:1px solid var(--mini-line)}
.mini i:nth-child(1){flex:none;width:42%;height:6px;background:var(--mini-brand);border:0}
.mini i:nth-child(2){flex:2}
.mini i:nth-child(3){flex:1}
@media (max-width:460px){.themes{gap:8px}.theme-pick{padding:7px}.theme-pick__label{font-size:.85rem}}
/* ---- WhatsApp-style previews ---- */
/* Drawn to resemble the phone's own chat list, so checking "is this synced?"
   is a glance from one screen to the other, not a reading exercise. */
.chats{list-style:none;margin:0;padding:0;border:1px solid var(--border);border-radius:var(--radius-sm);overflow:hidden;background:var(--surface)}
.chat{display:flex;align-items:center;gap:12px;padding:10px 14px;cursor:pointer;background:var(--surface);border:0;width:100%;font:inherit;color:inherit;text-align:left}
.chat+.chat,.chats li+li .chat{border-top:1px solid var(--border)}
.chat:hover{background:var(--surface-soft)}
.avatar{width:42px;height:42px;flex:none;border-radius:50%;display:grid;place-items:center;font-weight:700;font-size:1rem;color:#fff;text-transform:uppercase}
.avatar--group::after{content:"";}
.chat__main{flex:1;min-width:0}
.chat__top{display:flex;align-items:baseline;justify-content:space-between;gap:10px}
.chat__name{font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.chat__time{flex:none;font-size:.76rem;color:var(--muted);font-variant-numeric:tabular-nums}
.chat__time--unread{color:var(--brand-strong);font-weight:700}
.chat__bottom{display:flex;align-items:center;justify-content:space-between;gap:10px;margin-top:1px}
.chat__last{font-size:.88rem;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.chat__badge{flex:none;min-width:20px;height:20px;padding:0 6px;border-radius:999px;background:var(--brand-strong);color:var(--brand-ink);font-size:.72rem;font-weight:700;display:grid;place-items:center}
.chat__pin{flex:none;color:var(--muted);font-size:.8rem}
.thread{display:flex;flex-direction:column;gap:6px;padding:14px;border-radius:var(--radius-sm);border:1px solid var(--border);background:var(--surface-sunken);max-height:460px;overflow:auto}
.bubble{max-width:82%;padding:6px 10px 5px;border-radius:10px;background:var(--surface);border:1px solid var(--border);box-shadow:0 1px 1px rgba(0,0,0,.04);align-self:flex-start;overflow-wrap:anywhere}
.bubble--me{align-self:flex-end;background:var(--ok-bg);border-color:var(--ok-border)}
.bubble__who{display:block;font-size:.78rem;font-weight:700;color:var(--brand-strong)}
.bubble__text{font-size:.92rem;line-height:1.45;white-space:pre-wrap}
.bubble__media{font-size:.86rem;color:var(--muted);font-style:italic}
.bubble__transcript{font-size:.9rem;line-height:1.45;white-space:pre-wrap;color:var(--text-soft);border-left:2px solid var(--border-strong);padding-left:8px;margin-top:3px}
.bubble__time{display:block;text-align:right;font-size:.7rem;color:var(--muted);margin-top:1px;font-variant-numeric:tabular-nums}
.thread__day{align-self:center;font-size:.72rem;font-weight:600;color:var(--muted);background:var(--surface);border:1px solid var(--border);border-radius:999px;padding:2px 10px;margin:4px 0}
.inbox{list-style:none;margin:0;padding:0;display:grid;gap:8px}
.inbox .bubble{max-width:100%;align-self:stretch}
.inbox__where{display:flex;justify-content:space-between;gap:10px;font-size:.78rem;color:var(--muted);margin-bottom:2px}
.inbox__chat{font-weight:700;color:var(--text);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.preview-grid{display:grid;grid-template-columns:minmax(0,.9fr) minmax(0,1.1fr);gap:16px;align-items:start}
.chat--on{background:var(--brand-soft)}
.chat--on:hover{background:var(--brand-soft)}
.pane{min-width:0}
.pane__head{display:flex;align-items:center;gap:11px;margin:0 0 10px}
.pane__who{min-width:0;display:flex;flex-direction:column}
.pane__who strong{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.pane__meta{font-size:.8rem;color:var(--muted)}
.pane .thread{max-height:520px;min-height:260px}
@media (max-width:760px){.preview-grid{grid-template-columns:1fr}}
.skeleton{height:62px;border-radius:var(--radius-sm);background:linear-gradient(90deg,var(--surface-soft),var(--surface-sunken),var(--surface-soft));background-size:200% 100%;animation:shimmer 1.4s linear infinite}
@keyframes shimmer{to{background-position:-200% 0}}
@media (prefers-reduced-motion:reduce){.skeleton{animation:none}}
.problems .problems__warn{border-color:var(--warn);background:var(--warn-bg);color:var(--text)}
.problems__warn strong{color:var(--warn)}
.note{margin:0 0 18px;padding:11px 13px;border-radius:var(--radius-sm);background:var(--brand-soft);border:1px solid var(--border);font-size:.9rem;color:var(--text-soft);line-height:1.6}
.note--accent{background:var(--accent-soft);border-color:var(--accent);color:var(--text)}
/* ---- pairing ---- */
.qrframe{position:relative;width:260px;max-width:100%;margin:6px auto 0}
.qrframe .qrcode{width:260px;height:260px}
.qrframe__wait{width:260px;height:260px;max-width:100%;display:grid;place-items:center;border:1px dashed var(--border-strong);border-radius:var(--radius-sm);background:var(--surface-soft);color:var(--muted);font-size:.9rem}
.paircode{font:700 1.8rem/1.2 ui-monospace,SFMono-Regular,Menlo,monospace;letter-spacing:.2em;text-align:center;padding:18px;border-radius:var(--radius-sm);border:1px solid var(--border-strong);background:var(--surface-soft);margin:6px 0 0}
.progressline{display:flex;align-items:center;gap:10px;color:var(--text-soft);font-size:.94rem}
.hello{display:flex;align-items:center;gap:14px;margin:0 0 16px}
.hello__name{margin:0;font-weight:700;font-size:1.1rem}
.hello__phone{margin:0;color:var(--muted);font-variant-numeric:tabular-nums}
.hello__who{flex:1;min-width:0}
.hello__action{display:inline-flex;align-items:center;gap:6px;flex-shrink:0}
.pill--label{background:var(--ok-bg);color:var(--ok);border-color:var(--ok-border);font-size:.75rem;padding:2px 9px;vertical-align:middle;margin-left:4px}
.linkbtn{background:none;border:0;padding:0;font:inherit;font-size:.9rem;font-weight:600;color:var(--brand-strong);cursor:pointer;text-decoration:underline}
.pick__action{margin-top:10px}

.check{display:flex;gap:12px;align-items:flex-start;cursor:pointer;line-height:1.5}
.check input{accent-color:var(--brand-strong);width:18px;height:18px;flex:none;margin:3px 0 0}
.check__hint{display:block;color:var(--text-soft);font-size:.88rem;margin-top:2px}
/* A choice of radios (Completo / Só leitura) stands apart from the button
after it: 24px, more than the 16px between its own options. */
.choices{padding-bottom:8px}
.flowstep>.choices{margin-bottom:16px}
.check--inline{align-items:center;font-size:.92rem;color:var(--text-soft)}
.check--inline input{margin:0}
input[type=number]{font:inherit;padding:10px 12px;color:var(--text);background:var(--surface-soft);border:1px solid var(--border-strong);border-radius:var(--radius-sm)}
.input--short{width:9em}
.tip{position:relative;display:inline-grid;place-items:center;width:17px;height:17px;margin-left:2px;border-radius:50%;border:1px solid var(--border-strong);color:var(--text-soft);font-size:.72rem;font-weight:700;line-height:1;cursor:help;vertical-align:text-bottom}
.tip:hover,.tip:focus-visible{color:var(--brand-strong);border-color:var(--brand-strong);outline:none}
.tip__body{position:absolute;left:50%;bottom:calc(100% + 8px);transform:translateX(-50%);translate:var(--tip-dx,0px) 0;width:max-content;max-width:min(280px,calc(100vw - 32px));display:none;padding:9px 11px;border-radius:var(--radius-sm);background:var(--surface);border:1px solid var(--border-strong);box-shadow:var(--shadow-lift);color:var(--text);font-size:.84rem;font-weight:400;line-height:1.5;text-align:left;visibility:hidden;opacity:0;transition:opacity .12s;z-index:20;pointer-events:none}
.tip:hover .tip__body,.tip:focus-visible .tip__body{display:block;visibility:visible;opacity:1}
/* A detail almost nobody needs: faint, and opening to the side so a list's
   edge does not cut it. */
.tip--quiet{width:15px;height:15px;font-size:.66rem;border-color:var(--border);color:var(--muted);opacity:.7}
.tip--quiet:hover,.tip--quiet:focus-visible{opacity:1}
.tip--quiet .tip__body{left:calc(100% + 8px);bottom:auto;top:50%;transform:translateY(-50%);max-width:min(260px,calc(100vw - 32px))}
@media (max-width:520px){.tip--quiet .tip__body{left:50%;top:auto;bottom:calc(100% + 8px);transform:translateX(-50%)}}
.pill--busy::before{display:none}
.pill .spinner{width:11px;height:11px}
/* The version card: the installed version, with a badge for where it stands
   beside it; a new version gets the loud one. */
.version{display:flex;flex-direction:column;gap:4px}
.version__label{font-size:.78rem;color:var(--muted);font-weight:600;text-transform:uppercase;letter-spacing:.04em}
.version__row{display:flex;align-items:center;flex-wrap:wrap;gap:8px 12px}
.version__number{font-size:1.6rem;font-weight:700;font-variant-numeric:tabular-nums;line-height:1.2}
.version__note{margin:0}
.version-bar{display:flex;align-items:center;flex-wrap:wrap;gap:12px 24px}
.version-bar .actions{margin:0;gap:8px}
.version-bar__wacli{margin-left:auto;align-self:flex-end;font-size:.85rem}
/* Where the installed version stands, right under it; and a new version's
   green box, with its name, what changed and how to get it. */
.update-status{display:flex;align-items:center;gap:10px;margin:0;font-weight:600;color:var(--text-soft)}
.update-status[hidden]{display:none}
.update-status__icon{display:none;flex:none;width:26px;height:26px;border-radius:50%;align-items:center;justify-content:center;background:var(--ok-bg);border:1px solid var(--ok-border)}
.update-status__icon .icon{width:15px;height:15px}
.update-status--ok{color:var(--ok)}
.update-status--ok .update-status__icon{display:inline-flex}
.update-status--error{color:var(--danger);font-weight:500;overflow-wrap:anywhere}
.update-found{display:flex;flex-direction:column;gap:12px;border:2px solid var(--ok-border);border-radius:var(--radius);background:var(--ok-bg);padding:18px;min-width:0}
.update-found[hidden]{display:none}
.update-found p{margin:0}
.update-found__title{display:flex;align-items:center;gap:8px;color:var(--ok);font-weight:700;font-size:.95rem}
.update-found__name{font-size:1.5rem;font-weight:700;line-height:1.2;color:var(--text);overflow-wrap:anywhere}
.update-found__note{color:var(--text-soft)}
.update-found__note[hidden]{display:none}
.update-found .actions{margin:0;gap:8px}
.update-found__how{display:flex;flex-direction:column;gap:10px;padding-top:14px;border-top:1px solid var(--ok-border)}
.update-found__how .snippet{margin:0}
.update-found__how .muted{color:var(--text-soft)}
.pill[hidden]{display:none}
.pill--new{background:var(--brand-strong);color:var(--brand-ink);border-color:var(--brand-strong);box-shadow:0 0 0 3px var(--brand-soft)}
.pill--new::before{display:none}
.pill--new:not(.pill--busy)::after{content:"";order:-1;width:7px;height:7px;border-radius:50%;background:currentColor;animation:pulse 1.6s ease-in-out infinite}
@keyframes pulse{50%{opacity:.35}}
@media (prefers-reduced-motion:reduce){.pill--new::after{animation:none}}
.update-banner{position:fixed;left:16px;bottom:16px;z-index:40;width:min(340px,calc(100vw - 32px));padding:14px 16px;border-radius:var(--radius);background:var(--surface);border:1px solid var(--border-strong);box-shadow:var(--shadow-lift)}
.update-banner[hidden]{display:none}
.update-banner__title{margin:0 24px 4px 0;font-weight:700}
.update-banner__text{margin:0 0 12px;color:var(--text-soft);font-size:.88rem;line-height:1.5}
.update-banner__close{position:absolute;top:8px;right:10px;background:none;border:0;font-size:1.2rem;line-height:1;color:var(--muted);cursor:pointer;padding:4px}
/* On a phone the notice is one line, the title and its action, at the
   bottom; the page gets room below so it covers nothing. */
@media (max-width:520px){.update-banner{left:8px;right:8px;bottom:8px;width:auto;display:flex;align-items:center;gap:10px;padding:8px 6px 8px 14px}.update-banner__title{flex:1;min-width:0;margin:0;font-size:.86rem;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.update-banner__text{display:none}.update-banner .actions{margin:0;flex:none;flex-wrap:nowrap}.update-banner .btn{padding:7px 11px}.update-banner__close{position:static;order:3;flex:none;padding:6px 6px}body:has(.update-banner:not([hidden])){padding-bottom:72px}}
.btn .spinner{width:13px;height:13px}
`
